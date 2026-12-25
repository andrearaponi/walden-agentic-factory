package status

// The files that only Progress reads: the task documents of the items. Every
// file access of the part is in this file, and what it means is decided in
// progress.go. Nothing here starts a process or writes.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// taskLimit is the largest task document that is read.
const taskLimit = 1 << 20

var errNotTasks = errors.New("not a task document of the worktree")

// taskLine is a task: a box with a number, with no indent or one of two spaces.
var taskLine = regexp.MustCompile(`^(?:  )?- \[([ x])\] ([0-9]+\.|[0-9]+\.[0-9]+\.?) +(.*)$`)

// progressFiles is what Progress reads from files.
type progressFiles struct {
	tasks    map[string][]taskDoc // by item id, one for each repository
	commands []command            // the held locks of this factory, by name
}

// command is a command of this factory that holds an exclusive resource.
type command struct {
	resource string
	item     string // the item in whose worktree it was started, or empty
	since    time.Time
	process  string // ProcessThere, ProcessGroup or ProcessUnknown
}

// taskDoc is the task document of an item in one repository.
type taskDoc struct {
	repo  string
	known bool // it could be read, and it has tasks
	tasks []docTask
}

// docTask is one box of a task document.
type docTask struct {
	number  string
	title   string
	checked bool
}

// readProgressFiles reads the task documents of the items with a feature that
// are in implementation, in review or ready, and the files of the held locks.
func readProgressFiles(f *round.Folder, snap *round.Snapshot, lockDir string, locks []round.Lock) progressFiles {
	factoryDir := f.Dir
	out := progressFiles{tasks: map[string][]taskDoc{}, commands: readCommands(f, snap, lockDir, locks)}
	if len(snap.Report.Problems) > 0 {
		return out
	}
	for _, it := range snap.State.Items {
		if it.Feature == "" || it.Phase != "implementation" && it.Phase != "review" && it.Phase != "ready" {
			continue
		}
		for _, wt := range it.Worktrees {
			tasks, ok := taskDocument(resolveWorktreePath(factoryDir, wt.Path), it.Feature)
			out.tasks[it.ID] = append(out.tasks[it.ID], taskDoc{repo: wt.Repo, known: ok, tasks: tasks})
		}
	}
	return out
}

// readCommands is the held locks whose root file names this folder, compared
// as whole paths after links are resolved.
func readCommands(f *round.Folder, snap *round.Snapshot, lockDir string, locks []round.Lock) []command {
	var out []command
	for _, lk := range locks {
		if lk.State != "held" {
			continue
		}
		hold, ok := round.ReadHold(lockDir, lk.Name)
		if !ok || hold.Root == "" || realPath(hold.Root) != realPath(f.Dir) {
			continue
		}
		c := command{resource: lk.Name, since: hold.Since, process: ProcessUnknown}
		switch {
		case hold.PID > 0 && round.ProcessAlive(hold.PID):
			c.process = ProcessThere
		case hold.Group > 0 && round.ProcessGroupAlive(hold.Group):
			c.process = ProcessGroup
		}
		if len(snap.Report.Problems) == 0 {
			c.item = itemOfWorktree(f.Dir, snap, hold.Worktree)
		}
		out = append(out, c)
	}
	return out
}

// itemOfWorktree is the first item, not dropped, that has the worktree.
func itemOfWorktree(factoryDir string, snap *round.Snapshot, worktree string) string {
	if worktree == "" {
		return ""
	}
	want := realPath(worktree)
	for _, it := range snap.State.Items {
		if it.Dropped {
			continue
		}
		for _, wt := range it.Worktrees {
			if realPath(resolveWorktreePath(factoryDir, wt.Path)) == want {
				return it.ID
			}
		}
	}
	return ""
}

// realPath is the path with its links resolved, or as it is.
func realPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}

// taskDocument is the tasks of the feature in the worktree. It is false when the
// document cannot be read as one, or has no task.
func taskDocument(worktree, feature string) ([]docTask, bool) {
	file, want, err := openTasks(worktree, feature)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	if sameTasks(file, want) != nil {
		return nil, false
	}
	text, err := readTasks(file)
	if err != nil {
		return nil, false
	}
	tasks := parseTasks(string(text))
	return tasks, len(tasks) > 0
}

// openTasks opens the task document: the feature is one plain folder name, and
// no link inside the worktree leads to the file. It opens without following a
// link and without waiting, which matters for a pipe.
func openTasks(worktree, feature string) (*os.File, string, error) {
	if feature == "" || feature == "." || feature == ".." || strings.ContainsRune(feature, filepath.Separator) {
		return nil, "", errNotTasks
	}
	resolved, err := filepath.EvalSymlinks(worktree)
	if err != nil {
		return nil, "", err
	}
	want := filepath.Join(resolved, ".walden", "specs", feature, "tasks.md")
	got, err := filepath.EvalSymlinks(want)
	if err != nil {
		return nil, "", err
	}
	if got != want {
		return nil, "", errNotTasks
	}
	file, err := os.OpenFile(want, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, "", err
	}
	return file, want, nil
}

// sameTasks asks, before the first byte is read, that the open file is a
// regular file of the size that is read, and that it is still the file at want
// with no link on the way.
func sameTasks(file *os.File, want string) error {
	open, err := file.Stat()
	if err != nil {
		return err
	}
	got, err := filepath.EvalSymlinks(want)
	if err != nil {
		return err
	}
	there, err := os.Lstat(want)
	if err != nil {
		return err
	}
	if got != want || !open.Mode().IsRegular() || !os.SameFile(open, there) || open.Size() > taskLimit {
		return errNotTasks
	}
	return nil
}

// readTasks reads at most the limit, and no byte beyond it.
func readTasks(source io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(source, taskLimit))
}

// parseTasks is the tasks of a document, outside its fenced blocks.
func parseTasks(text string) []docTask {
	var out []docTask
	fence := ""
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " ")
		if fence != "" {
			// A fence closes with its own character, at least as often.
			if strings.HasPrefix(trimmed, fence) && strings.Trim(trimmed, fence[:1]+" \t") == "" {
				fence = ""
			}
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fence = trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, trimmed[:1]))]
			continue
		}
		if m := taskLine.FindStringSubmatch(line); m != nil {
			out = append(out, docTask{number: strings.TrimSuffix(m[2], "."), title: m[3], checked: m[1] == "x"})
		}
	}
	return out
}
