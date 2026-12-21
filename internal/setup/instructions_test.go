package setup

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Exercise the command shipped to agents, not a second implementation of it.
func TestInstructionsPrivateTemporaryFiles(t *testing.T) {
	for _, mode := range []string{"new", "existing", "tmp symlink", "agent symlink", "blocked path"} {
		t.Run(mode, func(t *testing.T) {
			base := t.TempDir()
			dir := filepath.Join(base, "round with a long path and spaces")
			var out bytes.Buffer
			if err := Run(Options{Mode: ModeRound, Dir: dir, Name: "instructions", Prefix: "test", Skill: repoRoot(t), Executable: fakeExe(t, "#!/bin/sh\n"), Stdout: &out, Stderr: &out}); err != nil {
				t.Fatalf("init: %v\n%s", err, &out)
			}
			raw, err := os.ReadFile(filepath.Join(dir, "PLAN.md"))
			if err != nil {
				t.Fatal(err)
			}
			const marker = "# Private temporary files. Run from the factory folder.\n"
			_, tail, ok := strings.Cut(string(raw), marker)
			if !ok {
				t.Fatal("generated plan lacks private-temp recipe")
			}
			recipe, _, ok := strings.Cut(tail, "\n```")
			if !ok {
				t.Fatal("private-temp recipe lacks closing fence")
			}
			recipe = strings.ReplaceAll(recipe, "<your agent name>", "test-implementer")
			private := filepath.Join(dir, "tmp", "test-implementer")
			switch mode {
			case "existing":
				if err := os.Mkdir(private, 0755); err != nil {
					t.Fatal(err)
				}
				// Make the fixture world-readable even when the runner uses umask 077.
				if err := os.Chmod(private, 0755); err != nil {
					t.Fatal(err)
				}
			case "tmp symlink":
				if err := os.Remove(filepath.Join(dir, "tmp")); err != nil { // empty fixture directory
					t.Fatal(err)
				}
				if err := os.Symlink(base, filepath.Join(dir, "tmp")); err != nil {
					t.Fatal(err)
				}
			case "agent symlink":
				if err := os.Symlink(base, private); err != nil {
					t.Fatal(err)
				}
			case "blocked path":
				if err := os.WriteFile(private, nil, 0600); err != nil {
					t.Fatal(err)
				}
			}
			// The round itself can be reached through a symlink, as on macOS.
			alias := filepath.Join(base, "round alias")
			if err := os.Symlink(dir, alias); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/bash", "-c", "umask 000; before=$(umask); "+recipe+" && test \"$(umask)\" = \"$before\" && printf '%s\\n' \"$TMPDIR\" && mktemp \"$TMPDIR/proof.XXXXXX\" && : > \"$TMPDIR/plain-file\"")
			cmd.Dir = alias
			// Preserve the logical cwd so pwd without -P would expose the alias.
			cmd.Env = append(os.Environ(), "TMPDIR="+base, "PWD="+alias)
			got, runErr := cmd.CombinedOutput()
			if mode != "new" && mode != "existing" {
				if runErr == nil {
					t.Fatalf("unsafe recipe succeeded: %s", got)
				}
				if _, err := os.Stat(filepath.Join(base, "test-implementer")); !os.IsNotExist(err) {
					t.Fatalf("recipe escaped private path: %v", err)
				}
				return
			}
			if runErr != nil {
				t.Fatalf("recipe: %v\n%s", runErr, got)
			}
			lines := strings.Split(strings.TrimSpace(string(got)), "\n")
			canonical, err := filepath.EvalSymlinks(private)
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) != 2 || lines[0] != canonical || filepath.Dir(lines[1]) != canonical {
				t.Fatalf("not canonical or not private: %q, want %s", got, canonical)
			}
			// The 0700 directory protects even a file created with a permissive umask.
			for path, perm := range map[string]os.FileMode{canonical: 0700, lines[1]: 0600, filepath.Join(canonical, "plain-file"): 0666} {
				info, err := os.Stat(path)
				if err != nil || info.Mode().Perm() != perm {
					t.Fatalf("%s: want mode %o, got %v, %v", path, perm, info, err)
				}
			}
		})
	}
}

func TestInstructionsHandoffGuidance(t *testing.T) {
	root := repoRoot(t)
	for path, phrases := range map[string][]string{
		"assets/factory/roles/orchestrator.md": {
			"Check `{{FACTORY}}/bin/factory agents list` before a hand-off",
			"Never follow an assignment with another prompt",
			"Only if the spec agent explicitly asks",
			"not the work, role, or rules already in PLAN.md",
			"Read the item board once with `bin/factory show <item>`, including its Handover",
			"Reset a worker's context between items as PLAN.md says",
			"A screen or turn end never closes a step",
		},
		"references/running.md": {
			"Read the current item board once with `bin/factory show <item>`",
			"The command renders from the log even if the board file is stale",
		},
		"assets/factory/PLAN.md": {
			"Read the current board once with `bin/factory show <item>`",
			"Read it again after a handover or an event that changes the item",
			"not to the running agent CLI",
			"Pass the private path explicitly to tools that ignore it",
		},
	} {
		raw, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		for _, phrase := range phrases {
			if !strings.Contains(string(raw), phrase) {
				t.Errorf("%s lacks %q", path, phrase)
			}
		}
	}
}
