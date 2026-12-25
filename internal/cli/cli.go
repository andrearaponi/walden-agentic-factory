// Package cli is the command line of the binary: one rule for help, usage and
// exit status, and the table of commands.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/checks"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/notify"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

// Env is what a call of the binary gets from outside.
type Env struct {
	Args           []string // without the name of the program
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	Exe            string // the path of the executable, for the default factory folder
	Now            func() time.Time

	Herdr  herdr.Client                         // nil: lazy hc connect
	Walden walden.Client                        // nil: walden.CLI{}
	After  func(time.Duration) <-chan time.Time // the clock of the time limits; nil: time.After

	Signals     <-chan os.Signal          // what stops a wait; nil: wait asks the system for SIGTERM and SIGINT
	LockHooks   LockHooks                 // set by tests only
	StartHook   func(roundpkg.StartPoint) // set by tests only: the points of a start and of a close
	Zone        *time.Location            // the zone of the times that wait and inbox print; nil: the machine's
	OpenURL     func(string) error        // browser opener for factory view --open; nil: OS opener
	ViewReader  web.Reader                // folder reader for factory view; nil: in-process status.Read
	GoInstaller checks.Installer          // Walden installer for factory validate-ci; nil: checks.GoInstaller
	Desktop     notify.DesktopNotifier    // desktop notifier for factory notify; nil: notify.OSDesktop{}
	Notify      func(title, body string)
}

// LockHooks let a test see a command wait for the lock of a cursor.
type LockHooks struct{ BeforeLock, AfterLock func(actor string) }

// RoleExample overrides the usage and example shown by `factory help <role>`
// for a role that uses a command in a narrower form.
type RoleExample struct {
	Usage string
	Call  string
}

// Command is one command of the binary.
type Command struct {
	Path      []string               // the words that call it, such as {"log", "verify"}
	Usage     string                 // the line after "usage: factory "
	Help      string                 // one sentence
	Flags     func(*flag.FlagSet)    // its options, besides --factory; may be nil
	Args      [2]int                 // the least and the most arguments that are not options
	SplitDash bool                   // split tokens before/after bare "--" into Context.HasDash and Context.DashArgs
	Roles     []string               // who may run it (orchestrator, specRole, implementer, reviewer, tester, assistant, holder, anyone); empty omits it from factory help <role>
	Example   string                 // one example call shown by `factory help <role>`
	ByRole    map[string]RoleExample // optional per-role usage/example overrides for `factory help <role>`
	Order     int                    // display position in `factory --help`; 0 places commands after ordered ones, sorted by path
	HelpOrder int                    // display position in `factory help <role>` when it differs from Order; 0 falls back to Order
	Run       func(c *Context) error
}

// Context is what a command runs with.
type Context struct {
	Env      Env
	Factory  string        // the factory folder
	Flags    *flag.FlagSet // the options, parsed
	Args     []string      // the arguments that are not options
	HasDash  bool          // true when a bare "--" separator was present (SplitDash commands)
	DashArgs []string      // verbatim tokens after bare "--" (SplitDash commands)

	log      appender
	views    func(board.Event, *board.State) error // what every append writes after the event
	actor    *actor
	actorErr error             // a failed identity check is final for this invocation
	coreID   string            // verified originating Core, empty for an external shell
	control  herdr.ControlLink // selected connection for a possible prompt
	show     string            // "factory show <scope>", once the log is known to have it
	again    string            // the command that finishes a call of several writes
	written  []board.Event     // the events that the call appended
	warnings []string          // printed on standard error when the call ends
}

// testHook lets a test of this package replace what a command writes with.
var testHook func(*Context)

// The exit statuses.
const (
	exitOK      = 0
	exitRefused = 1
	exitWrong   = 2
)

type refusal string

func (r refusal) Error() string { return string(r) }

// Refuse is the error of a command that will not do what it was asked.
func Refuse(format string, a ...any) error { return refusal(fmt.Sprintf(format, a...)) }

