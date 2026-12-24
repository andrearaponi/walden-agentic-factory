package cli

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

const keptCheck = "the instructions for a kept worker and a window"

// copyTree writes the tree under test, without its history and specification.
func copyTree(t *testing.T, root string) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		switch {
		case rel == ".git" || rel == ".walden":
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		case d.IsDir():
			return os.MkdirAll(filepath.Join(dst, rel), 0o700)
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), data, info.Mode().Perm())
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

// bounded runs a tool of the tree with an outer limit and returns its output.
func bounded(t *testing.T, env []string, name string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestObserversLintControl(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tree := copyTree(t, root)
	script := filepath.Join(tree, "tests", "kept-instructions.py")
	check := func() (string, error) { return bounded(t, os.Environ(), "python3", "-I", script, tree) }
	if out, err := check(); err != nil {
		t.Fatalf("the unchanged copy: %v\n%s", err, out)
	}
	raw, err := bounded(t, os.Environ(), "python3", "-I", "-c",
		"import json, runpy, sys; print(json.dumps(runpy.run_path(sys.argv[1])['REQUIRED']))", script)
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	var required map[string][]string
	if err := json.Unmarshal([]byte(raw), &required); err != nil {
		t.Fatal(err)
	}
	// The exception to the ban on a second prompt names the return and both of
	// its cases, wherever the ban is.
	for _, path := range []string{"assets/factory/roles/orchestrator.md", "references/running.md"} {
		held := strings.Join(required[path], "\n")
		for _, words := range []string{"except the one prompt after a worker's return", "a prompt that was not sent", "a closing command that was refused"} {
			if !strings.Contains(held, words) {
				t.Fatalf("the lint does not hold %q in %s", words, path)
			}
		}
	}

	// changed runs the check with one file replaced and restores it after.
	changed := func(path, content, want string) {
		t.Helper()
		full := filepath.Join(tree, path)
		original, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := check()
		if err == nil || !strings.Contains(out, want) {
			t.Errorf("%s: the check passed or said something else, want %q: %v\n%s", path, want, err, out)
		}
		if err := os.WriteFile(full, original, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(tree, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for path, phrases := range required {
		text := read(path)
		for _, phrase := range phrases {
			if !strings.Contains(text, phrase) {
				t.Errorf("%s: cannot remove %q", path, phrase)
				continue
			}
			changed(path, strings.ReplaceAll(text, phrase, ""), path+": missing: "+phrase)
		}
	}
	scanned := []string{"SKILL.md", "README.md", "references/running.md", "assets/factory/PLAN.md", "assets/factory/roles/orchestrator.md"}
	for _, path := range scanned {
		for _, command := range []string{"hc attach --observe <address>", "hc attach <address>", "hc attach t7", "hc attach --observe box/t12"} {
			changed(path, read(path)+"\nRun `"+command+"`.\n", path+": a bare command: "+command[:len("hc attach")])
		}
	}
	changed("references/running.md", read("references/running.md")+"\nFor `?`, check Core availability, not the worker.\n", "the old advice")

	// The lint itself fails on such a copy, under the name of this check.
	running := filepath.Join(tree, "references", "running.md")
	if err := os.WriteFile(running, []byte(read("references/running.md")+"\nRun `hc attach t7`.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := bounded(t, append(os.Environ(), "SKILL="+tree), "bash", filepath.Join(tree, "tests", "lint.sh"))
	if err == nil || !strings.Contains(out, "FAIL  "+keptCheck) || !strings.Contains(out, "a bare command: hc attach t7") {
		t.Fatalf("lint on the changed copy: %v\n%.3000s", err, out)
	}
}

func TestObserversNewRound(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	rt := herdrtest.Install(t)
	built := buildFactoryBinary(t, filepath.Join(t.TempDir(), "factory"))
	// The service rule: what is started is the compiled program, never a test
	// runner.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	a, errA := os.Stat(built)
	b, errB := os.Stat(self)
	if errA != nil || errB != nil || os.SameFile(a, b) || a.Mode()&0o100 == 0 {
		t.Fatalf("not the built program: %s %v %v", built, errA, errB)
	}
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), "HC_SOCKET=" + filepath.Join(rt.State, "endpoint")}
	dir := filepath.Join(t.TempDir(), "round")
	if out, err := bounded(t, env, built, "init", dir, "--name", "wf-window", "--skill", root); err != nil {
		t.Fatalf("init: %v\n%s", err, out)
	}
	installed := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	role, plan := installed("roles/orchestrator.md"), installed("PLAN.md")
	for text, wants := range map[string][]string{
		role: {
			"- **`kept`**", "Assign that worker nothing new and release nothing.",
			"`bin/factory agents commands <name>`", "blocking when an open item needs the worker.",
			"**A worker that could not be verified:**", "**After the return,**",
			"except the one prompt after a worker's return, below, for a prompt that was not sent or a closing command that was refused.",
		},
		plan: {"`bin/factory agents commands <name>`", "`hc attach --observe`"},
	} {
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("the installed text lacks %q", want)
			}
		}
		// A round needs no window, so its texts ask for no command of it.
		if strings.Contains(text, "herdr-app") || strings.Contains(text, "hc attach <") {
			t.Error("the installed text asks for the window or gives a bare command")
		}
	}
	// The command that the texts name is one that the round's program has.
	out, err := bounded(t, env, filepath.Join(dir, "bin", "factory"), "help", "orchestrator")
	if err != nil || !strings.Contains(out, "agents commands") {
		t.Fatalf("help: %v\n%s", err, out)
	}
}
