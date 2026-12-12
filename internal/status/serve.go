package status

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

// readServeLine probes state/serve.lock and state/serve.pid strictly read-only
// without creating state/ or any file under it, and without importing internal/serve.
func readServeLine(factoryDir string) string {
	stateDir := filepath.Join(factoryDir, "state")
	lockPath := filepath.Join(stateDir, "serve.lock")
	fd, err := syscall.Open(lockPath, syscall.O_RDONLY, 0)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ENOTDIR) {
		return "serve: not running"
	}
	if err != nil {
		return "serve: state cannot be read"
	}
	defer syscall.Close(fd)

	for {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err == nil {
			_ = syscall.Flock(fd, syscall.LOCK_UN)
			return "serve: not running"
		}
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return fmt.Sprintf("serve: running (pid %s)", readServePIDString(stateDir))
		}
		return "serve: state cannot be read"
	}
}

func readServePIDString(stateDir string) string {
	raw, err := os.ReadFile(filepath.Join(stateDir, "serve.pid"))
	if err != nil {
		return "unknown"
	}
	s := strings.TrimSpace(string(raw))
	if s == "" {
		return "unknown"
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return "unknown"
		}
	}
	pid, err := strconv.Atoi(s)
	if err != nil || pid <= 0 {
		return "unknown"
	}
	return strconv.Itoa(pid)
}