type refusalNext struct{ message, next string }

func (r *refusalNext) Error() string { return r.message }

// RefuseNext is a refusal that ends with the command to run instead.
func RefuseNext(next, format string, a ...any) error {
	return &refusalNext{message: fmt.Sprintf(format, a...), next: next}
}

type wrongCall string

func (w wrongCall) Error() string { return string(w) }

// Wrong is the error of a call that the command finds to be wrong after its
// options are read: it exits 2 with the usage.
func Wrong(format string, a ...any) error { return wrongCall(fmt.Sprintf(format, a...)) }

// unchecked is the error of a command that could not check what it must: it
// exits 2, as bin/factory approve does.
type unchecked string

func (u unchecked) Error() string { return string(u) }

// exitStatus is the end of a command that exits with a status of its own and
// says nothing more, as a wait that a signal stopped.
type exitStatus int

func (s exitStatus) Error() string { return fmt.Sprintf("exit status %d", int(s)) }

// Main runs one call of the binary and returns its exit status.
func Main(env Env) int {
	command, group, rest := lookup(env.Args)
	if command == nil {
		return mainGroup(env, group, rest)
	}

	fs := newFlagSet()
	factory := fs.String("factory", "", "the factory folder (default: the parent of the folder of the binary)")
	if command.Flags != nil {
		command.Flags(fs)
	}
	before := rest
	var (
		hasDash  bool
		dashArgs []string
	)
	if command.SplitDash {
		before, dashArgs, hasDash = splitAtDash(fs, rest)
	}
	args, err := parse(fs, before)
	usage := "usage: factory " + command.Usage
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprintf(env.Stdout, "%s\n\n%s\n\noptions:\n", usage, command.Help)
		fs.VisitAll(func(f *flag.Flag) { fmt.Fprintf(env.Stdout, "  --%s  %s\n", f.Name, f.Usage) })
		return exitOK
	case err != nil:
		return wrong(env, usage, "%v", err)
	case len(args) < command.Args[0]:
		return wrong(env, usage, "missing argument")
	case len(args) > command.Args[1]:
		return wrong(env, usage, "unexpected argument %q", args[command.Args[1]])
	}

	if *factory == "" {
		*factory = filepath.Dir(filepath.Dir(env.Exe))
	}
	env.Herdr = herdr.Default(env.Herdr)
	if env.Walden == nil {
		env.Walden = walden.CLI{}
	}
	if env.After == nil {
		env.After = time.After
	}
	if env.Notify == nil {
		factoryDir := *factory
		env.Notify = func(title, body string) {
			_ = notify.Send(notify.Options{
				Factory: factoryDir,
				Title:   title,
				Body:    body,
				Stderr:  env.Stderr,
				Now:     env.Now,
				Zone:    env.Zone,
				After:   env.After,
				Desktop: env.Desktop,
			})
		}
	}
	c := &Context{Env: env, Factory: *factory, Flags: fs, Args: args, HasDash: hasDash, DashArgs: dashArgs}
	c.log = roundLog{dir: *factory, now: env.Now}
	c.views = view.New(*factory, env.Stderr).FollowUp
	if testHook != nil {
		testHook(c)
	}
	defer c.control.Close()
	err = command.Run(c)
	for _, warning := range c.warnings {
		fmt.Fprintln(env.Stderr, warning)
	}
	var (
		bad    wrongCall
		cannot unchecked
		next   *refusalNext
		status exitStatus
	)
	switch {
	case err == nil:
		return exitOK
	case errors.As(err, &status):
		return int(status)
	case errors.As(err, &bad):
		return wrong(env, usage, "%s", string(bad))
	case errors.As(err, &cannot):
		fmt.Fprintf(env.Stderr, "factory: %s\n", string(cannot))
		return exitWrong
	case errors.As(err, &next):
		fmt.Fprintf(env.Stderr, "%s\nnext: %s\n", next.message, next.next)
	default:
		fmt.Fprintln(env.Stderr, err)
	}
	return exitRefused
}

