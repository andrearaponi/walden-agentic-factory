package wait

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestObserversSavedWatch(t *testing.T) {
	// The state that version 0.10.0 writes has no field for a keep.
	const old = `{"version":1,"agents":{"wf-spec":{"observation":{"launch":"a","status":"working","occurrence":2},"reported":1,"spell":null}},"questions":{},"resumed":0,"floor":"0001-01-01T00:00:00Z"}`
	saved := func(w *Watch) string {
		t.Helper()
		data, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	read := func(content string) *Watch {
		t.Helper()
		w, err := ReadWatch([]byte(content))
		if err != nil {
			t.Fatalf("%v: %s", err, content)
		}
		return w
	}
	w := read(old)
	if w.Agents["wf-spec"].Reported != 1 || strings.Contains(saved(w), "kept") {
		t.Fatalf("read back %s", saved(w))
	}
	if !w.Keep("wf-spec", "a", "why") || strings.Contains(saved(w), "kept") {
		t.Fatalf("a keep that nobody was told of: %s", saved(w))
	}
	w.Told("wf-spec")
	mark := `"kept":{"wf-spec":"a"}`
	if !strings.Contains(saved(w), mark) {
		t.Fatalf("no mark: %s", saved(w))
	}
	// A later wait does not tell this launch again, and tells another one.
	w = read(saved(w))
	if w.Keep("wf-spec", "a", "why") {
		t.Fatal("told twice")
	}
	if !w.Keep("wf-spec", "b", "why") {
		t.Fatal("another launch is not told")
	}
	// What cannot be verified keeps the mark, and a verified look ends it.
	w = read(saved(w))
	w.Lose("wf-spec")
	if !strings.Contains(saved(w), mark) {
		t.Fatalf("lost with the look: %s", saved(w))
	}
	if _, ok := w.ObserveMember("wf-spec", herdr.Member{LaunchID: "a", Presence: herdr.Live, Status: "idle"}); !ok || strings.Contains(saved(w), "kept") {
		t.Fatalf("after a release: %s", saved(w))
	}
}
