package cli

// factory pending with the compiled CLI: waits that are processes of their own,
// and the documented order for coming back. Core is the fake one and nothing
// leaves loopback.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// child is a command that the test started, and alone may signal.
type child struct {
	t    *testing.T
	cmd  *exec.Cmd
	out  buffer
	done chan struct{}
}

// startChild starts a command and ends it, within a limit, when the test does.
func startChild(t *testing.T, cmd *exec.Cmd) *child {
	t.Helper()
	k := &child{t: t, cmd: cmd, done: make(chan struct{})}
	cmd.Stdout, cmd.Stderr = &k.out, &k.out
	cmd.WaitDelay = 10 * time.Second // clock-bound
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		_ = cmd.Wait()
		close(k.done)
	}()
	t.Cleanup(func() {
		select {
		case <-k.done:
			return
		default:
		}
		k.end()
	})
	return k
}

// end asks the child to stop, and kills it when it does not within a limit.
func (k *child) end() {
	k.t.Helper()
	_ = k.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-k.done:
		return
	case <-time.After(10 * time.Second): // clock-bound
	}
	_ = k.cmd.Process.Kill()
	k.ended()
}

func (k *child) ended() {
	k.t.Helper()
	select {
	case <-k.done:
	case <-time.After(20 * time.Second): // clock-bound
		k.t.Fatalf("%v did not end:\n%s", k.cmd.Args, k.out.String())
	}
}

// waitLine is the line of pending on the wait of an actor.
func waitLine(out, actor string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.HasPrefix(l, "wait of "+actor+": ") {
			return l
		}
	}
	return ""
}

// reading is what pending prints for an agent. It is a child too, so that a
// reading that hangs ends within a limit.
func (c *compiledCore) reading(actor string) string {
	c.t.Helper()
	k := startChild(c.t, c.command(actor, "pending"))
	k.ended()
	if code := k.cmd.ProcessState.ExitCode(); code != 0 {
		c.t.Fatalf("pending for %q: exit %d\n%s", actor, code, k.out.String())
	}
	return k.out.String()
}

// sees returns once pending, read by an agent, names the process of a wait
// that the test started.
func (c *compiledCore) sees(reader, actor string, k *child) string {
	c.t.Helper()
	want := "wait of " + actor + ": runs, process " + strconv.Itoa(k.cmd.Process.Pid) + "."
	var line string
	until(c.t, want, func() bool {
		line = waitLine(c.reading(reader), actor)
		return strings.HasPrefix(line, want)
	})
	return line
}

func TestPendingProcess(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	c := compiledRound(t, buildServeBinary(t))
	const none = "wait of assistant: none runs"
	mark := filepath.Join(c.dir, "state", "cursors", "assistant.wait")
	read := func() string { return waitLine(c.reading(""), "assistant") }

	if line := read(); line != none {
		t.Fatalf("before any wait: %q", line)
	}
	killed := startChild(t, c.command("", "wait", "--limit", "60"))
	line := c.sees("", "assistant", killed)
	if pid := strconv.Itoa(killed.cmd.Process.Pid); !strings.HasSuffix(line, "kill "+pid+".") {
		t.Fatalf("no command for %s: %q", pid, line)
	}
	if err := killed.cmd.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	killed.ended()
	if _, err := os.Stat(mark); err != nil {
		t.Fatalf("the killed wait left no mark: %v", err)
	}
	if line := read(); line != none {
		t.Errorf("after SIGKILL: %q", line)
	}

	limited := startChild(t, c.command("", "wait", "--limit", "4"))
	c.sees("", "assistant", limited)
	limited.ended()
	if code := limited.cmd.ProcessState.ExitCode(); code != 0 ||
		!bytes.Contains([]byte(limited.out.String()), []byte("nothing new after 4 s")) {
		t.Fatalf("the wait at its limit: %d\n%s", code, limited.out.String())
	}
	if line := read(); line != none {
		t.Errorf("after the limit: %q", line)
	}
}

// The actors of the documented order. The assistant is the caller that Core
// does not know.
const (
	theAssistant    = ""
	theOrchestrator = "wf-orchestrator"
	resumePrompt    = "Resume: read PLAN.md and board/STATUS.md, then hand every open item back as your role says."
)

// done is one step of the order: who did it, what, and what it printed.
type done struct{ actor, what, out string }

// orderRound is a scratch round with an orchestrator that Core knows, in which
// each documented step is run by its actor and written down.
type orderRound struct {
	*compiledCore
	steps []done
}

func newOrderRound(t *testing.T, exe string) *orderRound {
	t.Helper()
	c := compiledRound(t, exe)
	write(t, filepath.Join(c.dir, "team.tsv"),
		theOrchestrator+"\torchestrator\tpi\tnone\t--append-system-prompt {role_file}\n")
	c.rt.SeedTeam(t, herdrtest.RegisterTeam(t, c.dir, nil), "idle")
	o := &orderRound{compiledCore: c}
	o.record(theOrchestrator, "item.added", "A", map[string]any{"title": "Item A", "kind": "maintenance",
		"source": "plan", "worktrees": []any{map[string]any{"repo": "demo", "path": "wt/demo/a", "branch": "a", "base": "origin/main"}}})
	// A command writes board/STATUS.md, with the Decisions that the order reads.
	o.does(theAssistant, "decide", "--text", "The order of this round is the documented one.", "--by", "operator")
	// The orchestrator has read it: a wait of its own starts with nothing new.
	o.does(theOrchestrator, "inbox")
	o.steps = nil
	return o
}

