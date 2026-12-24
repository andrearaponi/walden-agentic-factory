package round

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Lock describes a held or dirty exclusive-resource lock in the lock directory.
type Lock struct {
	Name  string
	State string // "held" or "dirty"
	By    string // "this factory" or "another factory" (held only)
	Owner string // owner line or "(unsigned)" (held only)
	Mark  string // first line of <name>.dirty (dirty only)
}

// ReadLocks lists held locks (sorted by name) followed by dirty locks (sorted
// by name) in lockDir. A resource that has both <name>.lock and <name>.dirty is
// reported only as dirty. A missing lockDir returns an empty slice and nil error.
func ReadLocks(lockDir, absDir, realDir string) ([]Lock, error) {
	entries, err := os.ReadDir(lockDir)
	if errors.Is(err, fs.ErrNotExist) {
		return []Lock{}, nil
	}
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)

	dirtySet := make(map[string]bool)
	var dirtyNames []string
	for _, n := range names {
		if base, ok := strings.CutSuffix(n, ".dirty"); ok && base != "" {
			dirtySet[base] = true
			dirtyNames = append(dirtyNames, base)
		}
	}
	var heldNames []string
	for _, n := range names {
		if base, ok := strings.CutSuffix(n, ".lock"); ok && base != "" && !dirtySet[base] {
			heldNames = append(heldNames, base)
		}
	}

	locks := make([]Lock, 0, len(heldNames)+len(dirtyNames))
	for _, name := range heldNames {
		ownerBytes, readErr := os.ReadFile(filepath.Join(lockDir, name+".lock", "owner"))
		owner := "(unsigned)"
		if readErr == nil {
			owner = strings.TrimSpace(string(ownerBytes))
		}
		by := "another factory"
		if (absDir != "" && strings.Contains(owner, absDir)) || (realDir != "" && strings.Contains(owner, realDir)) {
			by = "this factory"
		}
		locks = append(locks, Lock{
			Name:  name,
			State: "held",
			By:    by,
			Owner: owner,
		})
	}
	for _, name := range dirtyNames {
		mark := ""
		if markBytes, readErr := os.ReadFile(filepath.Join(lockDir, name+".dirty")); readErr == nil {
			first, _, _ := strings.Cut(string(markBytes), "\n")
			mark = strings.TrimSpace(first)
		}
		locks = append(locks, Lock{
			Name:  name,
			State: "dirty",
			Mark:  mark,
		})
	}
	return locks, nil
}

// ReadLockHead reads the journal files of <lockDir>/<name>.lock.
// It returns ok == true whenever worktree != "" and pid > 0, leaving root and
// commit empty when absent so both factory status and factory close can reuse it.
func ReadLockHead(lockDir, name string) (root, worktree, commit string, pid int, ok bool) {
	dir := filepath.Join(lockDir, name+".lock")
	headBytes, err := os.ReadFile(filepath.Join(dir, "head"))
	if err != nil {
		return "", "", "", 0, false
	}
	headLines := strings.Split(string(headBytes), "\n")
	worktree = strings.TrimSpace(headLines[0])
	if len(headLines) >= 2 {
		commit = strings.TrimSpace(headLines[1])
	}
	ownerBytes, err := os.ReadFile(filepath.Join(dir, "owner"))
	if err != nil {
		return "", "", "", 0, false
	}
	ownerFields := strings.Fields(string(ownerBytes))
	if len(ownerFields) == 0 {
		return "", "", "", 0, false
	}
	pid, err = strconv.Atoi(ownerFields[0])
	if err != nil || pid <= 0 || worktree == "" {
		return "", "", "", 0, false
	}
	if rootBytes, err := os.ReadFile(filepath.Join(dir, "root")); err == nil {
		root = strings.TrimSpace(string(rootBytes))
	}
	return root, worktree, commit, pid, true
}

// Hold is what the files of a held lock say about its command. A value that is
// not there, or cannot be read, is zero.
type Hold struct {
	Root     string // the factory folder of the holder
	Worktree string // the worktree in which the command was started
	PID      int    // of the process that holds the lock
	Group    int    // the process group of the command
	Since    time.Time
}

// ReadHold reads the files of <lockDir>/<name>.lock and asks nothing about
// their processes. It is false when the lock is not there.
func ReadHold(lockDir, name string) (Hold, bool) {
	dir := filepath.Join(lockDir, name+".lock")
	if _, err := os.Stat(dir); err != nil {
		return Hold{}, false
	}
	first := func(file string) string {
		content, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			return ""
		}
		line, _, _ := strings.Cut(string(content), "\n")
		return strings.TrimSpace(line)
	}
	// A group of 1 or less would ask about every process.
	h := Hold{Root: first("root"), Worktree: first("head"), Group: lockNumber(first("group"), 2)}
	owner := strings.Fields(first("owner"))
	if len(owner) > 0 {
		h.PID = lockNumber(owner[0], 1)
	}
	if len(owner) > 1 {
		for _, layout := range []string{"2006-01-02T15:04:05Z", "2006-01-02T15:04:05"} {
			if t, err := time.ParseInLocation(layout, owner[1], time.UTC); err == nil {
				h.Since = t
				break
			}
		}
	}
	return h, true
}

// lockNumber is a process number of a lock file: decimal digits, from least to
// the largest that a process can have. Anything else is 0.
func lockNumber(raw string, least uint64) int {
	n, err := strconv.ParseUint(raw, 10, 31)
	if err != nil || n < least {
		return 0
	}
	return int(n)
}

// ProcessAlive reports whether a process with the given positive PID exists.
func ProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// ProcessGroupAlive reports whether at least one process in positive process
// group pgid exists.
func ProcessGroupAlive(pgid int) bool {
	if pgid <= 0 {
		return false
	}
	err := syscall.Kill(-pgid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}
