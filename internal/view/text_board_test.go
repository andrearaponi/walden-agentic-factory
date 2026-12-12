package view

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// textOf asks the views of a factory for the board of an item or a round step.
func textOf(f *factory, item, roundStep string) (string, error) {
	return (&Views{Dir: f.dir, Zone: zone(f.t, "Europe/Rome"), Stderr: io.Discard}).Text(item, roundStep)
}

// afterFirstLine is a board as it is on disk, without its generated line.
func afterFirstLine(t *testing.T, f *factory, name string) string {
	t.Helper()
	first, rest, _ := strings.Cut(read(t, filepath.Join(f.dir, "board", name)), "\n")
	if first != generated {
		t.Fatalf("%s starts with %q", name, first)
	}
	return rest
}

func TestBoardViews_R9_AC1_ItemText(t *testing.T) {
	f := fixtureRound(t, false)
	for item, name := range map[string]string{"A": "A-event-log.md", "B": "B-factory-commands.md", "C": "C-board-page.md",
		"R": "R-release-ready.md", "E": "E-go-build.md"} {
		got, err := textOf(f, item, "")
		if err != nil {
			t.Fatal(err)
		}
		if want := afterFirstLine(t, f, name); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", item, got, want)
		}
	}
}

func TestBoardViews_R9_AC2_RoundStepText(t *testing.T) {
	f := fixtureRound(t, false)
	for _, step := range []string{"test", "integration"} {
		got, err := textOf(f, "", step)
		if err != nil {
			t.Fatal(err)
		}
		if want := afterFirstLine(t, f, "step@"+step+".md"); got != want {
			t.Errorf("%s:\n%s\nwant:\n%s", step, got, want)
		}
	}
}

func TestBoardViews_R9_AC2_VerifyText(t *testing.T) {
	f := live(t)
	f.item("A", "event-log", "event-log")
	v := &Views{Dir: f.dir, Zone: time.UTC, Stderr: io.Discard}
	var none *NoBoardError
	got, err := v.Text("", "verify")
	if got != "" || !errors.As(err, &none) || none.Item != "" || none.RoundStep != "verify" {
		t.Fatalf("before verify event: %q, %v (want *NoBoardError{RoundStep: verify})", got, err)
	}
	f.assign("", "verify", "wf-implementer")
	f.add("wf-implementer", "step.done", "", `{"step":"verify",`+commit(sha1)+`}`, "all green")
	got, err = v.Text("", "verify")
	if err != nil {
		t.Fatal(err)
	}
	if want := afterFirstLine(t, f, "step@verify.md"); got != want {
		t.Errorf("verify text:\n%s\nwant:\n%s", got, want)
	}
}

// snapshot is every file of board/ and RETRO.md with its bytes and mode.
func snapshot(t *testing.T, f *factory) string {
	t.Helper()
	names := []string{filepath.Join(f.dir, "RETRO.md")}
	for _, name := range listed(t, filepath.Join(f.dir, "board")) {
		names = append(names, filepath.Join(f.dir, "board", name))
	}
	var out []string
	for _, name := range names {
		inode, modified := stat(t, name)
		out = append(out, encode(t, []any{name, inode, modified, read(t, name)}))
	}
	return strings.Join(out, "\n")
}

func TestBoardViews_R9_AC3_FromTheLogAlone(t *testing.T) {
	f := fixtureRound(t, false)
	before, err := textOf(f, "A", "")
	if err != nil || before == "" {
		t.Fatal(before, err)
	}
	if err := os.Remove(filepath.Join(f.dir, "board", "A-event-log.md")); err != nil {
		t.Fatal(err)
	}
	status := filepath.Join(f.dir, "board", "STATUS.md")
	if err := os.Chmod(status, 0o644); err != nil {
		t.Fatal(err)
	}
	write(t, status, "typed by hand\n")
	files := snapshot(t, f)
	got, err := textOf(f, "A", "")
	if err != nil || got != before {
		t.Errorf("%v:\n%s", err, got)
	}
	if after := snapshot(t, f); after != files {
		t.Error("asking for a text changed a file")
	}
}

func TestBoardViews_R9_AC4_Errors(t *testing.T) {
	f := fixtureRound(t, false)
	log := filepath.Join(f.dir, "board", "events.jsonl")
	rows := strings.SplitAfter(read(t, log), "\n")
	rows[1] = `{"seq": 2}` + "\n"
	write(t, log, strings.Join(rows, ""))
	got, err := textOf(f, "A", "")
	var none *NoBoardError
	if got != "" || err == nil || !strings.Contains(err.Error(), "line 2") || errors.As(err, &none) {
		t.Errorf("a broken log: %q %v", got, err)
	}

	// a scope with no board is an error of its own type
	fresh := live(t)
	fresh.item("A", "event-log", "event-log")
	for _, c := range [][2]string{{"", "integration"}, {"", "test"}, {"Z", ""}} {
		got, err := textOf(fresh, c[0], c[1])
		if got != "" || !errors.As(err, &none) || none.Item != c[0] || none.RoundStep != c[1] {
			t.Errorf("%q: %q %v", c, got, err)
		}
	}
	empty := newFactory(t)
	if _, err := textOf(empty, "A", ""); !errors.As(err, &none) {
		t.Errorf("a log that does not exist: %v", err)
	}

	// an item whose path was refused gives that error, not "no board"
	_, err = fresh.try(event("wf-orchestrator", "item.added", "W", `{"title":"t","kind":"feature","feature":"walden/cli",`+
		`"source":"s","worktrees":[{"repo":"r","path":"wt/r/w","branch":"b","base":"main"}]}`))
	var failed *Error
	if !errors.As(err, &failed) {
		t.Fatal(err)
	}
	got, err = textOf(fresh, "W", "")
	var refused *FileError
	if got != "" || !errors.As(err, &refused) || refused.Path != "board/W-walden/cli.md" || errors.As(err, &none) {
		t.Errorf("a refused path: %q %v", got, err)
	}
}

// The three things that the commands call, with the types that they expect.
func TestBoardViews_C2_API(t *testing.T) {
	f := newFactory(t)
	var stderr strings.Builder
	var followUp func(board.Event, *board.State) error = New(f.dir, &stderr).FollowUp
	var text func(string, string) (string, error) = New(f.dir, &stderr).Text
	var closing func(board.Event) string = ClosingLine

	f.follow = followUp
	f.item("A", "event-log", "event-log")
	f.assign("A", "round0", "wf-reviewer", `"on":"design"`)
	written := f.add("wf-reviewer", "review.round", "A", `{"round":0,"on":"design",`+commit(sha1)+`,"findings":[]}`)
	want := "DONE A round 0 @ walden-factory=66fed9d: 0 blocker, 0 major, 0 minor"
	if got := closing(written); got != want {
		t.Errorf("ClosingLine: %q", got)
	}
	got, err := text("A", "")
	if err != nil || !has(lines(got), want) {
		t.Errorf("Text: %v\n%s", err, got)
	}
	if !has(lines(read(t, filepath.Join(f.dir, "board", "A-event-log.md"))), closing(written)) {
		t.Error("the board does not hold the closing line that the command prints")
	}
	if zone := New(f.dir, &stderr).Zone; offsets(zone) != offsets(MachineZone()) {
		t.Errorf("New does not use the zone of the machine: %s", zone)
	}
}
