package cli

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// asking is a fixture with question 3, asked by the orchestrator.
func asking(t *testing.T) *fixture {
	t.Helper()
	f := waiting(t)
	for range [3]int{} {
		f.put(orch, "question.asked", "", map[string]any{"audience": "assistant", "blocking": false, "question": "q?"}, "")
	}
	return f
}

var answerThree = []string{"answer", "3", "--text", "yes"}

const answeredLine = "#6 12:00 assistant question.answered - question 3 by assistant\n    yes\n"

// promptsTo are the prompts that the fake Herdr was asked to send to an agent.
func promptsTo(f *fixture, agent string) int {
	n := 0
	for _, c := range f.herdr.Accepted() {
		if c.Method == "terminal.send" && c.Address == f.rig.Register.Members[agent].Address {
			n++
		}
	}
	return n
}

func (f *fixture) record(actor string) string {
	return f.bytesOf(f.at("state", "cursors", actor+".prompted"))
}

// showsNothing expects the next wait of an actor to end only at its limit.
func (f *fixture) showsNothing(pane string) {
	f.t.Helper()
	w := f.start(pane, "--limit", "60")
	w.goesOn()
	w.advance(time.Minute) // clock-bound
	if r := w.result(); r.code != 0 || !strings.HasPrefix(r.stdout, "nothing new after 60 s\n") {
		f.t.Fatalf("the next wait: %d %q %q", r.code, r.stdout, r.stderr)
	}
}

func TestWait_R7_AC3_NoPromptWhileWaiting(t *testing.T) {
	f := asking(t)
	w := f.start(pOrch)
	f.ok(noPane, answerThree...).want(t, 0, "", "")
	if n := promptsTo(f, orch); n != 0 {
		t.Fatalf("%d prompts to a waiting agent", n)
	}
	w.clock.Advance(tick)
	w.result().want(t, 0, "events #1..#6\n"+answeredLine+allWorking, "")
	if got := f.record(orch); got != "(no file)" {
		t.Errorf("a record of a prompt that was not sent: %q", got)
	}
}

func TestWait_R7_AC4_PromptWithoutWait(t *testing.T) {
	for name, end := range map[string]func(w *running){
		"after a wait at its limit": func(w *running) { w.advance(time.Minute) }, // clock-bound
		"after a stopped wait":      func(w *running) { w.signals <- syscall.SIGTERM },
	} {
		t.Run(name, func(t *testing.T) {
			f := asking(t)
			w := f.start(pOrch, "--limit", "60")
			end(w)
			w.result()
			f.ok(noPane, answerThree...)
			if n := promptsTo(f, orch); n != 1 {
				t.Fatalf("%d prompts", n)
			}
			want := "factory: question 3 is answered by assistant. The answer: yes"
			if got := f.herdr.Accepted()[0].Text; got != want {
				t.Errorf("the prompt: %q", got)
			}
		})
	}
}

func TestWait_R7_AC5_Delivered(t *testing.T) {
	t.Run("an answer", func(t *testing.T) {
		f := asking(t)
		f.ok(noPane, answerThree...)
		if got := f.record(orch); got != "6\n" {
			t.Fatalf("the record: %q", got)
		}
		f.showsNothing(pOrch)
		// --since reads it again.
		if r := f.ok(pOrch, "inbox", "--since", "0"); !strings.Contains(r.stdout, answeredLine) {
			t.Errorf("%q", r.stdout)
		}
	})
	t.Run("a prompt that Herdr refuses", func(t *testing.T) {
		f := asking(t)
		f.herdr.Before = func(context.Context, herdrtest.Request) error { return os.ErrPermission }
		r := f.ok(noPane, answerThree...)
		if !strings.Contains(r.stderr, "warning") {
			t.Errorf("stderr %q", r.stderr)
		}
		f.herdr.Before = nil
		if got := f.record(orch); got != "(no file)" {
			t.Fatalf("the record: %q", got)
		}
		w := f.launch(pOrch, "wait").result()
		if w.code != 0 || !strings.Contains(w.stdout, answeredLine) {
			t.Fatalf("%d %q %q", w.code, w.stdout, w.stderr)
		}
	})
	t.Run("an approval and the answer to its question", func(t *testing.T) {
		f, dir := approvable(t)
		f.zone = time.UTC
		f.readRound("design", at(f.head(dir)))
		for name := range paneOf {
			f.report(name, "working", 100)
		}
		f.ok(pOrch, "inbox")
		f.ok(pOrch, "ask", "--approval", "A", "design")
		before := f.seq()
		f.ok(noPane, "approve", "A", "design")
		if got := f.types(before); len(got) != 2 || got[0] != "approval" || got[1] != "question.answered" {
			t.Fatalf("approve wrote %v", got)
		}
		if n := promptsTo(f, orch); n != 1 {
			t.Fatalf("%d prompts", n)
		}
		f.showsNothing(pOrch)
	})
}

