package cli

// The fixture of the tests of the commands: a factory folder with its team, its
// panes, git repositories made by the test, a fake Herdr, a fake Walden and a
// clock that the test holds. No test of this package can reach the real herdr
// or walden: PATH holds only git.

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden/waldentest"
)

// The addresses of the team of the fixture.
const (
	pOrch   = "t1"
	pSpec   = "t2"
	pImpl   = "t3"
	pRev    = "t4"
	pTester = "t5"
	noPane  = ""
)

const (
	fixtureTeam = "# name\trole\tkind\tskills\targuments\n" +
		"wf-orchestrator\torchestrator\tclaude\tnone\t-\n" +
		"wf-spec\tspec\tclaude\tnone\t-\n" +
		"wf-implementer\timplementer\tclaude\tnone\t-\n" +
		"wf-reviewer\treviewer\tclaude\tnone\t-\n" +
		"wf-tester\ttester\tclaude\tnone\t-\n" +
		"#off wf-off\treviewer\tclaude\tnone\t-\n"
)

var fixtureNow = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

type fixture struct {
	t      *testing.T
	dir    string // the factory folder
	rig    *herdrtest.Team
	herdr  *herdrtest.Core
	walden *waldentest.Fake
	after  func(time.Duration) <-chan time.Time
	stdin  string
	git    string // the git of the test itself
	path   string // the PATH of every call

	// What the tests of a wait set. With none set, a call gets what it got.
	clock     *clocktest.Clock // Now and After of every call
	zone      *time.Location
	lockHooks LockHooks
	signals   <-chan os.Signal
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	f := &fixture{t: t, dir: filepath.Join(root, "factory"), git: git, path: filepath.Join(root, "path"),
		walden: &waldentest.Fake{},
		after:  func(time.Duration) <-chan time.Time { return nil }}
	for _, folder := range []string{f.path, f.at("bin"), f.at("board"), f.at("state"), f.at("repos")} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(git, filepath.Join(f.path, "git")); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(root, "gitconfig")
	f.write(config, "[user]\n\tname = t\n\temail = t@example.invalid\n")
	t.Setenv("GIT_CONFIG_GLOBAL", config)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	f.write(f.at("team.tsv"), fixtureTeam)
	f.rig = herdrtest.RegisterTeam(t, f.dir, nil)
	f.herdr = f.rig.Core
	f.write(f.at("factory.env"), "ROUND=\"wf-test\"\n")
	return f
}

// at is a path in the factory folder.
func (f *fixture) at(parts ...string) string {
	return filepath.Join(append([]string{f.dir}, parts...)...)
}

func (f *fixture) write(path, content string) string {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return path
}

// file writes a file of the caller, outside the factory folder.
func (f *fixture) file(name, content string) string {
	return f.write(filepath.Join(filepath.Dir(f.dir), "files", name), content)
}

func (f *fixture) byAddress(address string) roundpkg.Launch {
	for _, l := range f.rig.Register.Members {
		if l.Address == address {
			return l
		}
	}
	return roundpkg.Launch{Address: address}
}

func (f *fixture) callerAt(address string) {
	f.t.Helper()
	l := f.byAddress(address)
	origin := ""
	if address != "" {
		origin = f.at("endpoint")
	}
	f.t.Setenv("HC_SOCKET", origin)
	f.t.Setenv("HC_TERMINAL_SOCKET", origin)
	f.t.Setenv("HC_TERMINAL_ID", address)
	f.t.Setenv("FACTORY_LAUNCH_ID", l.ID)
}

func (f *fixture) addWorker(name, role, kind, address string) {
	f.t.Helper()
	r := f.rig.Register
	l, err := r.Reserve(name, role, kind, "/tools/"+kind)
	if err != nil {
		f.t.Fatal(err)
	}
	l.Phase, l.Address, l.CreatedMS, l.VerifiedMS, l.PID = roundpkg.Ready, address, 100, 110, 150
	r.Members[name] = l
	lk, err := f.rig.Folder.LockLaunches()
	if err != nil {
		f.t.Fatal(err)
	}
	defer lk.Close()
	if err := lk.Save(r); err != nil {
		f.t.Fatal(err)
	}
	record := f.rig.Records["wf-spec"]
	record.Name, record.Address, record.PID, record.Program = name, address, l.PID, l.Program
	record.Labels = map[string]string{"factory.round": r.RoundID, "factory.launch": l.ID}
	f.herdr.Set(record)
	f.rig.Records[name] = record
}

