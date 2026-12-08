package view

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// start is the time of the first event of every log of these tests.
var start = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

// minute is a step of the clock of these tests: nothing waits for it.
const minute = time.Duration(60e9)

const (
	sha1 = "66fed9d0000000000000000000000000000000a1"
	sha2 = "8e20abf0000000000000000000000000000000b2"
	sha3 = "1a2b3c40000000000000000000000000000000c3"
	tree = "9f8e7d6c5b4a39281706f5e4d3c2b1a098765432"
)

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	z, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// factory is a factory folder in which a test writes a round. The clock moves
// one minute for every append.
type factory struct {
	t      *testing.T
	dir    string
	now    time.Time
	log    *eventlog.Log
	follow func(board.Event, *board.State) error
	stderr strings.Builder
}

// newFolder is a factory folder with its two folders and its factory.env.
func newFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "factory.env"), "ROUND=\"wf-fixture\"\n")
	return dir
}

func newFactory(t *testing.T) *factory {
	t.Helper()
	f := &factory{t: t, dir: newFolder(t), now: start}
	log, err := eventlog.Open(f.dir, func() time.Time { return f.now }, "0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	f.log = log
	return f
}

// event is an event as a caller gives it.
func event(actor, typ, item, data string, text ...string) board.Event {
	e := board.Event{Actor: actor, Type: typ}
	if item != "" {
		e.Item = &item
	}
	if data != "" {
		e.Data = json.RawMessage(data)
	}
	if len(text) > 0 {
		e.Text = text[0]
	}
	return e
}

// try appends an event and gives what Append gives.
func (f *factory) try(e board.Event) (board.Event, error) {
	written, err := f.log.Append(e, f.follow)
	f.now = f.now.Add(minute)
	return written, err
}

func (f *factory) append(e board.Event) board.Event {
	f.t.Helper()
	written, err := f.try(e)
	if err != nil {
		f.t.Fatalf("%s %s: %v", e.Type, e.Data, err)
	}
	return written
}

func (f *factory) add(actor, typ, item, data string, text ...string) board.Event {
	f.t.Helper()
	return f.append(event(actor, typ, item, data, text...))
}

func (f *factory) events() []board.Event {
	f.t.Helper()
	events, _, err := f.log.Read()
	if err != nil {
		f.t.Fatal(err)
	}
	return events
}

// render gives the views of the log as it is, by path.
func (f *factory) render(z *time.Location) map[string]string {
	f.t.Helper()
	return rendered(f.t, f.events(), z)
}

func rendered(t *testing.T, events []board.Event, z *time.Location) map[string]string {
	t.Helper()
	set, err := Render(events, z)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, file := range set.Files {
		out[file.Path] = string(file.Bytes)
	}
	return out
}

// status is board/STATUS.md of the log, with the times in UTC.
func (f *factory) status() string {
	f.t.Helper()
	return f.render(time.UTC)["board/STATUS.md"]
}

// item adds an item with one worktree wt/walden-factory/<name>.
func (f *factory) item(id, feature, name string) {
	f.t.Helper()
	data := map[string]any{"title": "Item " + id, "kind": "feature", "source": "design", "worktrees": []any{
		map[string]string{"repo": "walden-factory", "path": "wt/walden-factory/" + name, "branch": name, "base": "a477c97"},
	}}
	if feature != "" {
		data["feature"] = feature
	} else {
		data["kind"] = "maintenance"
	}
	f.add("wf-orchestrator", "item.added", id, encode(f.t, data))
}

func encode(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func (f *factory) assign(item, step, to string, extra ...string) {
	f.t.Helper()
	data := `{"to":"` + to + `","step":"` + step + `"`
	for _, e := range extra {
		data += "," + e
	}
	f.add("wf-orchestrator", "item.assigned", item, data+"}")
}

func commit(sha string) string { return `"commits":{"walden-factory":"` + sha + `"}` }

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func lines(text string) []string { return strings.Split(strings.TrimSuffix(text, "\n"), "\n") }

// section returns the lines under a heading, up to the next heading of the same
// or a higher level, without the empty ones.
func section(t *testing.T, text, heading string) []string {
	t.Helper()
	level := len(heading) - len(strings.TrimLeft(heading, "#"))
	var out []string
	inside, found := false, false
	for _, line := range lines(text) {
		if hashes := len(line) - len(strings.TrimLeft(line, "#")); hashes > 0 && hashes <= level {
			inside = line == heading
			found = found || inside
			continue
		}
		if inside && line != "" {
			out = append(out, line)
		}
	}
	if !found {
		t.Fatalf("no heading %q in:\n%s", heading, text)
	}
	return out
}

func equalLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\ngot:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func has(lines []string, want string) bool {
	for _, line := range lines {
		if line == want {
			return true
		}
	}
	return false
}

var (
	// a line that starts with the time of an event
	dated     = regexp.MustCompile(`^- \d{4}-\d\d-\d\d \d\d:\d\d `)
	timeShown = regexp.MustCompile(`\d{4}-\d\d-\d\d \d\d:\d\d`)
)

var placeholder = regexp.MustCompile(`\{\{[^}]*\}\}`)
