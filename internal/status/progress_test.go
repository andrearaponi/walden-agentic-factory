package status

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// taskFolder is a worktree with a task document of the feature f, and the
// document's path.
func taskFolder(t *testing.T, content string) (string, string) {
	t.Helper()
	worktree, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(worktree, ".walden", "specs", "f", "tasks.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return worktree, path
}

// endless gives bytes without end and counts them.
type endless struct{ given int }

func (e *endless) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	e.given += len(p)
	return len(p), nil
}

func TestProgressTaskFile(t *testing.T) {
	const tasks = "- [x] 1. One\n"

	// position is how far the open file has been read.
	position := func(file *os.File) int64 {
		t.Helper()
		at, err := file.Seek(0, io.SeekCurrent)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	refused := func(name string, change func(worktree, path string)) {
		t.Helper()
		worktree, path := taskFolder(t, tasks)
		file, want, err := openTasks(worktree, "f")
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		change(worktree, path)
		if sameTasks(file, want) == nil {
			t.Errorf("%s: the document is taken", name)
		}
		if at := position(file); at != 0 {
			t.Errorf("%s: %d bytes were read", name, at)
		}
	}
	refused("replaced", func(worktree, path string) {
		other := filepath.Join(worktree, "other")
		if err := os.WriteFile(other, []byte(tasks), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(other, path); err != nil {
			t.Fatal(err)
		}
	})
	refused("a folder above became a link", func(worktree, path string) {
		outside := t.TempDir()
		folder := filepath.Dir(path)
		if err := os.Rename(folder, filepath.Join(outside, "f")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, "f"), folder); err != nil {
			t.Fatal(err)
		}
	})

	// A pipe without a writer ends as unknown, and nobody goes on waiting.
	worktree, path := taskFolder(t, tasks)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0o644); err != nil {
		t.Fatal(err)
	}
	read := make(chan bool, 1)
	go func() {
		_, ok := taskDocument(worktree, "f")
		read <- ok
	}()
	select {
	case ok := <-read:
		if ok {
			t.Error("a pipe was read as a document")
		}
	case <-time.After(10 * time.Second): // clock-bound
		t.Error("the reading waits on a pipe without a writer")
		if end, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
			end.Close()
		}
		<-read
	}

	// A document of exactly 1 MiB is read, and one a byte larger is refused by
	// its size.
	exact := tasks + strings.Repeat("x", 1<<20-len(tasks))
	worktree, path = taskFolder(t, exact)
	if got, ok := taskDocument(worktree, "f"); !ok || len(got) != 1 {
		t.Errorf("1 MiB: %v %v", got, ok)
	}
	if err := os.WriteFile(path, []byte(exact+"x"), 0o644); err != nil {
		t.Fatal(err)
	}
	file, want, err := openTasks(worktree, "f")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if sameTasks(file, want) == nil {
		t.Error("a document of 1 MiB and a byte is taken")
	}
	if at := position(file); at != 0 {
		t.Errorf("%d bytes were read of a document that is too large", at)
	}

	source := &endless{}
	text, err := readTasks(source)
	if err != nil || len(text) != 1<<20 || source.given != 1<<20 {
		t.Errorf("read %d and took %d bytes, %v: want 1 MiB and no byte more", len(text), source.given, err)
	}
}

// progressImports is the packages that each file of Progress may import besides
// those that only work on text, numbers and time.
var progressImports = map[string][]string{
	"round/activity.go":         {"encoding/json", "internal/board"},
	"round/project_estimate.go": {"encoding/json", "internal/board"},
	"status/progress.go":        {"internal/board", "internal/round"},
	"status/progress_files.go": {"errors", "io", "io/fs", "os", "path/filepath", "syscall",
		"internal/board", "internal/round"},
	"web/progress.go": {"internal/status"},
}

var plainImports = []string{"bufio", "bytes", "cmp", "fmt", "maps", "math", "regexp", "slices", "sort", "strconv",
	"strings", "time", "unicode", "unicode/utf8"}

// refusedImports is the imports of the source that the file may not have.
func refusedImports(t *testing.T, file string, source []byte) []string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	var refused []string
	for _, spec := range parsed.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		short := strings.TrimPrefix(path, "github.com/andrearaponi/walden-agentic-factory/")
		if !slices.Contains(plainImports, short) && !slices.Contains(progressImports[file], short) {
			refused = append(refused, short)
		}
	}
	return refused
}

