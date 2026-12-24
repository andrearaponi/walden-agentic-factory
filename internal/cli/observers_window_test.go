package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
)

// dashboard starts a view that serves this round, in its own process, and
// reads its page once. The view still runs on return.
func (r *observerRound) dashboard(env []string) (*exec.Cmd, string) {
	t := r.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	cmd := exec.CommandContext(ctx, builtProgram(t), "view", "--port", "0", "--factory", r.dir)
	cmd.Dir, cmd.Env = r.dir, env
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	})
	line := make([]byte, 512)
	n, err := out.Read(line)
	fields := strings.Fields(string(line[:n]))
	if err != nil || len(fields) < 2 || !strings.HasPrefix(fields[1], "http://127.0.0.1:") {
		t.Fatalf("view: %v %q", err, line[:n])
	}
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}} // clock-bound
	reply, err := client.Get(fields[1])
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Body.Close()
	body, err := io.ReadAll(reply.Body)
	if err != nil || reply.StatusCode != 200 {
		t.Fatal(reply.StatusCode, err)
	}
	return cmd, string(body)
}

// page reads the page of a view and ends the view.
func (r *observerRound) page(env []string) string {
	r.t.Helper()
	view, body := r.dashboard(env)
	if err := view.Process.Kill(); err != nil {
		r.t.Fatal(err)
	}
	_ = view.Wait()
	return body
}

