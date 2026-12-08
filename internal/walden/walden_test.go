package walden

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The JSON of `walden status <feature> --json`, recorded from Walden v0.16.1 on
// 2026-12-07 and shortened.
const statusJSON = `{"schema_version":"v0beta1","command":"status","ok":true,"result":{"summary":"workflow status for event-log",` +
	`"current_phase":"design","documents":[` +
	`{"name":"requirements.md","status":"approved","fresh":true,"approved_at":"2026-12-07T20:40:15Z","approved_fingerprint":"sha256:7ad3"},` +
	`{"name":"design.md","status":"in-review","fresh":false}],"next_action":"x","warnings":[],"exit_code":0}}`

// script puts a walden on PATH that records its folder and arguments and then
// runs body.
func script(t *testing.T, body string) (record string) {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	record = filepath.Join(dir, "record")
	content := "#!" + sh + "\npwd -P >> '" + record + "'\nprintf '[%s]' \"$@\" >> '" + record + "'\nprintf '\\n' >> '" + record + "'\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "walden"), []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+filepath.Dir(sh))
	t.Setenv("HERDR_PANE_ID", "")
	return record
}

func TestCommands_C3_WaldenCLI(t *testing.T) {
	ctx := context.Background()
	worktree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	record := script(t, "printf '%s\\n' '"+statusJSON+"'")
	documents, err := CLI{}.Status(ctx, worktree, "event-log")
	want := []Document{
		{Name: "requirements.md", Status: "approved", Fresh: true, ApprovedAt: "2026-12-07T20:40:15Z", ApprovedFingerprint: "sha256:7ad3"},
		{Name: "design.md", Status: "in-review"},
	}
	if err != nil || !reflect.DeepEqual(documents, want) {
		t.Errorf("Status: %v, %v", documents, err)
	}
	if got, _ := os.ReadFile(record); string(got) != worktree+"\n[status][event-log][--json]\n" {
		t.Errorf("the call: %q", got)
	}

	record = script(t, "echo 'Summary: design approved'; echo 'Exit code: 0'")
	out, err := CLI{}.Approve(ctx, worktree, "event-log", "design")
	if err != nil || out != "Summary: design approved\nExit code: 0\n" {
		t.Errorf("Approve: %q, %v", out, err)
	}
	if got, _ := os.ReadFile(record); string(got) != worktree+"\n[review][approve][event-log][--phase][design]\n" {
		t.Errorf("the call: %q", got)
	}

	t.Run("a refusal", func(t *testing.T) {
		script(t, "echo 'design.md is already approved' >&2; exit 1")
		if _, err := (CLI{}).Approve(ctx, worktree, "event-log", "design"); err == nil || !strings.Contains(err.Error(), "already approved") {
			t.Errorf("Approve: %v", err)
		}
		if _, err := (CLI{}).Status(ctx, worktree, "event-log"); err == nil {
			t.Error("Status: no error")
		}
	})
	t.Run("output that is not the status", func(t *testing.T) {
		script(t, "echo 'hello'")
		if _, err := (CLI{}).Status(ctx, worktree, "event-log"); err == nil {
			t.Error("Status: no error")
		}
	})
	t.Run("no walden", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if _, err := (CLI{}).Status(ctx, worktree, "event-log"); err == nil {
			t.Error("Status: no error")
		}
	})
}