// record writes an event of the scene to the log, and returns its seq.
func (o *orderRound) record(actor, typ, item string, data map[string]any) int64 {
	o.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		o.t.Fatal(err)
	}
	e := board.Event{Actor: actor, Type: typ, Data: raw}
	if item != "" {
		e.Item = &item
	}
	log, err := eventlog.Open(o.dir, time.Now, "0.4.0")
	if err != nil {
		o.t.Fatal(err)
	}
	written, err := log.Append(e, nil)
	if err != nil {
		o.t.Fatal(err)
	}
	return written.Seq
}

// does runs one step of an actor to its end, which has to be a success.
func (o *orderRound) does(actor string, args ...string) string {
	o.t.Helper()
	k := startChild(o.t, o.command(actor, args...))
	k.ended()
	out := k.out.String()
	if code := k.cmd.ProcessState.ExitCode(); code != 0 {
		o.t.Fatalf("%q %v: exit %d\n%s", actor, args, code, out)
	}
	o.steps = append(o.steps, done{actor, args[0], out})
	return out
}

// reads is a step that reads a file of the round.
func (o *orderRound) reads(actor, path string) {
	o.t.Helper()
	o.steps = append(o.steps, done{actor, "reads " + path, readFile(o.t, filepath.Join(o.dir, path))})
}

// waits starts a wait of an actor, which would end by itself within a minute.
func (o *orderRound) waits(actor string) *child {
	o.t.Helper()
	o.steps = append(o.steps, done{actor: actor, what: "new wait"})
	return startChild(o.t, o.command(actor, "wait", "--limit", "60"))
}

// shownBefore checks that readings of an actor listed the events as open
// before that actor started its new wait.
func (o *orderRound) shownBefore(actor string, seqs ...int64) {
	o.t.Helper()
	var shown []int64
	for _, s := range o.steps {
		if s.actor != actor {
			continue
		}
		if s.what == "new wait" {
			for _, seq := range seqs {
				if !slices.Contains(shown, seq) {
					o.t.Errorf("%q started its new wait before a reading showed #%d: %v", actor, seq, shown)
				}
			}
			return
		}
		if s.what == "pending" {
			shown = append(shown, seqsUnder(s.out, "== Open for ")...)
		}
	}
	o.t.Errorf("%q started no new wait", actor)
}

// printedOnce checks that a wait ended with an event in its output, once.
func printedOnce(t *testing.T, k *child, seq int64) string {
	t.Helper()
	k.ended()
	out := k.out.String()
	if n := strings.Count(out, "#"+strconv.FormatInt(seq, 10)+" "); n != 1 || k.cmd.ProcessState.ExitCode() != 0 {
		t.Errorf("the wait printed #%d %d times:\n%s", seq, n, out)
	}
	return out
}

func wantSays(t *testing.T, out string, clauses ...string) {
	t.Helper()
	for _, clause := range clauses {
		if !strings.Contains(out, clause) {
			t.Errorf("no %q in:\n%s", clause, out)
		}
	}
}