// closable gives a round folder what `close` needs: the factory of a product
// that it was made from, its plan and its retrospective.
func closable(t *testing.T, dir string) {
	t.Helper()
	product := filepath.Join(filepath.Dir(dir), "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"state/origin": "product: " + product + "\n",
		"PLAN.md":      "# Plan\n\nFactory folder: `" + dir + "`\n",
		"RETRO.md":     "# Retro\n\n## Actions\n\n| Action |\n| --- |\n| Keep clean |\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

// windowRound is a round that nothing has started yet, over the stand-in, on a
// path of one folder of the test and the system folders.
type windowRound struct {
	*observerRound
	path string
}

var systemFolders = []string{"/usr/bin", "/bin", "/usr/sbin", "/sbin"}

func newWindowRound(t *testing.T) *windowRound {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := herdrtest.InstallStandIn(t, root)
	dir := filepath.Join(root, "factory round")
	files := map[string]string{
		"team.tsv":    "wf-orch\torchestrator\tpi\tnone\nwf-impl\timplementer\tpi\tnone\nwf-rev\treviewer\tpi\tnone\n",
		"factory.env": "ROUND=\"wf-test\"\n",
	}
	for _, role := range []string{"orchestrator", "implementer", "reviewer"} {
		files["roles/"+role+".md"] = "# " + role + "\n"
	}
	for _, folder := range []string{"roles", "board", "state"} {
		if err := os.MkdirAll(filepath.Join(dir, folder), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for path, content := range files {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// The stand-ins of the harness and the tools that the fakes need.
	for _, name := range []string{"pi", "osascript", "notify-send"} {
		if err := os.WriteFile(filepath.Join(s.Bin, name), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"python3", "git"} {
		tool, err := exec.LookPath(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(tool, filepath.Join(s.Bin, name)); err != nil {
			t.Fatal(err)
		}
	}
	closable(t, dir)
	path := strings.Join(append([]string{s.Bin}, systemFolders...), string(os.PathListSeparator))
	return &windowRound{&observerRound{t, dir, nil, s.Round, s}, path}
}

// whole starts the round, prompts, holds, resumes, asks for an observer,
// removes a worker and closes, with every command successful.
func (w *windowRound) whole(path string) {
	t := w.t
	t.Helper()
	at := func(selection ...string) []string {
		return shell(append(selection, "HOME="+os.Getenv("HOME"), "PATH="+path)...)
	}
	assistant := at("HC_SOCKET=" + filepath.Join(w.runtime.State, "endpoint"))
	run := func(env []string, argv ...string) string {
		t.Helper()
		code, out, errOut := w.factory(env, argv...)
		if code != 0 {
			t.Fatalf("%v: %d %q %q", argv, code, out, errOut)
		}
		return out
	}
	run(assistant, "agents", "up")
	orch := at(w.runtime.Caller(w.launch("wf-orch"))...)
	if list := run(assistant, "agents", "list"); strings.Count(list, " idle")+strings.Count(list, " done") != 3 {
		t.Fatalf("not started: %s", list)
	}
	from := len(w.core.Log(t))
	run(assistant, "agents", "send", "wf-impl", "--text", "go on")
	if !slices.Contains(w.requests(from), "terminal.send") {
		t.Fatal("no prompt reached Core")
	}
	run(orch, "hold", "--text", "a pause")
	run(assistant, "resume")
	if out := run(assistant, "agents", "commands", "wf-impl"); !strings.HasSuffix(out, "-watch.txt\n") {
		t.Fatalf("no observer command: %q", out)
	}
	run(assistant, "agents", "remove", "wf-impl", "--force")
	run(assistant, "close")
}

func TestObserversWithoutWindow(t *testing.T) {
	w := newWindowRound(t)
	for _, folder := range filepath.SplitList(w.path) {
		if _, err := os.Lstat(filepath.Join(folder, "herdr-app")); !os.IsNotExist(err) {
			t.Fatalf("herdr-app is on the path of this case, in %s: %v", folder, err)
		}
	}
	w.whole(w.path)
}

func TestObserversWindowUnused(t *testing.T) {
	w := newWindowRound(t)
	front := filepath.Join(filepath.Dir(w.dir), "window")
	log := filepath.Join(front, "calls.log")
	if err := os.MkdirAll(front, 0700); err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(front, "herdr-app")
	if err := os.WriteFile(app, []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$(dirname \"$0\")/calls.log\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	w.whole(front + string(os.PathListSeparator) + w.path)
	if data, err := os.ReadFile(log); !os.IsNotExist(err) {
		t.Fatalf("the window was called: %v %s", err, data)
	}
	// Core has the registered workers and nothing else.
	var state struct{ Terminals map[string]any }
	data, err := os.ReadFile(filepath.Join(w.runtime.State, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"wf-orch", "wf-rev"} {
		address := w.launch(name).Address
		if state.Terminals[address] == nil {
			t.Fatalf("%s has no terminal at %s: %v", name, address, state.Terminals)
		}
		delete(state.Terminals, address)
	}
	if len(state.Terminals) != 0 {
		t.Fatalf("terminals besides the workers: %v", state.Terminals)
	}
	// The stand-in's log does work.
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	if err := exec.CommandContext(ctx, app, "ls").Run(); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(log); err != nil || string(data) != "ls\n" {
		t.Fatalf("the log of the stand-in: %v %q", err, data)
	}
}

// watched seeds the round's Core with its team and with terminals that run an
// observer and are registered nowhere: two live ones, one finished and one
// that is then removed.
func (r *returnRound) watched() {
	t := r.t
	t.Helper()
	var records []herdr.Terminal
	for _, record := range r.team.Records {
		record.Status = "idle"
		records = append(records, record)
	}
	observer := func(address, name, state, cwd string, pid uint32) herdr.Terminal {
		return herdr.Terminal{Address: address, Name: name, Program: "/usr/local/bin/hc", CWD: cwd, State: state, PID: pid, CreatedMS: 20, Status: "unknown"}
	}
	records = append(records,
		observer("t7", "wf-impl-watch", "live", r.dir, 501),
		observer("t8", "wf-rev-watch", "live", filepath.Join(r.dir, "wt", "repo", "a"), 502),
		observer("t9", "wf-orch-watch", "finished", r.dir, 503),
		observer("t10", "wf-impl-watch-2", "finished", r.dir, 504))
	r.runtime.Seed(t, records...)
	r.hc("rm", "t10")
}

var changing = []struct {
	pattern *regexp.Regexp
	with    string
}{
	{regexp.MustCompile(`\d{4}-\d\d-\d\d`), "<date>"},
	{regexp.MustCompile(`\d\d:\d\d(:\d\d)?`), "<time>"},
	{regexp.MustCompile(`\b\d+ ?(ms|s|min|h)\b`), "<span>"},
	{regexp.MustCompile(`\b\d+(\.\d+)? ?(GB|Gi)\b`), "<size>"},
	{regexp.MustCompile(`\b[0-9a-f]{7,40}\b`), "<sha>"},
}

// apart is a result without the times and the places that differ by round.
func (r *observerRound) apart(text string) string {
	text = strings.ReplaceAll(text, r.dir, "<round>")
	text = strings.ReplaceAll(text, filepath.Dir(r.dir), "<root>")
	for _, c := range changing {
		text = c.pattern.ReplaceAllString(text, c.with)
	}
	return text
}

func TestObserversObserverTerminals(t *testing.T) {
	// results runs the list, the status, a prompt, the page and close.
	results := func(observed bool) map[string]string {
		r := newReturnRound(t)
		closable(t, r.dir)
		if observed {
			r.watched()
		}
		got := map[string]string{}
		run := func(name string, argv ...string) {
			code, out, errOut := r.factory(r.assistant, argv...)
			got[name] = r.apart(strings.Join([]string{string(rune('0' + code)), out, errOut}, "\n"))
		}
		run("list", "agents", "list")
		run("status", "status")
		from := len(r.core.Log(t))
		run("prompt", "agents", "send", "wf-impl", "--text", "go on")
		got["prompted"] = strings.Repeat("sent ", r.prompts(from, "t2"))
		got["page"] = r.apart(r.page(r.assistant))
		run("close", "close")
		if !strings.HasPrefix(got["close"], "0\n") {
			t.Fatalf("close: %s", got["close"])
		}
		return got
	}
	without, with := results(false), results(true)
	if without["prompted"] != "sent " || !strings.Contains(without["list"], "wf-impl") || !strings.Contains(without["page"], "wf-impl") {
		t.Fatalf("the round without observers: %v", without)
	}
	for name, want := range without {
		if with[name] != want {
			t.Errorf("%s differs with observers:\n%s\nwithout them:\n%s", name, with[name], want)
		}
		if strings.Contains(with[name], "-watch") {
			t.Errorf("%s names an observer: %s", name, with[name])
		}
	}
}

// lockedBuffer collects the output of a process while the test reads it.
type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.data.String()
}

func TestObserversDashboardStops(t *testing.T) {
	r := newReturnRound(t)
	r.watched()
	state := filepath.Join(r.dir, "state")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // clock-bound
	defer cancel()
	watcher := exec.CommandContext(ctx, builtProgram(t), "serve", "--factory", r.dir)
	watcher.Dir, watcher.Env = r.dir, r.assistant
	served := &lockedBuffer{}
	watcher.Stdout, watcher.Stderr = served, served
	if err := watcher.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := watcher.Process.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}
		if err := watcher.Wait(); err != nil {
			t.Errorf("serve: %v %s", err, served.String())
		}
	}()
	// The line comes first: a probe takes serve's own lock for a moment, and a serve that
	// asks for the lock in that moment ends.
	until(t, "serve", func() bool { return strings.Contains(served.String(), "serve: running") && serve.ProbeServe(state) })

	// now is the register, the terminals of Core and the process of serve.
	now := func() string {
		t.Helper()
		var all strings.Builder
		for _, path := range []string{filepath.Join(state, "terminals.json"), filepath.Join(r.runtime.State, "state.json")} {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			all.Write(data)
		}
		if !serve.ProbeServe(state) || serve.ReadServePID(state) != watcher.Process.Pid {
			t.Fatalf("serve does not run: %d %s", serve.ReadServePID(state), served.String())
		}
		return all.String()
	}
	for _, end := range []struct {
		how    string
		signal os.Signal
		clean  bool
	}{
		{"by a signal", os.Kill, false},
		{"by its own stop", os.Interrupt, true},
	} {
		view, body := r.dashboard(r.assistant)
		if !strings.Contains(body, "wf-impl") {
			t.Fatalf("the dashboard shows no team: %.500s", body)
		}
		before := now()
		if err := view.Process.Signal(end.signal); err != nil {
			t.Fatal(err)
		}
		if err := view.Wait(); (err == nil) != end.clean {
			t.Fatalf("the dashboard ended %s: %v", end.how, err)
		}
		if after := now(); after != before {
			t.Fatalf("after the dashboard ended %s:\n%s\nbefore:\n%s", end.how, after, before)
		}
	}
	// serve still reads Core: a keep reaches it.
	r.hc("keep", "t2")
	until(t, "the warning of serve", func() bool { return strings.Contains(served.String(), "Core worker wf-impl is kept") })
}
