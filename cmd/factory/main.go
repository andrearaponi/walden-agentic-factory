// Command factory keeps the state of a round of the factory in a log of events.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
)

func main() {
	os.Exit(cli.Main(cli.Env{
		Args:   os.Args[1:],
		Stdout: os.Stdout,
		Stderr: os.Stderr,
		Stdin:  os.Stdin,
		Exe:    executable(),
		Now:    time.Now,
	}))
}

// executable is the path by which the binary was called. os.Executable follows
// links on Linux, and a bin/factory that is a link must still name its round.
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
