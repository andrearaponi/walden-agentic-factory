package herdrtest

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestCommands_NFR2_HerdrFake(t *testing.T) {
	var _ herdr.Client = &Fake{}
	ctx := context.Background()
	var seen []Call
	f := &Fake{List: []herdr.Agent{{Name: "wf-spec", PaneID: "p"}}, OnCall: func(c Call) { seen = append(seen, c) }}

	agents, err := f.Agents(ctx)
	if err != nil || len(agents) != 1 || agents[0].Name != "wf-spec" {
		t.Fatalf("Agents: %v, %v", agents, err)
	}
	if err := f.Prompt(ctx, "wf-spec", "factory: x"); err != nil {
		t.Fatal(err)
	}
	if err := f.Notify(ctx, "title", "body"); err != nil {
		t.Fatal(err)
	}
	want := []Call{
		{Method: "agent list"},
		{Method: "agent prompt", Args: []string{"wf-spec", "factory: x"}},
		{Method: "notification show", Args: []string{"title", "body"}},
	}
	if !reflect.DeepEqual(f.Calls(), want) || !reflect.DeepEqual(seen, want) {
		t.Fatalf("calls %v, seen %v", f.Calls(), seen)
	}
	if sent := f.Sent(); !reflect.DeepEqual(sent, want[1:]) {
		t.Fatalf("sent %v", sent)
	}

	failing := &Fake{Err: errors.New("down")}
	if err := failing.Prompt(ctx, "a", "b"); err == nil || len(failing.Calls()) != 1 {
		t.Fatalf("a failing fake: %v, %v", err, failing.Calls())
	}

	silent := &Fake{Silent: true}
	cancelled, cancel := context.WithCancel(ctx)
	done := make(chan error)
	go func() { _, err := silent.Agents(cancelled); done <- err }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("a silent fake: %v", err)
	}
}

func TestWorktree_HerdrFake_NotifySound(t *testing.T) {
	ctx := context.Background()
	var seen []Call
	f := &Fake{OnCall: func(c Call) { seen = append(seen, c) }}

	if err := f.NotifySound(ctx, "[r1] Alert", "Need OK", "request"); err != nil {
		t.Fatalf("NotifySound with body: %v", err)
	}
	if err := f.NotifySound(ctx, "[r1] Ping", "", "request"); err != nil {
		t.Fatalf("NotifySound empty body: %v", err)
	}
	want := []Call{
		{Method: "notification show", Args: []string{"[r1] Alert", "--body", "Need OK", "--sound", "request"}},
		{Method: "notification show", Args: []string{"[r1] Ping", "--sound", "request"}},
	}
	if !reflect.DeepEqual(f.Calls(), want) || !reflect.DeepEqual(seen, want) || !reflect.DeepEqual(f.Sent(), want) {
		t.Fatalf("calls=%v seen=%v sent=%v want=%v", f.Calls(), seen, f.Sent(), want)
	}

	failing := &Fake{Err: errors.New("boom")}
	if err := failing.NotifySound(ctx, "t", "b", "request"); err == nil || len(failing.Calls()) != 1 {
		t.Fatalf("failing fake: err=%v calls=%v", err, failing.Calls())
	}

	silent := &Fake{Silent: true}
	cancelled, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() { done <- silent.NotifySound(cancelled, "t", "b", "request") }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("silent fake: %v", err)
	}
}
