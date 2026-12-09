package waldentest

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

const front = "---\nwalden_schema_version: v1alpha1\nstatus: in-review\napproved_at: \nlast_modified: 2026-01-01T00:00:00Z\napproved_fingerprint: \n---\n"

func spec(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	folder := filepath.Join(dir, ".walden", "specs", "f")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"requirements.md", "design.md", "tasks.md"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(front+"\n# "+name+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func document(t *testing.T, f *Fake, dir, name string) (walden.Document, bool) {
	t.Helper()
	documents, err := f.Status(context.Background(), dir, "f")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range documents {
		if d.Name == name {
			return d, true
		}
	}
	return walden.Document{}, false
}

// As Walden v0.16.1: an approval rewrites the front matter and nothing else,
// the status says what the front matter says, and a second approval is refused.
func TestCommands_NFR2_WaldenFake(t *testing.T) {
	var _ walden.Client = &Fake{}
	ctx := context.Background()
	dir := spec(t)
	f := &Fake{}

	if d, _ := document(t, f, dir, "design.md"); d.Status != "in-review" || d.Fresh {
		t.Fatalf("before: %+v", d)
	}
	out, err := f.Approve(ctx, dir, "f", "design")
	if err != nil || !strings.Contains(out, "design") {
		t.Fatalf("Approve: %q, %v", out, err)
	}
	content, err := os.ReadFile(filepath.Join(dir, ".walden", "specs", "f", "design.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	if !strings.Contains(text, "\nstatus: approved\n") || strings.Contains(text, "approved_at: \n") ||
		strings.Contains(text, "approved_fingerprint: \n") || strings.Contains(text, "2026-01-01") ||
		!strings.HasSuffix(text, "---\n\n# design.md\n") {
		t.Fatalf("the document after the approval:\n%s", text)
	}
	d, _ := document(t, f, dir, "design.md")
	if d.Status != "approved" || !d.Fresh || d.ApprovedAt == "" || d.ApprovedFingerprint == "" {
		t.Fatalf("after: %+v", d)
	}
	if _, err := f.Approve(ctx, dir, "f", "design"); err == nil {
		t.Fatal("a second approval was not refused")
	}
	if err := os.WriteFile(filepath.Join(dir, ".walden", "specs", "f", "design.md"), []byte(text+"more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if d, _ := document(t, f, dir, "design.md"); d.Fresh {
		t.Fatal("a changed body is still fresh")
	}
	approvals := f.Approvals()
	if len(approvals) != 2 || approvals[0] != (Call{Method: "approve", Dir: dir, Feature: "f", Phase: "design"}) {
		t.Fatalf("approvals: %v", approvals)
	}

	other := spec(t)
	f = &Fake{StatusFails: map[string]error{dir: errors.New("boom")}, Omit: map[string]string{other: "design.md"},
		Refuses: map[string]error{other: errors.New("not valid")}}
	if _, err := f.Status(ctx, dir, "f"); err == nil {
		t.Fatal("a failing status")
	}
	if _, found := document(t, f, other, "design.md"); found {
		t.Fatal("the omitted document is there")
	}
	if _, err := f.Approve(ctx, other, "f", "requirements"); err == nil {
		t.Fatal("a refusing approval")
	}

	f = &Fake{Silent: map[string]bool{dir: true}}
	cancelled, cancel := context.WithCancel(ctx)
	done := make(chan error)
	go func() { _, err := f.Status(cancelled, dir, "f"); done <- err }()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("a silent status: %v", err)
	}
}
