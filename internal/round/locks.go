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
