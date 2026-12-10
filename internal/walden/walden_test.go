package walden

import (
	"context"
	"errors"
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

func TestChecks_WaldenCLI_ReleaseCheckAndLookPath(t *testing.T) {
	ctx := context.Background()
	worktree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	record := script(t, "echo 'Summary: RELEASABLE'; echo 'note' >&2")
	found, err := (CLI{}).LookPath()
	if err != nil || !strings.HasSuffix(found, "walden") {
		t.Fatalf("LookPath = %q, %v", found, err)
	}
	out, ok, err := (CLI{}).ReleaseCheck(ctx, worktree, "feat-a")
	if err != nil || !ok || !strings.Contains(out, "Summary: RELEASABLE") || !strings.Contains(out, "note") {
		t.Fatalf("ReleaseCheck feat-a = (%q, %v, %v)", out, ok, err)
	}
	if got, _ := os.ReadFile(record); string(got) != worktree+"\n[release][check][feat-a]\n" {
		t.Errorf("recorded = %q", got)
	}

	// Empty feature calls `release check` with no extra arg; non-zero exit returns ok=false, err=nil.
	record = script(t, "echo 'Summary: NOT RELEASABLE'; exit 1")
	out, ok, err = (CLI{}).ReleaseCheck(ctx, worktree, "")
	if err != nil || ok || !strings.Contains(out, "NOT RELEASABLE") {
		t.Fatalf("ReleaseCheck --all fail = (%q, %v, %v)", out, ok, err)
	}
	if got, _ := os.ReadFile(record); string(got) != worktree+"\n[release][check]\n" {
		t.Errorf("recorded = %q", got)
	}

	// Unavailable when PATH is empty or CLI.Path does not exist.
	t.Setenv("PATH", t.TempDir())
	if _, err := (CLI{}).LookPath(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("LookPath empty PATH = %v, want ErrUnavailable", err)
	}
	if _, _, err := (CLI{}).ReleaseCheck(ctx, worktree, "feat-a"); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("ReleaseCheck empty PATH = %v, want ErrUnavailable", err)
	}
	if _, err := (CLI{Path: filepath.Join(t.TempDir(), "missing")}).LookPath(); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("LookPath missing CLI.Path = %v, want ErrUnavailable", err)
	}
}

func TestChecks_WaldenCLI_ValidateAndVersion(t *testing.T) {
	ctx := context.Background()
	worktree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	record := script(t, "if [ \"$1\" = version ]; then printf 'walden v0.16.1\\nextra\\n'; exit 0; fi\nprintf 'CI=%s\\n' \"$CI\"; echo '{\"ok\":true}'")
	bin, err := (CLI{}).LookPath()
	if err != nil {
		t.Fatal(err)
	}
	ver, err := (CLI{}).Version(ctx, bin)
	if err != nil || ver != "walden v0.16.1" {
		t.Fatalf("Version = %q, %v", ver, err)
	}
	out, ok, err := (CLI{}).Validate(ctx, bin, worktree, "feat-a")
	if err != nil || !ok || !strings.Contains(out, "CI=true") {
		t.Fatalf("Validate = (%q, %v, %v)", out, ok, err)
	}
	if got, _ := os.ReadFile(record); !strings.Contains(string(got), worktree+"\n[validate][feat-a][--all][--json]\n") {
		t.Errorf("recorded = %q", got)
	}

	// Non-zero exit from validate returns ok=false, err=nil.
	script(t, "echo 'invalid spec' >&2; exit 1")
	out, ok, err = (CLI{}).Validate(ctx, "", worktree, "bad-feat")
	if err != nil || ok || !strings.Contains(out, "invalid spec") {
		t.Fatalf("Validate fail = (%q, %v, %v)", out, ok, err)
	}
}
