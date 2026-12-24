package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// The prompts that the installed rules give after a return.
const (
	workerPrompt       = "Read your board and inbox, then go on with the step or close it."
	orchestratorPrompt = "Read your inbox, act on it and start your wait."
)

// returnRound is a round over the stand-in with one open step, held by the
// implementer. The test acts as the two agents and the assistant and follows
// the installed rules.
type returnRound struct {
	*observerRound
	orch, impl, assistant []string
	head                  string
}

func newReturnRound(t *testing.T) *returnRound {
	t.Helper()
	o := newObserverRound(t)
	r := &returnRound{observerRound: o, assistant: o.plainShell()}
	home := "HOME=" + os.Getenv("HOME")
	r.orch = shell(append(o.runtime.Caller(o.launch("wf-orch")), home)...)
	r.impl = shell(append(o.runtime.Caller(o.launch("wf-impl")), home)...)
	if err := os.WriteFile(filepath.Join(o.dir, "factory.env"), []byte("ROUND=\"wf-test\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	worktree := filepath.Join(o.dir, "wt", "repo", "a")
	if err := os.MkdirAll(worktree, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", worktree, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "a")
	git("commit", "-q", "--allow-empty", "-m", "base")
	r.head = git("rev-parse", "HEAD")
	log, err := eventlog.Open(o.dir, time.Now, "0.10.0")
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"title": "Item A", "kind": "maintenance", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "repo", "path": "wt/repo/a", "branch": "a", "base": r.head}}})
	if err != nil {
		t.Fatal(err)
	}
	item := "A"
	if _, err := log.Append(board.Event{Actor: "wf-orch", Type: "item.added", Item: &item, Data: data}, nil); err != nil {
		t.Fatal(err)
	}
	return r
}

// ok runs one command that has to succeed and returns all that it printed.
func (r *returnRound) ok(env []string, argv ...string) string {
	r.t.Helper()
	code, out, errOut := r.factory(env, argv...)
	if code != 0 {
		r.t.Fatalf("%v: %d %q %q", argv, code, out, errOut)
	}
	return out + errOut
}

// hc is what a window or an agent's CLI does to a terminal.
func (r *returnRound) hc(args ...string) {
	r.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(r.core.Bin, "hc"), args...)
	cmd.Env = r.assistant
	if out, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("hc %v: %v %s", args, err, out)
	}
}

// release is the person's step: the prepared command, run as written.
func (r *returnRound) release(name, address string) {
	r.t.Helper()
	file := r.commands(r.assistant, name)
	if len(file) != 1 {
		r.t.Fatalf("release of %s: %v", name, file)
	}
	r.person(file[0], true, "keep", address, "--off")
	for _, line := range strings.Split(r.ok(r.assistant, "agents", "list"), "\n") {
		if strings.HasPrefix(line, name+" ") && strings.HasSuffix(strings.TrimSpace(line), "kept") {
			r.t.Fatalf("still kept: %s", line)
		}
	}
}

// ownWait is one `wait` in its own process.
type ownWait struct {
	t    *testing.T
	out  bytes.Buffer
	done chan error
}

// waits starts a wait and returns once it follows the round's Core, which it
// does after it has said that it runs, or once it has ended at once.
func (r *returnRound) waits(env []string, limit string) *ownWait {
	t := r.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second) // clock-bound
	from := len(r.core.Log(t))
	cmd := exec.CommandContext(ctx, builtProgram(t), "wait", "--limit", limit, "--factory", r.dir)
	cmd.Dir, cmd.Env = r.dir, env
	w := &ownWait{t: t, done: make(chan error, 1)}
	cmd.Stdout, cmd.Stderr = &w.out, &w.out
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() {
		w.done <- cmd.Wait()
		close(w.done)
	}()
	t.Cleanup(func() {
		cancel()
		<-w.done
	})
	until(t, "the subscription of the wait", func() bool {
		if len(w.done) > 0 {
			return true
		}
		for _, c := range r.core.Log(t)[from:] {
			if c.Method == "events.subscribe" {
				return true
			}
		}
		return false
	})
	return w
}