// run runs the command line as the agent of a terminal would.
func (f *fixture) run(pane string, args ...string) result {
	f.t.Helper()
	f.callerAt(pane)
	f.t.Setenv("PATH", f.path)
	var stdout, stderr bytes.Buffer
	code := Main(f.env(args, &stdout, &stderr))
	return result{code, stdout.String(), stderr.String()}
}

// env is what a call of run gets from outside.
func (f *fixture) env(args []string, stdout, stderr io.Writer) Env {
	env := Env{
		Args: args, Stdout: stdout, Stderr: stderr, Stdin: strings.NewReader(f.stdin),
		Exe: f.at("bin", "factory"), Now: func() time.Time { return fixtureNow },
		Herdr: f.herdr, Walden: f.walden, After: f.after,
		Zone: f.zone, LockHooks: f.lockHooks, Signals: f.signals,
	}
	if f.clock != nil {
		env.Now, env.After = f.clock.Now, f.clock.After
	}
	return env
}

// ok runs a call that must succeed.
func (f *fixture) ok(pane string, args ...string) result {
	f.t.Helper()
	r := f.run(pane, args...)
	if r.code != 0 {
		f.t.Fatalf("%v: exit %d\n%s", args, r.code, r.stderr)
	}
	return r
}

// fails runs a call that must exit with a status, leave the log as it was and
// say each of the words.
func (f *fixture) fails(code int, pane string, args []string, words ...string) result {
	f.t.Helper()
	before := f.logBytes()
	r := f.run(pane, args...)
	if r.code != code {
		f.t.Fatalf("%v from %q: exit %d, want %d\nstdout %s\nstderr %s", args, pane, r.code, code, r.stdout, r.stderr)
	}
	if after := f.logBytes(); after != before {
		f.t.Fatalf("%v: the log grew:\n%s", args, strings.TrimPrefix(after, before))
	}
	for _, word := range words {
		if !strings.Contains(r.stderr, word) {
			f.t.Errorf("%v: the output does not name %q:\n%s", args, word, r.stderr)
		}
	}
	return r
}

func (f *fixture) refused(pane string, args []string, words ...string) result {
	f.t.Helper()
	return f.fails(1, pane, args, words...)
}

func (f *fixture) wrong(pane string, args []string, words ...string) result {
	f.t.Helper()
	return f.fails(2, pane, args, words...)
}

func (f *fixture) logBytes() string {
	content, err := os.ReadFile(f.at("board", "events.jsonl"))
	if err != nil && !os.IsNotExist(err) {
		f.t.Fatal(err)
	}
	return string(content)
}

func (f *fixture) events() []board.Event {
	f.t.Helper()
	events, _, err := (&eventlog.Log{Dir: f.dir}).Read()
	if err != nil {
		f.t.Fatal(err)
	}
	return events
}

func (f *fixture) last() board.Event {
	f.t.Helper()
	events := f.events()
	if len(events) == 0 {
		f.t.Fatal("the log has no event")
	}
	return events[len(events)-1]
}

// types are the types of the events of the log from the one after seq.
func (f *fixture) types(seq int64) []string {
	var types []string
	for _, e := range f.events() {
		if e.Seq > seq {
			types = append(types, e.Type)
		}
	}
	return types
}

func (f *fixture) seq() int64 {
	events := f.events()
	if len(events) == 0 {
		return 0
	}
	return events[len(events)-1].Seq
}

func (f *fixture) state() *board.State {
	f.t.Helper()
	state, err := board.Fold(f.events())
	if err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f *fixture) item(id string) *board.Item {
	f.t.Helper()
	for _, item := range f.state().Items {
		if item.ID == id {
			return item
		}
	}
	f.t.Fatalf("no item %s", id)
	return nil
}

