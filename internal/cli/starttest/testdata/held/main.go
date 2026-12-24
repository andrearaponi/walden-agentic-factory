// Command held is the factory command with a hook that a test sets: it holds
// the first process that comes to one point of a start or of a close, parent or
// child, until the test lets it go. It is built by the tests of starttest and
// of startordertest only.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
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

// The holds of one process, in the order in which it comes to them. Each has
// its variables: HOLD_DIR, HOLD_POINT and HOLD_SKIP, and the same after HOLD2
// and HOLD3.
var holds = []string{"HOLD", "HOLD2", "HOLD3"}

// passed counts how often this process has come to the point of each hold.
var passed [3]int

// hold holds the process at each hold that has this point.
func hold(point round.StartPoint) {
	for i, name := range holds {
		dir := os.Getenv(name + "_DIR")
		if dir == "" || string(point) != os.Getenv(name+"_POINT") {
			continue
		}
		passed[i]++
		if skip, _ := strconv.Atoi(os.Getenv(name + "_SKIP")); passed[i] > skip {
			wait(dir)
		}
	}
}

// wait marks that the process is held, with its process ID in the file waiting
// of the folder, and waits for the file release there. Only the first process
// to come is held.
func wait(dir string) {
	mark, err := os.OpenFile(filepath.Join(dir, "waiting"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintf(mark, "%d\n", os.Getpid())
	_ = mark.Close()
	for deadline := time.Now().Add(holdLimit); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) { // clock-bound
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
