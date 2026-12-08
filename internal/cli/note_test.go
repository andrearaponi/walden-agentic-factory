package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCommands_R4_AC8_Note(t *testing.T) {
	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	file := f.file("note.md", "The note.\nTwo lines.\n")

	f.ok(pSpec, "note", "A", "--section", "spec", "--file", file)
	e := f.last()
	wantEvent(t, e, "note", "wf-spec", "A", `{"section":"spec"}`)
	if e.Text != "The note.\nTwo lines.\n" {
		t.Errorf("text %q", e.Text)
	}

	f.ok(pSpec, "note", "--section", "spec", "--text", "no item")
	wantEvent(t, f.last(), "note", "wf-spec", "", `{"section":"spec"}`)
}

func TestCommands_R4_AC9_Sections(t *testing.T) {
	f := newFixture(t)
	f.wrong(pSpec, []string{"note", "--section", "results", "--text", "x"},
		"reproduction", "spec", "implementation", "review", "handover", "log", "usage: factory note")
	f.wrong(pSpec, []string{"note"}, "--text")
	f.ok(pSpec, "note", "--text", "x")
	wantEvent(t, f.last(), "note", "wf-spec", "", `{"section":"log"}`)
}

func TestCommands_R4_AC10_Signal(t *testing.T) {
	f := newFixture(t)
	f.ok(pImpl, "signal", "the suite took 20 min", "--source", "tests/run.sh")
	wantEvent(t, f.last(), "signal", "wf-implementer", "", `{"fact":"the suite took 20 min","source":"tests/run.sh"}`)
	f.wrong(pImpl, []string{"signal", "a fact"}, "--source", "usage: factory signal")
}

// A text that a shell would read: it reaches the log as it is.
const hardText = "Run `rm -rf` or $HOME | tee \"x\" 'y'.\n\n- è, ü, 漢字, 🚀\n\tindented $(true)\n"

func TestCommands_R5_AC1_File(t *testing.T) {
	f := newFixture(t)
	f.ok(pSpec, "note", "--file", f.file("hard.md", hardText))
	if got := f.last().Text; got != hardText {
		t.Fatalf("text %q, want %q", got, hardText)
	}
}

func TestCommands_R5_AC2_StandardInput(t *testing.T) {
	f := newFixture(t)
	f.stdin = hardText
	f.ok(pSpec, "note", "--file", "-")
	if got := f.last().Text; got != hardText {
		t.Fatalf("text %q, want %q", got, hardText)
	}
}

func TestCommands_R5_AC4_BothOrUnreadable(t *testing.T) {
	f := newFixture(t)
	file := f.file("a.md", "a")
	f.wrong(pSpec, []string{"note", "--text", "x", "--file", file}, "--text", "--file")
	missing := filepath.Join(filepath.Dir(file), "missing.md")
	f.wrong(pSpec, []string{"note", "--file", missing}, missing)
	folder := t.TempDir()
	f.wrong(pSpec, []string{"note", "--file", folder}, folder)
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("the file was made")
	}
}

func TestCommands_R12_AC1_ChecksOfTheLog(t *testing.T) {
	f := newFixture(t)
	f.addItem("A", "event-log", "event-log", "walden-factory")
	f.refused(noPane, []string{"note", "Z", "--text", "x"}, `"Z"`, "next: factory help assistant")
}
