package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func (f *coreRound) coreCalls(method string) []herdrtest.Request {
	var calls []herdrtest.Request
	for _, q := range f.core.Calls() {
		if q.Method == method {
			calls = append(calls, q)
		}
	}
	return calls
}

func (f *coreRound) subscribed(n int) {
	f.t.Helper()
	until(f.t, "a round subscription", func() bool { return len(f.coreCalls("events.subscribe")) >= n })
	// The quiet clock is armed only after the subscription snapshot is frozen.
	until(f.t, "subscription reply", func() bool {
		return f.clock.Count(45*time.Second) > 0 // clock-bound
	})
	for _, q := range f.coreCalls("events.subscribe") {
		if q.Filter != (herdr.Filter{RoundID: f.reg.RoundID}) {
			f.t.Fatalf("wrong filter: %+v", q)
		}
	}
}

func TestCoreWaitAndInboxSubscriptions(t *testing.T) {
	f := asCore(waiting(t))
	f.as(orch)
	f.success("inbox")
	f.as("wf-spec")
	w := f.coreWait()
	w.goesOn()
	w.signals <- syscall.SIGTERM
	if got := w.result(); got.code != 143 || len(f.coreCalls("events.subscribe")) != 0 || len(f.coreCalls("terminal.get")) != 2 {
		t.Fatalf("inbox and worker wait need identity only: %+v %+v", got, f.core.Calls())
	}

	f.as(orch)
	w = f.coreWait()
	f.subscribed(1)
	// Normal turns do not complete a board step. An idle interval needs no
	// status calls. The final change may even precede the subscription reply.
	f.core.Report("t2", "working", 32)
	f.core.Report("t2", "idle", 33)
	for range [8]int{} {
		w.advance(tick)
		w.goesOn()
	}
	f.core.Report("t2", "blocked", 33)
	const tail = " wf-implementer=idle wf-reviewer=idle wf-tester=idle\n"
	check := func(w *running, word string) {
		t.Helper()
		w.result().want(t, 0, "agent wf-spec: "+word+"\nagents: wf-spec="+word+tail, "")
	}
	check(w, "blocked")
	// A second wait sees the same initial block. One observed recovery is
	// enough to make the next occurrence new, even with the same ms/turn.
	w = f.coreWait()
	f.subscribed(2)
	f.core.Report("t2", "idle", 33)
	f.core.Report("t2", "blocked", 33)
	check(w, "blocked")
	w = f.coreWait()
	f.subscribed(3)
	f.core.Report("t2", "error", 34)
	check(w, "error")
	w = f.coreWait()
	f.subscribed(4)
	term := f.records["wf-spec"]
	term.State = "finished"
	f.core.Set(term)
	check(w, "gone")
	if got := len(f.coreCalls("terminal.get")); got != 6 || len(f.coreCalls("terminal.list")) > 0 || len(f.coreCalls("events.subscribe")) != 4 {
		t.Fatalf("expected one identity get per command, one stream per watching wait: %+v", f.core.Calls())
	}
	if got := f.seq(); got != 2 {
		t.Fatalf("terminal activity changed the board: seq %d", got)
	}
	f.as("")
	w = f.coreWait()
	f.subscribed(5)
	w.advance(tick)
	w.goesOn()
	w.signals <- syscall.SIGINT
	if got := w.result(); got.code != 130 || len(f.coreCalls("terminal.get")) != 6 {
		t.Fatalf("assistant: %+v", got)
	}
}

type failedWaitOutput struct{}

func (failedWaitOutput) Write([]byte) (int, error) { return 0, errors.New("cannot print wait events") }

func TestCoreWaitBoardProgressAndCancellation(t *testing.T) {
	for _, mode := range []string{"handshake", "silent", "busy", "cut", "deadline", "interrupt", "term", "bad log", "write error"} {
		t.Run(mode, func(t *testing.T) {
			f := asCore(waiting(t))
			f.as(orch)
			joined := make(chan struct{})
			inside := make(chan struct{})
			f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
				if q.Method == "events.subscribe" && mode == "handshake" {
					close(inside)
					<-ctx.Done()
					close(joined)
					return ctx.Err()
				}
				return nil
			}
			f.core.After = func(ctx context.Context, q herdrtest.Request) error {
				if q.Method != "event" {
					return nil
				}
				if mode == "cut" {
					return herdr.ErrDisconnected
				}
				if mode == "busy" {
					return nil
				}
				close(inside)
				<-ctx.Done()
				close(joined)
				return ctx.Err()
			}
			var output io.Writer
			if mode == "write error" {
				output = failedWaitOutput{}
			}
			w := f.startCoreWait(output)
			if mode != "handshake" {
				f.subscribed(1)
				f.core.Report("t2", "working", 110)
			}
			switch mode {
			case "busy":
				for i := 0; i < 500; i++ {
					f.core.Report("t2", "working", uint64(111+i))
				}
			case "cut":
				until(t, "watch failure", func() bool { return strings.Contains(w.stderr.String(), "warning") })
				for range [3]int{} {
					w.advance(tick)
					w.goesOn()
				}
			default:
				select {
				case <-inside:
				case <-time.After(5 * time.Second): // clock-bound
					t.Fatal("connector did not reach the barrier")
				}
			}
			wantCode, wantText := 0, doneLine
			switch mode {
			case "term":
				w.signals <- syscall.SIGTERM
				wantCode, wantText = 143, ""
			case "interrupt":
				w.signals <- syscall.SIGINT
				wantCode, wantText = 130, ""
			case "deadline":
				w.clock.Advance(time.Minute) // clock-bound
				wantText = "nothing new after 60 s"
			case "bad log":
				f.write(f.at("board", "events.jsonl"), "bad line\n")
				w.clock.Advance(tick)
				wantCode, wantText = 1, ""
			case "write error":
				f.done()
				w.clock.Advance(tick)
				wantCode, wantText = 1, ""
			default:
				f.done()
				w.clock.Advance(tick)
			}
			got := w.result()
			if got.code != wantCode || !strings.Contains(got.stdout, wantText) || wantCode != 0 && got.stdout != "" {
				t.Fatalf("result: %+v", got)
			}
			if mode == "cut" && (strings.Count(got.stderr, "warning") != 1 || !strings.Contains(got.stderr, "wf-spec")) {
				t.Fatalf("failure warnings: %q", got.stderr)
			}
			if mode != "cut" && mode != "busy" {
				select {
				case <-joined:
				default:
					t.Error("wait returned before the connector stopped")
				}
			}
			store := &cursors.Store{Dir: f.at("state", "cursors")}
			locked, err := store.Lock(orch, -1, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer locked.Unlock()
			if _, running, err := locked.Running(); err != nil || running {
				t.Fatalf("wait mark still held: %v", err)
			}
			if wantCode != 0 && f.bytesOf(f.cursorFile(orch)) != "(no file)" {
				t.Fatal("failure moved cursor")
			}
			if len(f.coreCalls("terminal.get")) != 1 || len(f.coreCalls("events.subscribe")) != 1 || len(f.coreCalls("terminal.kill"))+len(f.coreCalls("terminal.rm")) != 0 {
				t.Fatalf("watch polled, reconnected or stopped a worker: %+v", f.core.Calls())
			}
		})
	}
}
