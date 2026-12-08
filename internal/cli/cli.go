// Package cli is the command line of the binary: one rule for help, usage and
// exit status, and the table of commands.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
)

// Env is what a call of the binary gets from outside.
type Env struct {
	Args           []string // without the name of the program
	Stdout, Stderr io.Writer
	Stdin          io.Reader
	Exe            string // the path of the executable, for the default factory folder
	Now            func() time.Time
}

// Command is one command of the binary.
type Command struct {
	Path  []string            // the words that call it, such as {"log", "verify"}
	Usage string              // the line after "usage: factory "
	Help  string              // one sentence
	Flags func(*flag.FlagSet) // its options, besides --factory; may be nil
	Args  [2]int              // the least and the most arguments that are not options
	Run   func(c *Context) error
}

// Context is what a command runs with.
type Context struct {
	Env     Env
	Factory string        // the factory folder
	Flags   *flag.FlagSet // the options, parsed
	Args    []string      // the arguments that are not options
}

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
	args, err := parse(fs, rest)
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
	if err := command.Run(&Context{Env: env, Factory: *factory, Flags: fs, Args: args}); err != nil {
		fmt.Fprintln(env.Stderr, err)
		return exitRefused
	}
	return exitOK
}

// mainGroup answers a call that names no command: help for a group of commands,
// or else a wrong call.
func mainGroup(env Env, group, rest []string) int {
	prefix := strings.Join(append([]string{"usage: factory"}, group...), " ")
	usage := prefix + " <command> [options]"
	args, err := parse(newFlagSet(), rest)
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
