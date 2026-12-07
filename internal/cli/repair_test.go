package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// A writer that died after the close must not stop the later appends.
func TestEventLog_R5_AC16_RepairAfterClose(t *testing.T) {
	dir := factoryWith(t, opened(1)+line(2, "round.closed", `{}`)+strings.Repeat("~", 30))
	l, err := eventlog.Open(dir, func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) }, "0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(board.Event{Actor: "wf-test", Type: "note", Text: "after the close"}, nil); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(dir, "board", "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	want := opened(1) + line(2, "round.closed", `{}`) +
		`{"seq":3,"at":"2026-12-07T12:00:00.000Z","actor":"factory","type":"log.repaired","item":null,"ref":null,"data":{"removed_bytes":30},"text":""}` + "\n" +
		`{"seq":4,"at":"2026-12-07T12:00:00.000Z","actor":"wf-test","type":"note","item":null,"ref":null,"data":{},"text":"after the close"}` + "\n"
	if string(content) != want {
		t.Fatalf("log:\n%s\nwant:\n%s", content, want)
	}
	call(dir, "log", "verify").want(t, 0, "log: 4 events, last seq 4\n", "")
}
