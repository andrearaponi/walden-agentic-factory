package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	skill "github.com/andrearaponi/walden-agentic-factory"
	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// The built binary, in a factory folder, on a log that Append wrote: sound,
// edited by hand, and cut by a crash.
func TestEventLog_EndToEnd_VerifyTheLogOfARound(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"bin", "board", "state"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "factory.env"), "ROUND=\"wf-test\"\n")
	binary := filepath.Join(dir, "bin", "factory")
	build(t, binary)

	l, err := eventlog.Open(dir, func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }, skill.Version())
	if err != nil {
		t.Fatal(err)
	}
	item := "A"
	for _, e := range []board.Event{
		{Type: "item.added", Item: &item, Data: json.RawMessage(
			`{"title":"The log","kind":"feature","source":"design","worktrees":[{"repo":"r","path":"wt/r/a","branch":"a","base":"main"}]}`)},
		{Type: "item.assigned", Item: &item, Data: json.RawMessage(`{"to":"wf-reviewer","step":"round0","on":"design"}`)},
		{Type: "review.round", Item: &item, Data: json.RawMessage(
			`{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{"severity":"minor","owner":"wf-spec","place":"p","title":"t"}]}`),
			Text: "A round with one finding.\n"},
	} {
		e.Actor = "wf-test"
		if _, err := l.Append(e, nil); err != nil {
			t.Fatalf("%s: %v", e.Type, err)
		}
	}

	log := filepath.Join(dir, "board", "events.jsonl")
	read := func() string {
		content, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	elsewhere := t.TempDir()
	verified := func(code int) result {
		t.Helper()
		before := read()
		r := runIn(t, elsewhere, binary, "log", "verify")
		if r.code != code {
			t.Fatalf("exit %d, want %d: stdout %q, stderr %q", r.code, code, r.stdout, r.stderr)
		}
		if read() != before {
			t.Fatal("log verify changed the log")
		}
		return r
	}

	sound := read()
	verified(0)
	edited := strings.Replace(sound, `"step":"round0"`, `"step":"coding"`, 1)
	if edited == sound {
		t.Fatal("nothing was edited")
	}
	write(t, log, edited)
	verified(1)
	write(t, log, sound+strings.Repeat("~", 30))
	verified(1)
}
