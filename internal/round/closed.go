package round

import (
	"os"
	"path/filepath"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// Closed reports whether a round is closed: by an event of its log, or by the
// regular file state/closed of its factory folder.
func Closed(factoryDir string, state *board.State) bool {
	if state != nil && state.Status == "closed" {
		return true
	}
	if factoryDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(factoryDir, "state", "closed"))
	return err == nil && info.Mode().IsRegular()
}