// ends waits for the end of the wait and checks that it says all of want.
func (w *ownWait) ends(want ...string) {
	w.t.Helper()
	select {
	case err := <-w.done:
		if err != nil {
			w.t.Fatalf("wait: %v %s", err, w.out.String())
		}
	case <-time.After(30 * time.Second): // clock-bound
		w.t.Fatal("the wait did not end")
	}
	for _, text := range want {
		if !strings.Contains(w.out.String(), text) {
			w.t.Fatalf("the wait lacks %q:\n%s", text, w.out.String())
		}
	}
}

// prompts counts the inputs that Core took for a terminal since from.
func (r *returnRound) prompts(from int, address string) int {
	n := 0
	for _, c := range r.core.Log(r.t)[from:] {
		if c.Method == "terminal.send" && c.Address == address {
			n++
		}
	}
	return n
}

func (r *returnRound) ask(subject string) {
	r.t.Helper()
	question, err := json.Marshal(map[string]any{"audience": "operator", "blocking": true,
		"question": subject + " `bin/factory agents commands " + subject + "` prepares the release.",
		"options":  []string{"A release it", "B leave it"}, "recommended": "A", "reason": "the step is open",
		"risk": "none", "waiting": "wf-impl"})
	if err != nil {
		r.t.Fatal(err)
	}
	path := filepath.Join(r.t.TempDir(), "question.json")
	if err := os.WriteFile(path, question, 0600); err != nil {
		r.t.Fatal(err)
	}
	r.ok(r.orch, "ask", "--file", path, "--item", "A")
}

func (r *returnRound) finish(env []string) (int, string) {
	r.t.Helper()
	code, out, errOut := r.factory(env, "done", "A", "--step", "implementation", "--commit", r.head)
	return code, out + errOut
}

func (r *returnRound) assign() string {
	r.t.Helper()
	out := r.ok(r.orch, "assign", "A", "--to", "wf-impl", "--step", "implementation")
	r.ok(r.impl, "inbox")
	return out
}

