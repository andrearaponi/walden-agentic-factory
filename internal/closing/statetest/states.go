// Package statetest runs the states around the close on the compiled commands.
// Each combination is a close and then telemetry export --final from the same
// shell. What the two did, and what the command of a warning then does, is one
// letter, which is compared with the table. Only tests import it.
package statetest

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The values of the parts, in the order of the tables. A and B stand for the
// two collectors of a round.
var (
	activeNames = [6]string{"never stored", "off", "metadata", "full", "another collector at full", "damaged"}
	planNames   = [6]string{"off", "yes to metadata", "yes to full", "yes to another collector at full",
		"yes with words added", "yes inside a comment"}
	lineNames = [6]string{"none", "the collector", "the collector and metadata", "the collector and full",
		"another collector and full", "the collector, full and OTEL_SDK_DISABLED=\"true\""}
	shellNames = [6]string{"no setting", "the collector and full", "metadata only", "another collector and full",
		"the collector, full and OTEL_SDK_DISABLED=false", "an empty endpoint"}

	plans = [6]string{
		"- **Telemetry:** off",
		"- **Telemetry:** on, A, metadata",
		"- **Telemetry:** on, A, full",
		"- **Telemetry:** on, B, full",
		"- **Telemetry:** on, A, full, as the operator said",
		"<!--\n- **Telemetry:** on, A, full\n-->",
	}
	lines = [6][]string{
		nil,
		{`OTEL_EXPORTER_OTLP_ENDPOINT="A"`},
		{`OTEL_EXPORTER_OTLP_ENDPOINT="A"`, `FACTORY_OTEL_CAPTURE="metadata"`},
		{`OTEL_EXPORTER_OTLP_ENDPOINT="A"`, `FACTORY_OTEL_CAPTURE="full"`},
		{`OTEL_EXPORTER_OTLP_ENDPOINT="B"`, `FACTORY_OTEL_CAPTURE="full"`},
		{`OTEL_EXPORTER_OTLP_ENDPOINT="A"`, `FACTORY_OTEL_CAPTURE="full"`, `OTEL_SDK_DISABLED="true"`},
	}
	shells = [6][]string{
		nil,
		{"OTEL_EXPORTER_OTLP_ENDPOINT=A", "FACTORY_OTEL_CAPTURE=full"},
		{"FACTORY_OTEL_CAPTURE=metadata"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT=B", "FACTORY_OTEL_CAPTURE=full"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT=A", "FACTORY_OTEL_CAPTURE=full", "OTEL_SDK_DISABLED=false"},
		{"OTEL_EXPORTER_OTLP_ENDPOINT="},
	}

	// The collector that the lines name, and the one that a shell names; a
	// shell without the setting leaves it to the lines.
	lineCollector  = [6]string{"", "A", "A", "A", "B", "A"}
	shellCollector = [6]string{"", "A", "", "B", "A", ""}

	// What the command of a warning starts with in each shell, so that it
	// takes every telemetry setting of that shell away.
	typed = [6]string{
		"",
		"env -u OTEL_EXPORTER_OTLP_ENDPOINT -u FACTORY_OTEL_CAPTURE ",
		"env -u FACTORY_OTEL_CAPTURE ",
		"env -u OTEL_EXPORTER_OTLP_ENDPOINT -u FACTORY_OTEL_CAPTURE ",
		"env -u OTEL_EXPORTER_OTLP_ENDPOINT -u OTEL_SDK_DISABLED -u FACTORY_OTEL_CAPTURE ",
		"env -u OTEL_EXPORTER_OTLP_ENDPOINT ",
	}
)

const (
	warned     = "close: the telemetry of the round was not exported: "
	refused    = "factory telemetry export: "
	exportLine = "bin/factory telemetry export --final"

	commandLimit = 60 * time.Second // clock-bound

	noPlan = -1
)

// Case is one combination: a first close, or a second one.
type Case struct {
	active, plan, lines, shell int
	second                     bool
	before                     int // the plan at the first close of a second one
}

// Firsts is every first close of the active choices.
func Firsts(actives ...int) []Case {
	var all []Case
	for _, a := range actives {
		for p := range plans {
			for l := range lines {
				for s := range shells {
					all = append(all, Case{active: a, plan: p, lines: l, shell: s})
				}
			}
		}
	}
	return all
}

