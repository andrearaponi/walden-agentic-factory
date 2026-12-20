package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/wait"
)

func (f *fixture) checkDelivery(r result, actor string, last int, seq ...int64) {
	f.t.Helper()
	if r.code != 0 || r.stderr != "" || !equal(printed(r.stdout), seq) || f.bytesOf(f.cursorFile(actor)) != fmt.Sprintln(last) {
		f.t.Fatalf("want %v at %d; got %+v, cursor %q", seq, last, r, f.bytesOf(f.cursorFile(actor)))
	}
}

func sameStamp(t *testing.T, name, data string, replace bool) {
	t.Helper()
	old, err := os.Stat(name)
	if err != nil {
		t.Fatal(err)
	}
	file := name
	if replace {
		file += ".new"
	}
	if err := os.WriteFile(file, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(file, old.ModTime(), old.ModTime()); err != nil {
		t.Fatal(err)
	}
	if replace {
		if err := os.Rename(file, name); err != nil {
			t.Fatal(err)
		}
	}
	now, err := os.Stat(name)
	if err != nil || old.Size() != now.Size() || !old.ModTime().Equal(now.ModTime()) || os.SameFile(old, now) == replace {
		t.Fatalf("stamp mismatch: %v %v %v", old, now, err)
	}
}

func TestSlimBoardWaitWake(t *testing.T) {
	const bound = 200 * time.Millisecond // clock-bound
	for i := 0; i < 5; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			f := waiting(t)
			w := f.start(pOrch)
			idle := func() {
				w.advance(bound)
				w.goesOn()
				if w.stdout.String() != "" {
					t.Fatal(w.stdout)
				}
			}
			idle()
			idle()
			idle()
			f.note()
			idle()
			f.done()
			full := f.logBytes()
			f.write(f.at("board", "events.jsonl"), full[:len(full)-1])
			idle()
			f.appendRaw("\n")
			w.clock.Advance(bound)
			r := w.result()
			r.want(t, 0, "events #1..#5\n#5 12:00 wf-spec step.done A design\nfactory show A\n"+allWorking, "")
			f.checkDelivery(r, orch, 5, 5)
		})
	}
	t.Run("replaced assignment", func(t *testing.T) {
		f := waiting(t)
		f.assigned("A", "wf-blue", "design", "")
		w := f.start(pSpec)
		w.advance(bound)
		w.goesOn()
		sameStamp(t, f.at("board", "events.jsonl"), strings.Replace(f.logBytes(), "wf-blue", "wf-spec", 1), true)
		w.clock.Advance(bound)
		f.checkDelivery(w.result(), "wf-spec", 3, 3)
	})
	t.Run("asker before cursor", func(t *testing.T) {
		f := waiting(t)
		f.put("wf-spec", "question.asked", "", map[string]any{"audience": "assistant", "question": "why?", "blocking": false}, "")
		f.ok(pSpec, "inbox")
		w := f.start(pSpec)
		f.put("assistant", "question.answered", "", map[string]any{"number": 1, "by": "assistant", "answer": "yes"}, "")
		w.clock.Advance(bound)
		f.checkDelivery(w.result(), "wf-spec", 4, 4)
	})
}