func dataOf(t *testing.T, e board.Event) map[string]any {
	t.Helper()
	var data map[string]any
	if err := json.Unmarshal(e.Data, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// wantEvent checks the type, actor, item and data of an event. The data is the
// JSON that a hand wrote, compared as values.
func wantEvent(t *testing.T, e board.Event, typ, actor, item, data string) {
	t.Helper()
	got := ""
	if e.Item != nil {
		got = *e.Item
	}
	if e.Type != typ || e.Actor != actor || got != item {
		t.Fatalf("event %s by %s of item %q; want %s by %s of item %q", e.Type, e.Actor, got, typ, actor, item)
	}
	var want any
	if err := json.Unmarshal([]byte(data), &want); err != nil {
		t.Fatalf("the wanted data is not JSON: %v", err)
	}
	a, _ := json.Marshal(dataOf(t, e))
	b, _ := json.Marshal(want)
	if string(a) != string(b) {
		t.Fatalf("%s data:\n%s\nwant:\n%s", typ, a, b)
	}
}

// put appends an event as an earlier command would have.
func (f *fixture) put(actor, typ, item string, data map[string]any, text string, ref ...int64) board.Event {
	f.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		f.t.Fatal(err)
	}
	e := board.Event{Actor: actor, Type: typ, Data: raw, Text: text}
	if item != "" {
		e.Item = &item
	}
	if len(ref) > 0 {
		e.Ref = &ref[0]
	}
	log, err := eventlog.Open(f.dir, func() time.Time { return fixtureNow }, "0.4.0")
	if err != nil {
		f.t.Fatal(err)
	}
	written, err := log.Append(e, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return written
}

// gitIn runs the git of the test in a folder.
func (f *fixture) gitIn(dir string, args ...string) string {
	f.t.Helper()
	out, err := exec.Command(f.git, append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		f.t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (f *fixture) head(dir string) string { return f.gitIn(dir, "rev-parse", "HEAD") }

// commit writes a file in a worktree and commits it.
func (f *fixture) commit(dir, file, content string) string {
	f.t.Helper()
	f.write(filepath.Join(dir, file), content)
	f.gitIn(dir, "add", file)
	f.gitIn(dir, "commit", "-q", "-m", "change "+file)
	return f.head(dir)
}

// repo is the repository of a name, made on the first use with one commit that
// holds CHANGELOG.md.
func (f *fixture) repo(name string) string {
	f.t.Helper()
	dir := f.at("repos", name)
	if _, err := os.Stat(dir); err == nil {
		return dir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		f.t.Fatal(err)
	}
	f.gitIn(dir, "init", "-q", "-b", "main")
	f.commit(dir, "CHANGELOG.md", "# Changelog\n\n- first\n")
	return dir
}

// worktree makes wt/<repo>/<name> on a branch of that name.
func (f *fixture) worktree(repo, name string) string {
	f.t.Helper()
	source := f.repo(repo)
	dir := f.at("wt", repo, name)
	branch := name
	if name == "_integration" {
		branch = "integration"
	}
	f.gitIn(source, "worktree", "add", "-q", "-b", branch, dir, "main")
	return dir
}

// addItem records an item whose worktrees are wt/<repo>/<name> for each
// repository. It makes no worktree.
func (f *fixture) addItem(id, feature, name string, repos ...string) {
	f.t.Helper()
	var worktrees []any
	for _, repo := range repos {
		worktrees = append(worktrees, map[string]any{"repo": repo, "path": "wt/" + repo + "/" + name,
			"branch": name, "base": "origin/main"})
	}
	data := map[string]any{"title": "Item " + id, "kind": "feature", "source": "plan", "worktrees": worktrees}
	if feature != "" {
		data["feature"] = feature
	} else {
		data["kind"] = "maintenance"
	}
	f.put("wf-orchestrator", "item.added", id, data, "")
}

// itemA is item A, of the feature event-log, with its worktree in
// walden-factory, which it returns.
func (f *fixture) itemA() string {
	f.t.Helper()
	dir := f.worktree("walden-factory", "event-log")
	f.addItem("A", "event-log", "event-log", "walden-factory")
	return dir
}

func (f *fixture) assigned(item, to, step, on string) board.Event {
	f.t.Helper()
	data := map[string]any{"to": to, "step": step}
	if on != "" {
		data["on"] = on
	}
	return f.put("wf-orchestrator", "item.assigned", item, data, "")
}