func TestPendingOrder(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	exe := buildServeBinary(t)
	const held = "the round is held: no move is listed until it resumes"

	t.Run("held", func(t *testing.T) {
		o := newOrderRound(t, exe)
		merge := o.record(theOrchestrator, "merge.requested", "A",
			map[string]any{"repo": "demo", "branch": "a", "commit": "1111111", "against": "2222222"})
		question := o.record(theOrchestrator, "question.asked", "A",
			map[string]any{"audience": "assistant", "blocking": true, "question": "Approve the merge?"})
		o.record(theOrchestrator, "item.assigned", "", map[string]any{"to": "wf-tester", "step": "verify"})
		paused := o.record("wf-tester", "step.paused", "", map[string]any{"step": "verify"})
		// All three are shown before the hold.
		wantSays(t, o.does(theAssistant, "inbox"), "merge.requested", "question.asked")
		wantSays(t, o.does(theOrchestrator, "inbox"), "step.paused")
		o.does(theOrchestrator, "hold", "--text", "Pause")

		// The assistant: agents and watcher, the old wait, then the Resume
		// prompt first, and short waits while the round is held.
		o.does(theAssistant, "agents", "list")
		o.does(theAssistant, "status")
		wantSays(t, o.does(theAssistant, "pending"), "wait of assistant: none runs", held)
		o.does(theAssistant, "agents", "send", "orchestrator", "--text", resumePrompt)
		o.does(theAssistant, "wait", "--limit", "1")
		wantSays(t, o.does(theAssistant, "pending"), held)

		// The orchestrator, on that prompt.
		wantSays(t, o.does(theOrchestrator, "pending"), "wait of "+theOrchestrator+": none runs", held)
		o.does(theOrchestrator, "resume")
		o.does(theOrchestrator, "pending")
		o.does(theOrchestrator, "status")
		o.reads(theOrchestrator, "board/STATUS.md")
		its := o.waits(theOrchestrator)
		o.sees(theOrchestrator, theOrchestrator, its)

		// The assistant again: the round is no longer held.
		o.does(theAssistant, "wait", "--limit", "1")
		if out := o.does(theAssistant, "pending"); strings.Contains(out, held) {
			t.Errorf("still held:\n%s", out)
		}
		o.does(theAssistant, "status")
		o.reads(theAssistant, "board/STATUS.md")
		mine := o.waits(theAssistant)
		o.sees(theAssistant, "assistant", mine)

		o.shownBefore(theAssistant, merge, question)
		o.shownBefore(theOrchestrator, paused)
	})

	t.Run("an old wait of the orchestrator", func(t *testing.T) {
		o := newOrderRound(t, exe)
		o.record(theOrchestrator, "item.assigned", "A", map[string]any{"to": "wf-spec", "step": "requirements"})
		o.record(theOrchestrator, "question.asked", "A",
			map[string]any{"audience": "operator", "blocking": true, "question": "Which one?"})
		old := startChild(t, o.command(theOrchestrator, "wait", "--limit", "60"))
		line := o.sees(theOrchestrator, theOrchestrator, old)
		if pid := strconv.Itoa(old.cmd.Process.Pid); !strings.HasSuffix(line, "kill "+pid+".") {
			t.Fatalf("no command for %s: %q", pid, line)
		}
		old.end() // the command that pending gave, on the child that it names
		wantSays(t, o.does(theOrchestrator, "pending"), "wait of "+theOrchestrator+": none runs")
		o.does(theOrchestrator, "status")
		o.reads(theOrchestrator, "board/STATUS.md")

		// After the last reading a step closes, and an answer arrives whose
		// prompt is delivered.
		closed := o.record("wf-spec", "step.done", "A", map[string]any{"step": "requirements"})
		o.does(theAssistant, "answer", "1", "--text", "The first.", "--by", "operator")
		out := printedOnce(t, o.waits(theOrchestrator), closed)
		if strings.Contains(out, "question.answered") {
			t.Errorf("the answer of the delivered prompt is printed again:\n%s", out)
		}
		wantSays(t, o.does(theOrchestrator, "wait", "--limit", "1"), "nothing new")
	})

	t.Run("an old wait of the assistant", func(t *testing.T) {
		o := newOrderRound(t, exe)
		old := startChild(t, o.command(theAssistant, "wait", "--limit", "60"))
		o.does(theAssistant, "agents", "list")
		o.does(theAssistant, "status")
		line := o.sees(theAssistant, "assistant", old)
		if pid := strconv.Itoa(old.cmd.Process.Pid); !strings.HasSuffix(line, "kill "+pid+".") {
			t.Fatalf("no command for %s: %q", pid, line)
		}
		old.end()
		wantSays(t, o.does(theAssistant, "pending"), "wait of assistant: none runs")
		o.does(theAssistant, "status")
		o.reads(theAssistant, "board/STATUS.md")
		o.does(theAssistant, "agents", "send", "orchestrator", "--text", resumePrompt)

		question := o.record(theOrchestrator, "question.asked", "A",
			map[string]any{"audience": "assistant", "blocking": true, "question": "Proceed?"})
		printedOnce(t, o.waits(theAssistant), question)
		if out := o.does(theAssistant, "wait", "--limit", "1"); strings.Contains(out, "question.asked") {
			t.Errorf("the question is printed again:\n%s", out)
		}
	})

	t.Run("only the assistant was lost", func(t *testing.T) {
		o := newOrderRound(t, exe)
		o.record(theOrchestrator, "item.assigned", "A", map[string]any{"to": "wf-spec", "step": "requirements"})
		its := o.waits(theOrchestrator)
		o.sees(theOrchestrator, theOrchestrator, its)

		o.does(theAssistant, "agents", "list")
		o.does(theAssistant, "status")
		running := "wait of " + theOrchestrator + ": runs, process " + strconv.Itoa(its.cmd.Process.Pid) + "."
		wantSays(t, o.does(theAssistant, "pending"), "wait of assistant: none runs", running)
		o.does(theAssistant, "agents", "send", "orchestrator", "--text", resumePrompt)

		// The prompt arrives while the wait of its session runs: it starts
		// no other.
		wantSays(t, o.does(theOrchestrator, "pending"), running)
		o.does(theOrchestrator, "status")
		o.reads(theOrchestrator, "board/STATUS.md")
		mine := o.waits(theAssistant)
		o.sees(theAssistant, "assistant", mine)
		printedOnce(t, its, o.record("wf-spec", "step.done", "A", map[string]any{"step": "requirements"}))
	})
}