// Seconds is every second close, with the collector and full recorded and no
// setting in the shell: the 36 after a first close with the plan off, and each
// again after one with a yes to full and after one with no PLAN.md.
func Seconds() []Case {
	var all []Case
	for _, before := range []int{0, 2, noPlan} {
		for a := range activeNames {
			for p := range plans {
				all = append(all, Case{active: a, plan: p, lines: 3, second: true, before: before})
			}
		}
	}
	return all
}

func (c Case) want() byte {
	if c.second {
		return Second[c.active][c.plan]
	}
	return strings.ReplaceAll(First[c.active][c.plan], " ", "")[6*c.lines+c.shell]
}

func (c Case) String() string {
	text := fmt.Sprintf("active %s; plan %s; lines %s; shell %s",
		activeNames[c.active], planNames[c.plan], lineNames[c.lines], shellNames[c.shell])
	if c.second {
		before := "no PLAN.md"
		if c.before != noPlan {
			before = "the plan " + planNames[c.before]
		}
		text = "second close after one with " + before + "; " + text
	}
	return text
}

// Rounds are scratch rounds, each used by one combination at a time.
type Rounds struct{ all []*Scratch }

// Scratch is one round made with init, with a fake runtime and two loopback
// collectors. The named cases of close use one too.
type Scratch struct {
	Dir      string
	Root     string             // holds the round and the products
	Fake     *herdrtest.Runtime // the runtime that the round's commands see
	A, B     *telemetrytest.Collector
	bin      string
	base     []string
	clean    map[string][]byte // the files of the round as init left them
	registry *telemetrytest.Children
}

// PerProcessor is one round for each processor, eight at most.
func PerProcessor() int { return min(8, runtime.GOMAXPROCS(0)) }

// NewRounds makes rounds with init, one after the other: the fake runtime sets
// the environment of the process. repo is the folder of the repository.
func NewRounds(t *testing.T, program *telemetrytest.Program, repo string, count int) *Rounds {
	t.Helper()
	repo, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	rounds := &Rounds{}
	for range count {
		rounds.all = append(rounds.all, newScratch(t, program, repo))
	}
	return rounds
}

// NewScratch is one round by itself.
func NewScratch(t *testing.T, program *telemetrytest.Program, repo string) *Scratch {
	t.Helper()
	repo, err := filepath.Abs(repo)
	if err != nil {
		t.Fatal(err)
	}
	return newScratch(t, program, repo)
}

func newScratch(t *testing.T, program *telemetrytest.Program, repo string) *Scratch {
	t.Helper()
	fake := herdrtest.Install(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "home")
	s := &Scratch{Root: root, Dir: filepath.Join(root, "round"), Fake: fake,
		A: telemetrytest.NewCollector(t), B: telemetrytest.NewCollector(t)}
	s.base = []string{
		"HOME=" + home, "XDG_STATE_HOME=" + home, "CLAUDE_CONFIG_DIR=" + filepath.Join(home, "claude"),
		"PATH=" + fake.Bin + ":/usr/bin:/bin",
		"HC_SOCKET=" + filepath.Join(fake.State, "endpoint"), "HC_SESSION=" + filepath.Base(fake.Root),
		"FACTORY_NOTIFY_SILENT=1", "NO_PROXY=127.0.0.1,localhost", "TMPDIR=" + os.TempDir(), "LC_ALL=C",
	}
	initRound := exec.Command(program.Path, "init", s.Dir, "--skill", repo, "--name", "states", "--prefix", "t")
	initRound.Dir, initRound.Env = root, s.base
	initRound.WaitDelay = commandLimit
	if out, err := initRound.CombinedOutput(); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	// init copied the program: the round links the build instead.
	s.bin = filepath.Join(s.Dir, "bin", "factory")
	if err := os.Remove(s.bin); err != nil {
		t.Fatal(err)
	}
	program.Install(t, s.Dir)
	if err := s.AppendEnv(`LOCK_DIR="`+filepath.Join(root, "locks")+`"`, `OTEL_EXPORTER_OTLP_COMPRESSION="none"`); err != nil {
		t.Fatal(err)
	}
	if s.clean, err = s.files(); err != nil {
		t.Fatal(err)
	}
	// Registered last, so it runs first: the processes end before the
	// collectors and the folder go.
	s.registry = telemetrytest.NewChildren(s.bin, s.Dir, filepath.Join(fake.Bin, "hc"))
	s.registry.Register(t)
	return s
}

