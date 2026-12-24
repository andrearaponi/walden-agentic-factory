package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The panel of the usage monitor is dismissed by typing, so the guide names the
// private reference for the Core of the round, not an address, and the check of
// the guides refuses the old words.
func TestUsagePanelInstruction(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tree := copyTree(t, root)
	script := filepath.Join(tree, "tests", "kept-instructions.py")
	check := func() (string, error) { return bounded(t, os.Environ(), "python3", "-I", script, tree) }
	guide := filepath.Join(tree, "references", "agent-clis.md")
	data, err := os.ReadFile(guide)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Only the operator dismisses the panel, by typing.",
		"`bin/factory agents commands usage`",
		"without `--observe`",
		"[running.md](running.md), section 1, says",
		"an address alone is not enough",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the guide does not say %q", want)
		}
	}
	if out, err := check(); err != nil {
		t.Fatalf("the unchanged copy: %v\n%s", err, out)
	}
	const old = "The operator can dismiss the panel by attaching to the verified address."
	if err := os.WriteFile(guide, []byte(string(data)+"\n"+old+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := check()
	if err == nil || !strings.Contains(out, "references/agent-clis.md: the old advice: "+old) {
		t.Errorf("the old words: %v\n%s", err, out)
	}
}
