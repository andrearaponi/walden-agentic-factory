package view

// The readers of 0.3.1, run from a copy of the scripts of the tree in the bin/
// of a factory folder.

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// tool finds a program that the readers need. A test does not go on without it.
func tool(t *testing.T, name string) string {
	t.Helper()
	path, err := exec.LookPath(name)
	if err != nil {
		t.Fatalf("the readers of 0.3.1 need %s: %v", name, err)
	}
	return path
}

// installReaders copies the scripts of the tree into the bin/ of a factory.
func installReaders(t *testing.T, dir string) {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	scripts, err := os.ReadDir(filepath.Join("..", "..", "scripts"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range scripts {
		if entry.IsDir() {
			continue
		}
		content := read(t, filepath.Join("..", "..", "scripts", entry.Name()))
		if err := os.WriteFile(filepath.Join(bin, entry.Name()), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// run runs a program with an environment that is built whole: a PATH with the
// tools of the readers and no herdr, and a HOME of its own. extra is a folder
// of stand-ins that goes first on the PATH, or "".
func run(t *testing.T, folder, extra string, command ...string) (stdout string, status int) {
	t.Helper()
	tools := t.TempDir()
	for _, name := range []string{"python3", "bash", "sh", "git", "awk", "basename", "cat", "cmp", "cut", "diff",
		"dirname", "grep", "head", "sed", "tail", "tr", "mkdir", "date"} {
		if err := os.Symlink(tool(t, name), filepath.Join(tools, name)); err != nil {
			t.Fatal(err)
		}
	}
	path := tools
	if extra != "" {
		path = extra + string(os.PathListSeparator) + path
	}
	program := command[0]
	if !strings.Contains(program, "/") {
		program = filepath.Join(tools, program)
	}
	cmd := exec.Command(program, command[1:]...)
	cmd.Dir = folder
	cmd.Env = []string{"PATH=" + path, "HOME=" + t.TempDir(), "FACTORY_LOW_DISK_GB=0", "PYTHONDONTWRITEBYTECODE=1",
		"LANG=C.UTF-8", "PYTHONIOENCODING=utf-8"}
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	err := cmd.Run()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		status = exit.ExitCode()
	case err != nil:
		t.Fatal(err)
	}
	if errs.Len() > 0 {
		t.Logf("%s: stderr: %s", strings.Join(command, " "), errs.String())
	}
	return out.String(), status
}

// script runs a reader of the bin/ of a factory with python3 and wants it to
// succeed.
func script(t *testing.T, dir string, args ...string) string {
	t.Helper()
	args[0] = filepath.Join(dir, "bin", args[0])
	out, status := run(t, dir, "", append([]string{"python3", "-B"}, args...)...)
	if status != 0 {
		t.Fatalf("%s: exit %d: %s", strings.Join(args, " "), status, out)
	}
	return out
}

// probe calls a function of the telemetry and decodes its result.
func probe(t *testing.T, dir, function string, args ...string) any {
	t.Helper()
	file, err := filepath.Abs(filepath.Join("testdata", "probe.py"))
	if err != nil {
		t.Fatal(err)
	}
	command := append([]string{"python3", "-B", file, filepath.Join(dir, "bin"), function}, args...)
	out, status := run(t, dir, "", command...)
	if status != 0 {
		t.Fatalf("%s: exit %d", function, status)
	}
	var result any
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("%s: %v in %q", function, err, out)
	}
	return result
}

// writeViews puts the views of a log in a folder, as files.
func writeViews(t *testing.T, dir string, views map[string]string) {
	t.Helper()
	for path, content := range views {
		full := filepath.Join(dir, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		_ = os.Remove(full)
		write(t, full, content)
	}
}
