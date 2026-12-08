package eventlog

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// The first line of a log, written by hand.
const openedLine = `{"seq":1,"at":"2026-12-07T08:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"wf-test","version":"0.4.0"},"text":""}` + "\n"

// noteLine is a note written by hand.
func noteLine(seq int) string {
	return `{"seq":` + strconv.Itoa(seq) + `,"at":"2026-12-07T08:00:00.000Z","actor":"wf-test","type":"note","item":null,"ref":null,"data":{},"text":"a note"}` + "\n"
}

// factory makes a new factory folder: empty board/ and state/.
func factory(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func logPath(dir string) string { return filepath.Join(dir, "board", "events.jsonl") }

func logBytes(t *testing.T, dir string) string {
	t.Helper()
	content, err := os.ReadFile(logPath(dir))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(content)
}

// clockAt is a clock that stands still.
func clockAt(at time.Time) func() time.Time { return func() time.Time { return at } }

var noon = time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)

func open(t *testing.T, dir string, now func() time.Time) *Log {
	t.Helper()
	l, err := Open(dir, now, "9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// readState reads the log of a factory folder and folds it.
func readState(t *testing.T, dir string) (*board.State, int) {
	t.Helper()
	events, cut, err := open(t, dir, clockAt(noon)).Read()
	if err != nil {
		t.Fatal(err)
	}
	state, err := board.Fold(events)
	if err != nil {
		t.Fatal(err)
	}
	return state, cut
}

func TestEventLog_R3_AC1_ACutLineIsNotRead(t *testing.T) {
	four := openedLine + noteLine(2) + noteLine(3) + noteLine(4)
	whole, cutDir := factory(t), factory(t)
	write(t, logPath(whole), four)
	write(t, logPath(cutDir), four+noteLine(5)[:30])

	want, cut := readState(t, whole)
	if cut != 0 || want.LastSeq != 4 {
		t.Fatalf("the whole log: cut %d, last seq %d", cut, want.LastSeq)
	}
	got, cut := readState(t, cutDir)
	if cut != 30 {
		t.Fatalf("cut = %d, want 30", cut)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("state of the cut log = %+v, want %+v", got, want)
	}
	if logBytes(t, cutDir) != four+noteLine(5)[:30] {
		t.Fatal("reading changed the log")
	}
}