// Check runs every case, the rounds side by side, and reports each one that
// differs from the table.
func (r *Rounds) Check(t *testing.T, cases []Case) {
	t.Helper()
	found, outputs := make([]string, len(cases)), make([]string, len(cases))
	next := make(chan int)
	var wait sync.WaitGroup
	for _, s := range r.all {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for i := range next {
				found[i], outputs[i] = s.difference(cases[i])
			}
		}()
	}
	for i := range cases {
		next <- i
	}
	close(next)
	wait.Wait()

	// close prints the same in every case, whatever it does with the export.
	for i := range found {
		if found[i] == "" && outputs[i] != outputs[0] {
			found[i] = fmt.Sprintf("%s: close printed %q, and %q in the first case", cases[i], outputs[i], outputs[0])
		}
	}
	count := 0
	for _, difference := range found {
		if difference == "" {
			continue
		}
		if count++; count <= 20 {
			t.Error(difference)
		}
	}
	if count > 0 {
		t.Errorf("%d of %d combinations differ from the table", count, len(cases))
	}
}

// Difference runs the cases one after the other and returns what the first one
// that differs from the table did, or nothing.
func (r *Rounds) Difference(cases []Case) string {
	for _, c := range cases {
		if difference, _ := r.all[0].difference(c); difference != "" {
			return difference
		}
	}
	return ""
}

// onePass reports whether each signal was posted once at most.
func onePass(requests []telemetrytest.RecordedRequest) bool {
	posted := map[string]bool{}
	for _, request := range requests {
		if posted[request.Path] {
			return false
		}
		posted[request.Path] = true
	}
	return true
}

// difference runs one case and says how it differs from the table. It also
// returns the standard output of its close.
func (s *Scratch) difference(c Case) (string, string) {
	got, seen, out, err := s.letter(c)
	switch {
	case err != nil:
		return fmt.Sprintf("%s: %v", c, err), ""
	case got != c.want():
		return fmt.Sprintf("%s: the table says %c, seen %c: %s", c, c.want(), got, seen), out
	}
	return "", out
}

// Ran is what one command did.
type Ran struct {
	Code        int
	Out, ErrOut string
	A, B        []telemetrytest.RecordedRequest // received while it ran
}

// letter puts the round in the state of the case, runs close and then the
// export, follows the warning and returns the letter of what happened, with
// what was seen.
func (s *Scratch) letter(c Case) (got byte, seen, out string, err error) {
	if err := s.Reset(); err != nil {
		return 0, "", "", err
	}
	if err := s.store(c.active); err != nil {
		return 0, "", "", err
	}
	if err := s.AppendEnv(s.named(lines[c.lines])...); err != nil {
		return 0, "", "", err
	}
	product, err := os.MkdirTemp(s.Root, "product-")
	if err != nil {
		return 0, "", "", err
	}
	defer os.RemoveAll(product)
	if err := os.Mkdir(filepath.Join(product, "factory"), 0o700); err != nil {
		return 0, "", "", err
	}
	env := s.named(shells[c.shell])
	closing := []string{s.bin, "close", "--product", product}

	if c.second {
		if err := s.plan(c.before); err != nil {
			return 0, "", "", err
		}
		first, err := s.Exec(env, closing...)
		if err != nil {
			return 0, "", "", err
		}
		if first.Code != 0 {
			return 0, "", "", fmt.Errorf("the first close: exit %d: %q", first.Code, first.ErrOut)
		}
	}
	if err := s.plan(c.plan); err != nil {
		return 0, "", "", err
	}
	closed, err := s.Exec(env, closing...)
	if err != nil {
		return 0, "", "", err
	}
	exported, err := s.Exec(env, s.bin, "telemetry", "export", "--final")
	if err != nil {
		return 0, "", "", err
	}

	var warnings []string
	for _, line := range strings.Split(closed.ErrOut, "\n") {
		if strings.HasPrefix(line, "close: the telemetry of the round") {
			warnings = append(warnings, line)
		}
	}
	out = strings.NewReplacer(product, "PRODUCT", s.Root, "ROOT").Replace(closed.Out)
	seen = fmt.Sprintf("close exit %d, %d and %d requests, %q; export exit %d, %d and %d requests, %q",
		closed.Code, len(closed.A), len(closed.B), warnings, exported.Code, len(exported.A), len(exported.B), exported.ErrOut)
	collector := shellCollector[c.shell]
	if collector == "" {
		collector = lineCollector[c.lines]
	}
	only := func(done Ran, at string) bool {
		return at == "A" && len(done.B) == 0 || at == "B" && len(done.A) == 0 || len(done.A)+len(done.B) == 0
	}

	switch {
	case closed.Code != 0 || len(warnings) > 1:
		return 'x', seen, out, nil
	case len(warnings) == 0:
		switch {
		case exported.Code != 0:
		case len(closed.A)+len(closed.B) == 0 && len(exported.A)+len(exported.B) == 0:
			return 'q', seen, out, nil
		case len(closed.A)+len(closed.B) > 0 && only(closed, collector) && only(exported, collector) &&
			onePass(closed.A) && onePass(closed.B):
			return 's', seen, out, nil
		}
		return 'x', seen, out, nil
	}

	// close says why, in the words of the command that refuses the same.
	warning := warnings[0]
	reason := strings.TrimPrefix(strings.TrimSpace(exported.ErrOut), refused)
	if len(closed.A)+len(closed.B) != 0 || exported.Code == 0 || len(exported.A)+len(exported.B) != 0 ||
		reason == "" || !strings.HasPrefix(warning, warned+reason+". ") {
		return 'x', seen, out, nil
	}
	if !strings.Contains(warning, "bin/factory") {
		return '3', seen, out, nil
	}
	// What the warning asks stands after the reason, which itself quotes the
	// form of a yes.
	got, seen, err = s.follow(c, warning, strings.TrimPrefix(warning, warned+reason+". "), seen)
	return got, seen, out, err
}

