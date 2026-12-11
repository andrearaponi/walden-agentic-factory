package herdr

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The JSON of `herdr agent list`, recorded from Herdr 0.9.3 on 2026-12-07 and
// shortened to one named and one unnamed agent.
const agentList = `{"id":"cli:agent:list","result":{"agents":[` +
	`{"agent":"claude","agent_status":"done","cwd":"/work","focused":false,"name":"wf-reviewer","pane_id":"w1:p9","tab_id":"w1:t4"},` +
	`{"agent":"claude","agent_status":"idle","cwd":"/work","focused":false,"pane_id":"w1:p6","tab_id":"w1:t4"}` +
	`],"type":"agent_list"}}`

// script puts a herdr on PATH that records its arguments and then runs body.
func script(t *testing.T, body string) (record string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	content := "#!" + sh + "\nprintf '[%s]' \"$@\" >> '" + record + "'\nprintf '\\n' >> '" + record + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "herdr"), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Dir(sh))
	t.Setenv("HERDR_PANE_ID", "")
	return record
}

func recorded(t *testing.T, record string) string {
	t.Helper()
	content, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func TestCommands_C3_HerdrCLI(t *testing.T) {
	record := script(t, "printf '%s\\n' '"+agentList+"'")
	ctx := context.Background()

	agents, err := CLI{}.Agents(ctx)
	want := []Agent{
		{Name: "wf-reviewer", PaneID: "w1:p9", Status: "done"},
		{Name: "", PaneID: "w1:p6", Status: "idle"},
	}
	if err != nil || !reflect.DeepEqual(agents, want) {
		t.Errorf("Agents: %v, %v", agents, err)
	}
	if err := (CLI{}).Prompt(ctx, "wf-spec", "factory: A design is assigned to you; $HOME `x`"); err != nil {
		t.Errorf("Prompt: %v", err)
	}
	if err := (CLI{}).Notify(ctx, "factory: question 3 blocks the round", "Question 3 for the operator: ok?"); err != nil {
		t.Errorf("Notify: %v", err)
	}
	wanted := "[agent][list]\n" +
		"[agent][prompt][wf-spec][factory: A design is assigned to you; $HOME `x`]\n" +
		"[notification][show][factory: question 3 blocks the round][--body][Question 3 for the operator: ok?]\n"
	if got := recorded(t, record); got != wanted {
		t.Errorf("the calls:\n%s\nwant:\n%s", got, wanted)
	}

	t.Run("a herdr that fails", func(t *testing.T) {
		script(t, "echo 'no server' >&2; exit 3")
		if _, err := (CLI{}).Agents(ctx); err == nil || !strings.Contains(err.Error(), "no server") {
			t.Errorf("Agents: %v", err)
		}
		if err := (CLI{}).Prompt(ctx, "wf-spec", "factory: x"); err == nil {
			t.Error("Prompt: no error")
		}
	})
	t.Run("no herdr", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if err := (CLI{}).Prompt(ctx, "wf-spec", "factory: x"); err == nil {
			t.Error("Prompt: no error")
		}
	})
	t.Run("a cancelled call ends", func(t *testing.T) {
		script(t, "while :; do :; done")
		cancelled, cancel := context.WithCancel(ctx)
		done := make(chan error)
		go func() { done <- CLI{}.Prompt(cancelled, "wf-spec", "factory: x") }()
		cancel()
		if err := <-done; err == nil {
			t.Error("Prompt: no error")
		}
	})
}

func TestStatus_R2_HerdrCLIStatus(t *testing.T) {
	payload := `{"id":"cli:agent:list","result":{"agents":[` +
		`{"name":"t-orch","pane_id":"w1:p1","agent_status":"working","state_change_seq":7},` +
		`{"name":"t-impl","pane_id":"w1:p2","agent_status":"blocked","state_change_seq":3},` +
		`{"name":"t-spec","pane_id":"w1:p3"}` +
		`]}}`
	script(t, "printf '%s\\n' '"+payload+"'")

	agents, err := CLI{}.Agents(context.Background())
	if err != nil {
		t.Fatalf("Agents: %v", err)
	}
	want := []Agent{
		{Name: "t-orch", PaneID: "w1:p1", Status: "working", Change: 7},
		{Name: "t-impl", PaneID: "w1:p2", Status: "blocked", Change: 3},
		{Name: "t-spec", PaneID: "w1:p3", Status: "", Change: 0},
	}
	if !reflect.DeepEqual(agents, want) {
		t.Fatalf("Agents = %+v, want %+v", agents, want)
	}
}

func TestWorktree_HerdrCLI_NotifySound(t *testing.T) {
	record := script(t, "")
	ctx := context.Background()

	if err := (CLI{}).NotifySound(ctx, "[r1] Alert", "Need OK", "request"); err != nil {
		t.Fatalf("NotifySound with body: %v", err)
	}
	if err := (CLI{}).NotifySound(ctx, "[r1] Ping", "", "request"); err != nil {
		t.Fatalf("NotifySound empty body: %v", err)
	}
	if err := (CLI{}).NotifySound(ctx, "Quiet", "", ""); err != nil {
		t.Fatalf("NotifySound empty body and sound: %v", err)
	}
	want := "[notification][show][[r1] Alert][--body][Need OK][--sound][request]\n" +
		"[notification][show][[r1] Ping][--sound][request]\n" +
		"[notification][show][Quiet]\n"
	if got := recorded(t, record); got != want {
		t.Fatalf("recorded:\n%s\nwant:\n%s", got, want)
	}

	t.Run("failing herdr", func(t *testing.T) {
		script(t, "echo 'notify failed' >&2; exit 2")
		err := (CLI{}).NotifySound(ctx, "t", "b", "request")
		if err == nil || !strings.Contains(err.Error(), "notify failed") {
			t.Fatalf("err = %v, want error containing 'notify failed'", err)
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		script(t, "while :; do :; done")
		cancelled, cancel := context.WithCancel(ctx)
		done := make(chan error, 1)
		go func() { done <- CLI{}.NotifySound(cancelled, "t", "b", "request") }()
		cancel()
		if err := <-done; err == nil {
			t.Fatalf("expected error on cancelled context")
		}
	})
}
