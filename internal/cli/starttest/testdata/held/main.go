// Command held is the factory command with a hook that a test sets: it holds
// the first process that comes to one point of a start or of a close, parent or
// child, until the test lets it go. It is built by the tests of starttest only.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// holdLimit ends a hold that the test has forgotten.
const holdLimit = 30 * time.Second // clock-bound

func main() {
	os.Exit(cli.Main(cli.Env{
		Args:      os.Args[1:],
		Stdout:    os.Stdout,
		Stderr:    os.Stderr,
		Stdin:     os.Stdin,
		Exe:       executable(),
		Now:       time.Now,
		StartHook: hold,
	}))
}

// hold marks that this process has come to the point of HOLD_POINT, with its
// process ID in the file waiting of HOLD_DIR, and waits for the file release
// there. Only the first process to come is held.
func hold(point round.StartPoint) {
	dir := os.Getenv("HOLD_DIR")
	if dir == "" || string(point) != os.Getenv("HOLD_POINT") {
		return
	}
	mark, err := os.OpenFile(filepath.Join(dir, "waiting"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(mark, "%d\n", os.Getpid())
	_ = mark.Close()
	for deadline := time.Now().Add(holdLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(dir, "release")); err == nil {
			return
		}
	}
}

// executable is the path by which the binary was called, as in cmd/factory.
func executable() string {
	if strings.Contains(os.Args[0], "/") {
		if path, err := filepath.Abs(os.Args[0]); err == nil {
			return path
		}
	}
	path, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	return path
}
