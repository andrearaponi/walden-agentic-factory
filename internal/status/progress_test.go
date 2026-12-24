package status

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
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