func TestObserversReturnToWork(t *testing.T) {
	t.Run("a worker, then the orchestrator", func(t *testing.T) {
		r := newReturnRound(t)
		for _, env := range [][]string{r.orch, r.impl, r.assistant} {
			r.ok(env, "inbox")
		}
		r.assign()
		r.hc("report", "t2", "working")

		// The worker is kept while it works: the orchestrator hears of it, and
		// the worker's own closing command is refused.
		orch := r.waits(r.orch, "30")
		from := len(r.core.Log(t))
		r.hc("keep", "t2")
		orch.ends("agent wf-impl: kept:")
		if code, out := r.finish(r.impl); code == 0 || !strings.Contains(out, "keep is set") {
			t.Fatalf("done of a kept worker: %d %s", code, out)
		}

		// The orchestrator asks, the assistant hears the question, the person
		// releases and the answer ends the orchestrator's next wait.
		assistant := r.waits(r.assistant, "30")
		r.ask("wf-impl")
		assistant.ends("wf-impl")
		orch = r.waits(r.orch, "30")
		r.release("wf-impl", "t2")
		r.ok(r.assistant, "answer", "1", "--text", "released", "--by", "operator")
		orch.ends("released")

		// The worker's turn ends. The orchestrator looks first and prompts it
		// once; the worker closes its step.
		r.hc("report", "t2", "idle")
		if list := r.ok(r.orch, "agents", "list"); !strings.Contains(list, "idle") {
			t.Fatal(list)
		}
		if board := r.ok(r.orch, "show", "A"); !strings.Contains(board, "wf-impl") {
			t.Fatal(board)
		}
		r.ok(r.orch, "agents", "send", "wf-impl", "--text", workerPrompt)
		r.ok(r.impl, "inbox")
		if code, out := r.finish(r.impl); code != 0 {
			t.Fatalf("done after the return: %d %s", code, out)
		}
		if w, o := r.prompts(from, "t2"), r.prompts(from, "t1"); w != 1 || o != 0 {
			t.Fatalf("prompts: %d to the worker, %d to the orchestrator", w, o)
		}

		// The orchestrator is kept when an answer arrives.
		r.ok(r.orch, "inbox")
		r.ask("wf-rev")
		r.waits(r.assistant, "30").ends("wf-rev")
		assistant = r.waits(r.assistant, "30")
		from = len(r.core.Log(t))
		r.hc("keep", "t1")
		assistant.ends("agent wf-orch: kept:")
		out := r.ok(r.assistant, "answer", "2", "--text", "leave it until morning", "--by", "operator", "--changed")
		if !strings.Contains(out, "nothing was sent to wf-orch") || r.prompts(from, "t1") != 0 {
			t.Fatalf("answer to a kept orchestrator: %d prompts, %s", r.prompts(from, "t1"), out)
		}
		r.release("wf-orch", "t1")
		r.ok(r.assistant, "agents", "send", "wf-orch", "--text", orchestratorPrompt)
		if inbox := r.ok(r.orch, "inbox"); !strings.Contains(inbox, "leave it until morning") {
			t.Fatal(inbox)
		}
		r.waits(r.orch, "1").ends()
		if o, w := r.prompts(from, "t1"), r.prompts(from, "t2"); o != 1 || w != 0 {
			t.Fatalf("prompts: %d to the orchestrator, %d to the worker", o, w)
		}
	})

	// A delivery whose reply was lost may have arrived: after the return the
	// rules send nothing, and no command of the round sends it again.
	lost := func(r *returnRound) {
		r.t.Helper()
		if err := os.WriteFile(filepath.Join(r.core.Bin, "drop-send"), nil, 0600); err != nil {
			r.t.Fatal(err)
		}
	}
	t.Run("an unconfirmed prompt to the worker", func(t *testing.T) {
		r := newReturnRound(t)
		from := len(r.core.Log(t))
		lost(r)
		if out := r.assign(); !strings.Contains(out, "could not confirm") {
			t.Fatalf("assign: %s", out)
		}
		r.hc("report", "t2", "working")
		r.hc("keep", "t2")
		r.release("wf-impl", "t2")
		r.hc("report", "t2", "idle")
		r.ok(r.orch, "inbox")
		r.ok(r.impl, "inbox")
		r.waits(r.orch, "1").ends()
		r.waits(r.assistant, "1").ends()
		if n := r.prompts(from, "t2"); n != 1 {
			t.Fatalf("%d prompts to the worker", n)
		}
	})
	t.Run("an unconfirmed prompt to the orchestrator", func(t *testing.T) {
		r := newReturnRound(t)
		r.ok(r.orch, "inbox")
		r.ask("wf-rev")
		from := len(r.core.Log(t))
		lost(r)
		if out := r.ok(r.assistant, "answer", "1", "--text", "released", "--by", "operator"); !strings.Contains(out, "could not confirm") {
			t.Fatalf("answer: %s", out)
		}
		r.hc("keep", "t1")
		r.release("wf-orch", "t1")
		r.ok(r.orch, "inbox")
		r.waits(r.orch, "1").ends()
		r.waits(r.assistant, "1").ends()
		if n := r.prompts(from, "t1"); n != 1 {
			t.Fatalf("%d prompts to the orchestrator", n)
		}
	})

	t.Run("a held round", func(t *testing.T) {
		r := newReturnRound(t)
		r.assign()
		r.hc("report", "t2", "working")
		from := len(r.core.Log(t))
		r.hc("keep", "t2")
		r.ok(r.orch, "hold", "--text", "the operator stops for the night")
		r.release("wf-impl", "t2")
		r.hc("report", "t2", "idle")
		r.ok(r.orch, "inbox")
		// The prompt waits for the resume: the round says that it is held.
		if status := r.ok(r.orch, "status"); !strings.Contains(strings.ToLower(status), "held") && !strings.Contains(strings.ToLower(status), "paused") {
			t.Fatal(status)
		}
		if n := r.prompts(from, "t2"); n != 0 {
			t.Fatalf("%d prompts while held", n)
		}
		r.ok(r.assistant, "resume")
		r.ok(r.orch, "agents", "send", "wf-impl", "--text", workerPrompt)
		if n := r.prompts(from, "t2"); n != 1 {
			t.Fatalf("%d prompts after the resume", n)
		}
		if code, out := r.finish(r.impl); code != 0 {
			t.Fatalf("done: %d %s", code, out)
		}
	})
}