func TestSlimBoardLockedDelivery(t *testing.T) {
	for _, first := range []string{"inbox", "wait", "prompt", "waiting before prompt"} {
		t.Run(first, func(t *testing.T) {
			f := asking(t)
			switch first {
			case "inbox", "wait":
				w := f.start(pOrch)
				f.done()
				if first == "inbox" {
					f.checkDelivery(f.ok(pOrch, "inbox"), orch, 7, 7)
					w.advance(tick)
					w.goesOn()
					f.done()
					w.clock.Advance(tick)
					f.checkDelivery(w.result(), orch, 9, 9)
				} else {
					w.clock.Advance(tick)
					f.checkDelivery(w.result(), orch, 7, 7)
					f.checkDelivery(f.ok(pOrch, "inbox"), orch, 7)
				}
			case "prompt":
				f.ok(noPane, answerThree...)
				if promptsTo(f, orch) != 1 || f.record(orch) != "6\n" {
					t.Fatal("no delivered prompt")
				}
				w := f.start(pOrch)
				w.advance(tick)
				w.goesOn()
				f.done()
				w.clock.Advance(tick)
				f.checkDelivery(w.result(), orch, 8, 8)
				f.checkDelivery(f.ok(pOrch, "inbox", "--since", "0"), orch, 8, 6, 8)
			case "waiting before prompt":
				w := f.start(pOrch)
				f.ok(noPane, answerThree...)
				w.clock.Advance(tick)
				f.checkDelivery(w.result(), orch, 6, 6)
				if promptsTo(f, orch) != 0 {
					t.Fatal("duplicate prompt")
				}
			}
		})
	}
	for _, action := range []string{"cursor", "prompt", "append", "locked fault", "tick fault"} {
		t.Run(action, func(t *testing.T) {
			f := waiting(t)
			f.setCursor(orch, "2\n")
			busy := make(chan string, 1)
			f.lockHooks = LockHooks{BeforeLock: func(a string) { busy <- a }}
			w := f.start(pOrch)
			before := w.clock.Count(tick)
			if action == "tick fault" {
				f.appendRaw("bad\n")
				w.clock.Advance(tick)
			} else {
				release := hold(t, f.lockFile(orch))
				f.done()
				w.clock.Advance(tick)
				select {
				case a := <-busy:
					if a != orch {
						t.Fatal(a)
					}
				case <-time.After(5 * time.Second): // clock-bound
					t.Fatal("no locked read")
				}
				switch action {
				case "cursor":
					f.setCursor(orch, "4\n")
				case "prompt":
					store := cursors.Store{Dir: f.at("state", "cursors")}
					if err := store.AddPrompted(orch, 4); err != nil {
						t.Fatal(err)
					}
				case "append":
					f.done()
				case "locked fault":
					data := f.logBytes()
					i := strings.LastIndex(data[:len(data)-1], "\n") + 1
					sameStamp(t, f.at("board", "events.jsonl"), data[:i]+"!"+data[i+1:], false)
				}
				release()
			}
			switch action {
			case "append":
				f.checkDelivery(w.result(), orch, 6, 4, 6)
			case "cursor", "prompt":
				w.ticked(before)
				w.goesOn()
				if w.stdout.String() != "" {
					t.Fatal(w.stdout)
				}
				f.done()
				w.clock.Advance(tick)
				f.checkDelivery(w.result(), orch, 6, 6)
				f.checkDelivery(f.ok(pOrch, "inbox", "--since", "0"), orch, 6, 4, 6)
			default:
				r := w.result()
				line := "line 4:"
				if action == "tick fault" {
					line = "line 3:"
				}
				if r.code != 1 || r.stdout != "" || !strings.Contains(r.stderr, line) || !strings.Contains(r.stderr, "factory log verify") || f.bytesOf(f.cursorFile(orch)) != "2\n" {
					t.Fatal(r)
				}
			}
		})
	}
}

