package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// line writes an event of the log by hand.
func line(seq int, typ, data string) string {
	actor := "wf-test"
	if strings.HasPrefix(typ, "log.") {
		actor = "factory"
	}
	return `{"seq":` + strconv.Itoa(seq) + `,"at":"2026-12-07T08:00:00.000Z","actor":"` + actor + `","type":"` + typ +
		`","item":null,"ref":null,"data":` + data + `,"text":""}` + "\n"
}

func opened(seq int) string {
	return line(seq, "log.opened", `{"format":1,"round":"wf-test","version":"0.4.0"}`)
}

func note(seq int) string { return line(seq, "note", `{}`) }

// validLog is a log of n events.
func validLog(n int) string {
	log := opened(1)
	for seq := 2; seq <= n; seq++ {
		log += note(seq)
	}
	return log
}

// factoryWith makes a factory folder whose log has this content.
func factoryWith(t *testing.T, log string) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dir, "board", "events.jsonl"), log)
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type result struct {
	code           int
	stdout, stderr string
}

// call runs the command line in the test's process, as the binary of a factory
// folder would.
func call(dir string, args ...string) result {
	var stdout, stderr bytes.Buffer
	code := Main(Env{
		Args: args, Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""),
		Exe: filepath.Join(dir, "bin", "factory"),
		Now: func() time.Time { return time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC) },
	})
	return result{code, stdout.String(), stderr.String()}
}

func (r result) want(t *testing.T, code int, stdout, stderr string) {
	t.Helper()
	if r.code != code || r.stdout != stdout || r.stderr != stderr {
		t.Fatalf("exit %d, stdout %q, stderr %q\nwant %d, %q, %q", r.code, r.stdout, r.stderr, code, stdout, stderr)
	}
}

// snapshot is every file of a folder with its bytes and modification time.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var out strings.Builder
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		out.WriteString(path)
		if !info.IsDir() {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			out.WriteString(" " + info.ModTime().UTC().Format(time.RFC3339Nano) + " " + strconv.Quote(string(content)))
		}
		out.WriteString("\n")
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// age gives every file of a folder an old modification time, so that a rewrite
// of the same bytes shows.
func age(t *testing.T, dir string) {
	t.Helper()
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		return os.Chtimes(path, old, old)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// problems returns the lines of an output that report a line of the log.
func problems(output string) []string {
	var out []string
	for _, l := range strings.Split(output, "\n") {
		if strings.HasPrefix(l, "line ") {
			out = append(out, l)
		}
	}
	return out
}

func lastLine(output string) string {
	lines := strings.Split(strings.TrimSuffix(output, "\n"), "\n")
	return lines[len(lines)-1]
}
