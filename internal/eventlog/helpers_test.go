package eventlog

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// caller is an event as a caller gives it.
func caller(typ, item, data string) board.Event {
	e := board.Event{Actor: "wf-test", Type: typ}
	if item != "" {
		e.Item = &item
	}
	if data != "" {
		e.Data = json.RawMessage(data)
	}
	return e
}

func aNote(text string) board.Event {
	e := caller("note", "", "")
	e.Text = text
	return e
}

func anItem(id string) board.Event {
	return caller("item.added", id,
		`{"title":"t","kind":"feature","source":"s","worktrees":[{"repo":"r","path":"p","branch":"b","base":"main"}]}`)
}

func appended(t *testing.T, l *Log, e board.Event) board.Event {
	t.Helper()
	out, err := l.Append(e, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// lines returns the complete lines of the log of a factory folder.
func lines(t *testing.T, dir string) []string {
	t.Helper()
	content := logBytes(t, dir)
	if content != "" && !strings.HasSuffix(content, "\n") {
		t.Fatalf("the log ends with a cut line: %q", content)
	}
	if content == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(content, "\n"), "\n")
}

// logged is a line of the log, read by the test with encoding/json alone.
type logged struct {
	Seq   int64           `json:"seq"`
	At    string          `json:"at"`
	Actor string          `json:"actor"`
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data"`
	Text  string          `json:"text"`
}

func decode(t *testing.T, line string) logged {
	t.Helper()
	var e logged
	if err := json.Unmarshal([]byte(line), &e); err != nil {
		t.Fatalf("%q: %v", line, err)
	}
	return e
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