var quoted = regexp.MustCompile("`([^`]*)`")

var setting = regexp.MustCompile(`^[A-Z_]+="[^"]*"$`)

// follow does what the warning asks, types its command as printed, and
// expects requests.
func (s *Scratch) follow(c Case, warning, asks, seen string) (byte, string, error) {
	narrowed := strings.Contains(warning, "FACTORY_OTEL_CAPTURE=metadata "+exportLine)
	command := typed[c.shell] + exportLine
	if narrowed {
		command = typed[c.shell] + "FACTORY_OTEL_CAPTURE=metadata " + exportLine
	}
	if !strings.HasSuffix(warning, "run "+command) {
		return 'x', seen + "; the warning does not end with: run " + command, nil
	}

	written := false
	var env []string
	for _, part := range quoted.FindAllStringSubmatch(asks, -1) {
		switch text := part[1]; {
		case strings.HasPrefix(text, round.TelemetryLabel+" on, "):
			written = true
			if err := s.onlyLine(text); err != nil {
				return 0, "", err
			}
		case setting.MatchString(text):
			written = true
			env = append(env, text)
		}
	}
	if len(env) > 0 {
		if err := s.AppendEnv(env...); err != nil {
			return 0, "", err
		}
	}

	done, err := s.Exec(s.named(shells[c.shell]), "/bin/sh", "-c", command)
	if err != nil {
		return 0, "", err
	}
	// Without a new line the lines name the collector; with one, the choice of
	// close is now in them.
	at := lineCollector[c.lines]
	if written && shellCollector[c.shell] != "" {
		at = shellCollector[c.shell]
	}
	sent := at == "A" && len(done.A) > 0 && len(done.B) == 0 || at == "B" && len(done.B) > 0 && len(done.A) == 0
	if done.Code != 0 || !sent {
		return 'x', fmt.Sprintf("%s; the command: exit %d, %d and %d requests, %q", seen, done.Code, len(done.A), len(done.B), done.ErrOut), nil
	}
	switch {
	case written && narrowed:
		return 'n', seen, nil
	case written:
		return '2', seen, nil
	case narrowed:
		return 'm', seen, nil
	}
	return '1', seen, nil
}

// named puts the addresses of the two collectors where a value says A or B.
func (s *Scratch) named(values []string) []string {
	replacer := strings.NewReplacer(`="A"`, `="`+s.A.URL+`"`, `="B"`, `="`+s.B.URL+`"`,
		"=A", "="+s.A.URL, "=B", "="+s.B.URL, "on, A,", "on, "+s.A.URL+",", "on, B,", "on, "+s.B.URL+",")
	var out []string
	for _, value := range values {
		out = append(out, replacer.Replace(value))
	}
	return out
}

// Command runs one command of the round's program and waits for it.
func (s *Scratch) Command(env []string, args ...string) (Ran, error) {
	return s.Exec(env, append([]string{s.bin}, args...)...)
}