func TestSlimBoardWaitLive(t *testing.T) {
	const question = "question 4: open for 30 min, for operator"
	assistant := func(word string, other ...string) string {
		return "agents: wf-orchestrator=" + word + " " + strings.TrimPrefix(statuses(other...), "agents: ")
	}
	for _, tc := range []struct {
		name, pane, actor, report, status string
		minutes                           int
	}{
		{"holder", pOrch, orch, stalled, statuses("wf-spec", "idle"), 20},
		{"assistant holder", noPane, "assistant", "agent wf-spec: free for 45 min, holds A design since 20:41", assistant("working", "wf-spec", "idle"), 45},
		{"no wait", noPane, "assistant", noWait, assistant("idle"), 45},
		{"question", noPane, "assistant", question, assistant("working"), 30},
		{"limit", pOrch, orch, "nothing new after 3600 s", allWorking, 60},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var f *fixture
			switch tc.name {
			case "question":
				f = asked(t)
			case "no wait":
				f = waiting(t)
				f.report(orch, "idle", 200)
			case "limit":
				f = waiting(t)
			default:
				f = held(t)
			}
			f.ok(tc.pane, "inbox")
			w := f.start(tc.pane)
			w.advance(time.Duration(tc.minutes)*time.Minute - tick) // clock-bound
			w.goesOn()
			w.clock.Advance(tick)
			w.result().want(t, 0, tc.report+"\n"+tc.status, "")
			state, err := wait.ReadWatch([]byte(f.bytesOf(f.cursorFile(tc.actor) + ".watch")))
			if err != nil {
				t.Fatal(err)
			}
			switch tc.name {
			case "holder", "assistant holder":
				if !state.Agents["wf-spec"].Spell.Reported[3] {
					t.Fatal("stall not recorded")
				}
			case "question":
				if !state.Questions[4] {
					t.Fatal("question not recorded")
				}
			case "no wait":
				if !state.Agents[orch].Spell.NoWaitReported {
					t.Fatal("no-wait not recorded")
				}
			}
			again := f.start(tc.pane, "--limit", "1")
			again.goesOn()
			again.advance(time.Second) // clock-bound
			again.result().want(t, 0, "nothing new after 1 s\n"+tc.status, "")
			if tc.name == "holder" {
				f.report("wf-spec", "working", 301)
				f.showsNothing(pOrch)
			}
		})
	}
	t.Run("working before expiry", func(t *testing.T) {
		f := held(t)
		f.ok(pOrch, "inbox")
		w := f.start(pOrch, "--limit", "1200")
		w.advance(20*time.Minute - tick) // clock-bound
		w.goesOn()
		f.becomes(w, "wf-spec", "working", 301)
		w.clock.Advance(tick)
		w.result().want(t, 0, "nothing new after 1200 s\n"+allWorking, "")
	})
	t.Run("orchestrator starts and stops", func(t *testing.T) {
		f := waiting(t)
		f.report(orch, "idle", 200)
		f.ok(noPane, "inbox")
		mine := f.start(noPane, "--limit", "7200")
		mine.advance(44 * time.Minute) // clock-bound
		pulse := func() {
			before := f.clock.Count(tick)
			mine.pulse()
			mine.ticked(before)
		}
		pulse()
		its := f.start(pOrch)
		before := f.clock.Count(tick)
		f.clock.Advance(10 * time.Second) // clock-bound
		until(t, "both waits rearmed", func() bool { return f.clock.Count(tick) >= before+2 })
		its.signals <- syscall.SIGTERM
		its.result()
		mine.goesOn()
		mine.advance(10 * time.Second) // clock-bound
		pulse()
		reportsAt(mine, f.clock.Now().Add(45*time.Minute), noWait) // clock-bound
	})
	t.Run("lost stream", func(t *testing.T) {
		f := asked(t)
		f.assignedAt(clockTime(20, 0), "A", "wf-spec", "design")
		f.report("wf-spec", "idle", 300)
		f.ok(noPane, "inbox")
		var lose atomic.Bool
		f.herdr.After = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "event" && lose.Load() {
				return herdr.ErrDisconnected
			}
			return nil
		}
		w := f.start(noPane, "--stall", "2")
		w.advance(time.Minute) // clock-bound
		lose.Store(true)
		w.pulse()
		until(t, "stream lost", func() bool { return strings.Contains(w.stderr.String(), "watch stopped") })
		w.pulse = nil
		reportsAt(w, clockTime(20, 30), question)
		if strings.Count(w.stderr.String(), "warning") != 1 {
			t.Fatal(w.stderr)
		}
	})
	t.Run("resume while waiting", func(t *testing.T) {
		f := asked(t)
		w := f.start(noPane)
		w.advance(10 * time.Minute) // clock-bound
		for _, typ := range []string{"round.hold", "round.resume"} {
			f.putAt(f.clock.Now(), "assistant", typ, "", map[string]any{}, "")
		}
		w.advance(tick)
		reportsAt(w, f.clock.Now().Add(30*time.Minute), "question 4: open for 40 min, for operator") // clock-bound
	})
}