// mainGroup answers a call that names no command: help for a group of commands,
// or else a wrong call.
func mainGroup(env Env, group, rest []string) int {
	prefix := strings.Join(append([]string{"usage: factory"}, group...), " ")
	usage := prefix + " <command> [options]"
	args, err := parse(newFlagSet(), rest)
	if err != nil && !errors.Is(err, flag.ErrHelp) {
		fs := newFlagSet()
		fs.String("factory", "", "")
		if _, helpErr := parse(fs, rest); errors.Is(helpErr, flag.ErrHelp) {
			err = flag.ErrHelp
		}
	}
	switch {
	case errors.Is(err, flag.ErrHelp):
		fmt.Fprintf(env.Stdout, "%s\n\ncommands:\n", usage)
		for _, c := range commands {
			if hasPrefix(c.Path, group) {
				fmt.Fprintf(env.Stdout, "  %-12s %s\n", strings.Join(c.Path, " "), c.Help)
			}
		}
		return exitOK
	case err != nil:
		return wrong(env, usage, "%v", err)
	case len(args) == 0:
		return wrong(env, usage, "no command given")
	}
	return wrong(env, usage, "unknown command %q", strings.Join(append(group, args[0]), " "))
}

func wrong(env Env, usage, format string, a ...any) int {
	fmt.Fprintf(env.Stderr, "factory: %s\n%s\n", fmt.Sprintf(format, a...), usage)
	return exitWrong
}

// lookup finds the command that the first words call. Without one, group is the
// longest run of words that starts some command.
func lookup(args []string) (command *Command, group, rest []string) {
	words := 0
	for i := range commands {
		c := &commands[i]
		if len(c.Path) > words && hasPrefix(args, c.Path) {
			command, words = c, len(c.Path)
		}
	}
	if command != nil {
		return command, nil, args[words:]
	}
	for words < len(args) && startsSome(args[:words+1]) {
		words++
	}
	return nil, args[:words:words], args[words:]
}

func startsSome(words []string) bool {
	for _, c := range commands {
		if hasPrefix(c.Path, words) {
			return true
		}
	}
	return false
}

func hasPrefix(words, prefix []string) bool {
	if len(prefix) > len(words) {
		return false
	}
	for i := range prefix {
		if words[i] != prefix[i] {
			return false
		}
	}
	return true
}

func newFlagSet() *flag.FlagSet {
	fs := flag.NewFlagSet("factory", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

// parse reads options that stand before, between and after the other arguments:
// flag stops at the first argument that is not an option. "--" ends the options.
func parse(fs *flag.FlagSet, args []string) (rest []string, err error) {
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		left := fs.Args()
		if len(left) == 0 {
			return rest, nil
		}
		read := len(args) - len(left)
		if read > 0 && args[read-1] == "--" && !(read > 1 && takesValue(fs, args[read-2])) {
			return append(rest, left...), nil
		}
		rest = append(rest, left[0])
		args = left[1:]
	}
}

// splitAtDash splits args at the first bare "--" separator that is not the
// value of a preceding option taking a value.
func splitAtDash(fs *flag.FlagSet, args []string) (before, after []string, hasDash bool) {
	for i := 0; i < len(args); i++ {
		if takesValue(fs, args[i]) {
			i++
			continue
		}
		if args[i] == "--" {
			return args[:i], args[i+1:], true
		}
	}
	return args, nil, false
}

// takesValue says whether an argument is an option whose value is the next one.
func takesValue(fs *flag.FlagSet, arg string) bool {
	if !strings.HasPrefix(arg, "-") || strings.Contains(arg, "=") {
		return false
	}
	f := fs.Lookup(strings.TrimLeft(arg, "-"))
	if f == nil {
		return false
	}
	boolean, ok := f.Value.(interface{ IsBoolFlag() bool })
	return !ok || !boolean.IsBoolFlag()
}