// Exec runs a program in the round, with what the shell adds to the
// environment of the assistant, and waits for it.
func (s *Scratch) Exec(env []string, args ...string) (Ran, error) {
	s.A.Reset()
	s.B.Reset()
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Dir, cmd.Env = s.Dir, append(append([]string{}, s.base...), env...)
	cmd.WaitDelay = commandLimit
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	done, err := s.registry.Start(cmd)
	if err != nil {
		return Ran{}, err
	}
	select {
	case <-done:
	case <-time.After(commandLimit):
		_ = cmd.Process.Kill()
		<-done
		return Ran{}, fmt.Errorf("%v did not end: %q", args[1:], errOut.String())
	}
	got := Ran{cmd.ProcessState.ExitCode(), out.String(), errOut.String(), s.A.Requests(), s.B.Requests()}
	if got.Code < 0 {
		return got, fmt.Errorf("%v: %v", args[1:], cmd.ProcessState)
	}
	return got, nil
}

func (s *Scratch) Write(name, content string) error {
	path := filepath.Join(s.Dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

func (s *Scratch) AppendEnv(values ...string) error {
	content, err := os.ReadFile(filepath.Join(s.Dir, "factory.env"))
	if err != nil {
		return err
	}
	text := string(content)
	for _, value := range values {
		text += value + "\n"
	}
	return s.Write("factory.env", text)
}

// plan writes PLAN.md with the line of the plan under Goal, or removes it.
func (s *Scratch) plan(index int) error {
	if index == noPlan {
		if err := os.Remove(filepath.Join(s.Dir, "PLAN.md")); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return s.Write("PLAN.md", "# Plan\n\n## Goal\n\nThe states around the close.\n\n"+s.named([]string{plans[index]})[0]+"\n")
}

// onlyLine makes the line the only one of PLAN.md with the label, under Goal.
func (s *Scratch) onlyLine(line string) error {
	content, err := os.ReadFile(filepath.Join(s.Dir, "PLAN.md"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var kept []string
	for _, text := range strings.Split(string(content), "\n") {
		if !strings.HasPrefix(text, round.TelemetryLabel) {
			kept = append(kept, text)
		}
	}
	plan := strings.Join(kept, "\n")
	if !strings.Contains(plan, "## Goal\n") {
		plan = "# Plan\n\n## Goal\n\n" + plan
	}
	return s.Write("PLAN.md", strings.Replace(plan, "## Goal\n", "## Goal\n\n"+line+"\n", 1))
}

// store writes the active choice of the case.
func (s *Scratch) store(active int) error {
	on := func(collector, capture string) round.Choice {
		return round.Choice{On: true, Collector: collector, Capture: capture}
	}
	var choice round.Choice
	name := filepath.Join("state", round.ChoiceDir, round.ChoiceFile)
	switch active {
	case 0:
		return nil
	case 1:
	case 2:
		choice = on(s.A.URL, round.CaptureMetadata)
	case 3:
		choice = on(s.A.URL, round.CaptureFull)
	case 4:
		choice = on(s.B.URL, round.CaptureFull)
	default:
		return s.Write(name, "{")
	}
	content, err := round.StoredParts{Confirmed: &choice}.Encode()
	if err != nil {
		return err
	}
	return s.Write(name, string(content))
}

// files is the content of every file of the round, without bin/.
func (s *Scratch) files() (map[string][]byte, error) {
	all := map[string][]byte{}
	err := filepath.WalkDir(s.Dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			if err == nil && path == filepath.Join(s.Dir, "bin") {
				return fs.SkipDir
			}
			return err
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(s.Dir, path)
		all[name] = content
		return err
	})
	return all, err
}

// Reset puts the round and the fake runtime back to what they were.
func (s *Scratch) Reset() error {
	// state/ is emptied, with what a case left in place of its files.
	entries, err := os.ReadDir(filepath.Join(s.Dir, "state"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		if _, ok := s.clean[filepath.Join("state", entry.Name())]; !ok {
			if err := os.RemoveAll(filepath.Join(s.Dir, "state", entry.Name())); err != nil {
				return err
			}
		}
	}
	now, err := s.files()
	if err != nil {
		return err
	}
	for name := range now {
		if _, ok := s.clean[name]; !ok {
			if err := os.Remove(filepath.Join(s.Dir, name)); err != nil {
				return err
			}
		}
	}
	for name, content := range s.clean {
		if have, ok := now[name]; !ok || !bytes.Equal(have, content) {
			if err := s.Write(name, string(content)); err != nil {
				return err
			}
		}
	}
	for _, name := range []string{"events.jsonl", "calls.jsonl"} {
		if err := os.Remove(filepath.Join(s.Fake.State, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