func TestWait_R7_AC6_UnderLock(t *testing.T) {
	f := asking(t)
	release := hold(t, f.lockFile(orch))
	reached := make(chan string, 4)
	f.lockHooks = LockHooks{BeforeLock: func(a string) { reached <- a }}
	answer := f.launch(noPane, answerThree...)
	select {
	case actor := <-reached:
		if actor != orch {
			t.Fatalf("waits for the lock of %s", actor)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("the answer did not reach the lock")
	}
	answer.goesOn()
	if got := f.types(0); got[len(got)-1] != "question.answered" {
		t.Fatalf("the log: %v", got)
	}
	if n := promptsTo(f, orch); n != 0 {
		t.Fatalf("%d prompts while the lock is held", n)
	}
	release() // the clock has not moved
	answer.result().want(t, 0, "", "")
	if n := promptsTo(f, orch); n != 1 {
		t.Fatalf("%d prompts", n)
	}
	f.lockHooks = LockHooks{}
	f.showsNothing(pOrch)
}

func TestWait_R7_AC7_MarkAfterLock(t *testing.T) {
	f := asking(t)
	release := hold(t, f.lockFile(orch))
	reached := make(chan string, 4)
	f.lockHooks = LockHooks{BeforeLock: func(a string) { reached <- a }}
	w := f.launch(pOrch, "wait")
	select {
	case actor := <-reached:
		if actor != orch {
			t.Fatalf("waits for the lock of %s", actor)
		}
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("the wait did not reach its lock")
	}
	// The wait is about to block in its lock: it has not marked itself.
	hold(t, f.at("state", "cursors", orch+".wait"))()
	release()
	w.signals <- syscall.SIGTERM
	if r := w.result(); r.code != 143 {
		t.Fatalf("%d %q %q", r.code, r.stdout, r.stderr)
	}
}

func TestWait_R7_AC8_CursorsFolder(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	if _, err := os.Stat(f.at("state", "cursors")); !os.IsNotExist(err) {
		t.Fatalf("state/cursors is there before: %v", err)
	}
	f.ok(pOrch, args("assign A --to wf-spec --step design")...).want(t, 0, "", "")
	if n := promptsTo(f, "wf-spec"); n != 1 {
		t.Fatalf("%d prompts", n)
	}
	if got, want := f.record("wf-spec"), strconv.FormatInt(f.seq(), 10)+"\n"; got != want {
		t.Errorf("the record: %q, want %q", got, want)
	}
}

func TestWait_R7_AC9_Fallback(t *testing.T) {
	t.Run("the lock stays held", func(t *testing.T) {
		f := asking(t)
		hold(t, f.lockFile(orch))
		f.clock = nil
		answer := f.launch(noPane, answerThree...)
		until(t, "the limit of the lock to be asked", func() bool {
			return f.clock.Count(10*time.Second) == 1 // clock-bound
		})
		answer.goesOn()
		if n := promptsTo(f, orch); n != 0 {
			t.Fatalf("%d prompts before the limit", n)
		}
		f.clock.Advance(10 * time.Second) // clock-bound
		r := answer.result()
		lock := filepath.Join("state", "cursors", orch+".lock")
		if r.code != 0 || !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, lock) {
			t.Fatalf("%d %q", r.code, r.stderr)
		}
		if n := promptsTo(f, orch); n != 1 {
			t.Fatalf("%d prompts", n)
		}
		if got := f.record(orch); got != "6\n" {
			t.Errorf("the record: %q", got)
		}
	})
	t.Run("state/cursors cannot hold files", func(t *testing.T) {
		f := asking(t)
		f.write(f.at("state", "cursors"), "")
		f.herdr.ResetCalls()
		r := f.ok(noPane, answerThree...)
		lock := filepath.Join("state", "cursors", orch+".lock")
		record := filepath.Join("state", "cursors", orch+".prompted")
		if !strings.Contains(r.stderr, lock) || !strings.Contains(r.stderr, record) {
			t.Fatalf("the warning: %q", r.stderr)
		}
		if n := promptsTo(f, orch); n != 1 {
			t.Fatalf("%d prompts", n)
		}
		if _, err := os.Stat(f.at("state", "cursors", orch+".prompted")); err == nil {
			t.Error("a record exists")
		}
	})
}
