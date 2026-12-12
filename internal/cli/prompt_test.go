package cli

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func sent(method string, args ...string) herdrtest.Call {
	return herdrtest.Call{Method: method, Args: args}
}

func wantSent(t *testing.T, f *fixture, want ...herdrtest.Call) {
	t.Helper()
	if got := f.herdr.Sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %q\nwant %q", got, want)
	}
}

func TestCommands_R10_AC1_PromptOfAnAssignment(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	f.ok(pOrch, args("assign A --to wf-reviewer --step round0 --on design")...)
	wantSent(t, f, sent("agent prompt", "wf-reviewer",
		"factory: A round0 is assigned to you by wf-orchestrator. Read it with: factory show A"))

	f.worktree("walden-factory", "_integration")
	f.herdr = &herdrtest.Fake{}
	f.ok(pOrch, args("assign --to wf-tester --step test")...)
	wantSent(t, f, sent("agent prompt", "wf-tester",
		"factory: test test is assigned to you by wf-orchestrator. Read it with: factory show --step test"))
}

func TestCommands_R10_AC1_VerifyPrompt(t *testing.T) {
	f := newFixture(t)
	f.worktree("walden-factory", "_integration")
	f.ok(pOrch, args("assign --to wf-implementer --step verify")...)
	wantSent(t, f, sent("agent prompt", "wf-implementer",
		"factory: verify verify is assigned to you by wf-orchestrator. Read it with: factory show --step verify"))
}

func TestCommands_R10_AC5_AfterTheLockIsReleased(t *testing.T) {
	f := newFixture(t)
	f.itemA()
	var locked error
	var seen []string
	calls := 0
	f.herdr = &herdrtest.Fake{OnCall: func(herdrtest.Call) {
		calls++
		lock, err := os.OpenFile(f.at("state", "events.lock"), os.O_WRONLY, 0)
		if err != nil {
			locked = err
			return
		}
		defer lock.Close()
		locked = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		seen = f.types(0)
	}}
	f.ok(pOrch, args("assign A --to wf-spec --step design")...)
	if calls != 1 || locked != nil {
		t.Fatalf("%d calls; the lock: %v", calls, locked)
	}
	if len(seen) == 0 || seen[len(seen)-1] != "item.assigned" {
		t.Fatalf("the log at the call: %v", seen)
	}
}

func TestCommands_R10_AC7_HerdrCannotSend(t *testing.T) {
	check := func(t *testing.T, f *fixture, r result) {
		t.Helper()
		if r.code != 0 || !strings.Contains(r.stderr, "wf-spec") || !strings.Contains(r.stderr, "factory: A design is assigned to you") {
			t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
		}
		wantType(t, f, "item.assigned")
	}
	call := args("assign A --to wf-spec --step design")
	for name, err := range map[string]error{"it fails": errors.New("no server"), "it is not installed": os.ErrNotExist} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.itemA()
			f.herdr = &herdrtest.Fake{Err: err}
			check(t, f, f.run(pOrch, call...))
		})
	}
	t.Run("it never answers", func(t *testing.T) {
		f := newFixture(t)
		f.itemA()
		f.herdr = &herdrtest.Fake{Silent: true}
		clock := holdClock(f)
		r, limit := clock.pass(t, func() result { return f.run(pOrch, call...) })
		if limit != 10*time.Second { // clock-bound
			t.Errorf("limit %v", limit)
		}
		check(t, f, r)
	})
}

func TestCommands_R10_AC8_NoPromptToOneself(t *testing.T) {
	f := newFixture(t)
	f.addItem("C", "board-views", "board-views", "walden-factory")
	f.ok(pOrch, args("assign C --to wf-orchestrator --step preparation")...)
	wantType(t, f, "item.assigned")
	if got := f.herdr.Calls(); len(got) != 0 {
		t.Fatalf("calls %v", got)
	}
}
