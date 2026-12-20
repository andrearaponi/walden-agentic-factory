package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Core 0.1.23 api/waiting.rs, wait_children. Only the local case under
// study: one live, reported worker, no launch task, messages or other
// children. Its first turn end is fresh news. No timeout has elapsed.
func nativeChildren(target, parent, mode string, worker herdr.Terminal) (ended bool, child string) {
	if parent != target {
		return true, "" // no live children, even for any
	}
	if mode == "any" && worker.Turn == 0 || mode == "all" && worker.Status == "working" {
		return false, ""
	}
	return true, worker.Address
}

func TestSlimNativeChildren(t *testing.T) {
	for _, order := range []string{"turn first", "board first"} {
		t.Run(order, func(t *testing.T) {
			base := newFixture(t)
			base.zone = time.UTC
			base.addItem("A", "event-log", "event-log", "walden-factory")
			f := asCore(base)
			f.as(orch)
			f.success("inbox")
			if f.bytesOf(f.cursorFile(orch)) != "2\n" {
				t.Fatal("original orchestrator did not consume the initial log")
			}
			old := f.records[orch]
			old.State, old.FinishedMS = "finished", 120
			f.core.Set(old)
			if err := f.reg.Retire(orch, old.FinishedMS); err != nil {
				t.Fatal(err)
			}
			launch, err := f.reg.Reserve(orch, "orchestrator", "claude", old.Program)
			if err != nil {
				t.Fatal(err)
			}
			launch.Address, launch.PID, launch.CreatedMS, launch.VerifiedMS, launch.Phase = "t8", 108, 130, 131, roundpkg.Ready
			f.reg.Members[orch] = launch
			f.save()
			f.core.Set(herdr.Terminal{Address: launch.Address, Name: orch, PID: launch.PID, CreatedMS: launch.CreatedMS,
				CWD: old.CWD, Program: old.Program, State: "live", Status: "working",
				Labels: map[string]string{herdr.RoundLabel: f.reg.RoundID, herdr.LaunchLabel: launch.ID}})
			f.as(orch)

			ctx := context.Background()
			observer, err := f.core.Open(ctx, herdr.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer observer.Close()
			addr := f.reg.Members["wf-spec"].Address
			checkChildren := func(status string) {
				t.Helper()
				worker, err := observer.Get(ctx, addr)
				if err != nil || worker.Status != status || worker.State != "live" {
					t.Fatalf("worker: %+v %v", worker, err)
				}
				for _, mode := range []string{"any", "all"} {
					// Actual parentless policy and a hypothetical child that
					// outlived its original parent both miss the replacement.
					for _, parent := range []string{"", old.Address} {
						if ended, child := nativeChildren(launch.Address, parent, mode, worker); !ended || child != "" {
							t.Fatalf("%s parent=%q: ended=%v child=%q", mode, parent, ended, child)
						}
					}
					// Positive control: a child of the new terminal. Startup
					// idle satisfies all, but only a turn end gives any news.
					want := ""
					if status == "done" || mode == "all" && status == "idle" {
						want = addr
					}
					ended, child := nativeChildren(launch.Address, launch.Address, mode, worker)
					if ended != (want != "") || child != want {
						t.Fatalf("%s status=%s: ended=%v child=%q", mode, status, ended, child)
					}
				}
			}
			checkChildren("idle")
			f.core.Report(addr, "working", 140)
			checkChildren("working")
			w := f.coreWait()
			f.subscribed(1)
			w.ticked(1) // initial board check, then the snapshot
			status := "working"
			if order == "turn first" {
				before := w.clock.Count(tick)
				status = "done"
				f.core.Report(addr, status, 150)
				checkChildren(status)
				w.ticked(before + 1) // status and turn, no clock advance yet
				w.goesOn()
			}
			f.done()
			w.advance(tick)
			got := w.result()
			if got.code != 0 || got.stderr != "" || strings.Count(got.stdout, doneLine) != 1 ||
				!strings.HasPrefix(got.stdout, "events #3..#4\n") || !strings.Contains(got.stdout, "wf-spec="+status) ||
				f.bytesOf(f.cursorFile(orch)) != "4\n" {
				t.Fatalf("replacement wait: %+v", got)
			}
			checkChildren(status)
			if order == "board first" {
				f.core.Report(addr, "done", 150)
				checkChildren("done")
			}
			if !strings.Contains(f.success("inbox").stdout, "nothing new") ||
				!strings.Contains(f.success("inbox", "--since", "0").stdout, doneLine) || f.bytesOf(f.cursorFile(orch)) != "4\n" {
				t.Fatal("lost replay or advanced the cursor twice")
			}
		})
	}
}