func TestProgressImports(t *testing.T) {
	// No file of Progress is without a list.
	var found []string
	for _, pattern := range []string{"status/progress*.go", "web/progress*.go", "round/activity*.go",
		"round/project_estimate*.go"} {
		files, err := filepath.Glob(filepath.Join("..", pattern))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			name := filepath.ToSlash(strings.TrimPrefix(file, ".."+string(filepath.Separator)))
			found = append(found, name)
			if _, listed := progressImports[name]; !listed {
				t.Errorf("%s has no list of imports", name)
				continue
			}
			source, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if refused := refusedImports(t, name, source); refused != nil {
				t.Errorf("%s imports %q", name, refused)
			}
		}
	}
	if len(found) != len(progressImports) {
		t.Errorf("the files %q, and %d lists", found, len(progressImports))
	}

	// The check refuses what would start a process or open a connection, also a
	// walden status at each refresh.
	for _, path := range []string{"github.com/andrearaponi/walden-agentic-factory/internal/walden",
		"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec", "net/http", "os/exec"} {
		source := []byte("package status\n\nimport \"" + path + "\"\n")
		for file := range progressImports {
			if refused := refusedImports(t, file, source); len(refused) != 1 {
				t.Errorf("%s may import %s", file, path)
			}
		}
	}

	// Only the command of the page asks for Progress.
	var setters []string
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		if setsProgress(parsed) {
			name, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			setters = append(setters, filepath.ToSlash(name))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(setters, []string{"internal/cli/view.go"}) {
		t.Errorf("Options.Progress is set in %q", setters)
	}
}

// setsProgress says that the file asks for Progress: it assigns the option of a
// value of Options, or writes it into one.
func setsProgress(file *ast.File) bool {
	isTrue := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && id.Name == "true"
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.AssignStmt:
			for i, left := range n.Lhs {
				sel, ok := left.(*ast.SelectorExpr)
				if !ok || sel.Sel.Name != "Progress" {
					continue
				}
				on, _ := sel.X.(*ast.Ident)
				if on != nil && strings.Contains(strings.ToLower(on.Name), "opt") ||
					i < len(n.Rhs) && isTrue(n.Rhs[i]) {
					found = true
				}
			}
		case *ast.KeyValueExpr:
			if key, ok := n.Key.(*ast.Ident); ok && key.Name == "Progress" && isTrue(n.Value) {
				found = true
			}
		}
		return true
	})
	return found
}

func TestProgressOff(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\nt-impl\timplementer\n")
	at := func(minute int) string { return fmt.Sprintf("2026-12-24T10:%02d:00.000Z", minute) }
	f.openLog(at(0), "demo")
	worktree := func(id string) map[string]any {
		return map[string]any{"repo": "app", "path": "wt/app/" + id, "branch": "fs/" + id, "base": "origin/main"}
	}
	for _, id := range []string{"queued", "working", "asked"} {
		f.addItem(at(1), id, "Item "+id, "feature", "feat", worktree(id))
		document := filepath.Join(f.dir, "wt", "app", id, ".walden", "specs", "feat", "tasks.md")
		if err := os.MkdirAll(filepath.Dir(document), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(document, []byte("- [x] 1. One\n- [ ] 2. Two\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f.appendEvent(at(2), "t-orch", "item.assigned", strPtr("working"),
		map[string]any{"to": "t-impl", "step": "implementation"}, "")
	for n, audience := range []string{"operator", "assistant"} {
		f.appendEvent(at(3), "t-orch", "question.asked", strPtr("asked"),
			map[string]any{"number": n + 1, "audience": audience, "blocking": true, "question": "Which?"}, "")
	}
	f.appendEvent(at(4), "assistant", "note", nil, map[string]any{},
		"project estimate: 2026-12-26T18:00Z, valid until 2026-12-25T12:00Z")
	lock := filepath.Join(f.lockDir(), "heavy.lock")
	if err := os.MkdirAll(lock, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"owner": fmt.Sprintf("%d %s %s make test\n", os.Getpid(), at(5)[:19]+"Z", f.dir),
		"root":  f.dir + "\n",
	} {
		if err := os.WriteFile(filepath.Join(lock, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, audience := range []string{"", "operator", "assistant"} {
		read := func(progress bool) (string, string, *Data) {
			t.Helper()
			opts := DefaultOptions()
			opts.Audience, opts.Progress, opts.WithTelemetry = audience, progress, true
			opts.Now = func() time.Time { return time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC) }
			opts.Zone = time.UTC
			opts.Herdr = herdrtest.NewCore("one")
			opts.DiskFree = func(string) (float64, error) { return 100, nil }
			res, err := Read(context.Background(), f.dir, opts)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(res.Data)
			if err != nil {
				t.Fatal(err)
			}
			return textOf(t, res), string(encoded), res.Data
		}
		text, encoded, data := read(true)
		plainText, plainEncoded, plain := read(false)
		if data.Progress == nil || plain.Progress != nil || data.Progress.Damaged || len(data.Progress.Commands) != 1 {
			t.Fatalf("for %q the option changes nothing: %+v", audience, data.Progress)
		}
		if text != plainText || text == "" {
			t.Errorf("for %q the text differs:\n%s\n%s", audience, text, plainText)
		}
		if encoded != plainEncoded {
			t.Errorf("for %q the JSON differs:\n%s\n%s", audience, encoded, plainEncoded)
		}
	}
}
