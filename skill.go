// Package skill gives the binary what it takes from the skill it is built with.
// It sits next to SKILL.md because go:embed cannot reach a parent folder.
package skill

import (
	_ "embed"
	"strings"
)

//go:embed SKILL.md
var manifest string

// Version is the metadata.version of the front matter of SKILL.md.
func Version() string {
	front, _, _ := strings.Cut(strings.TrimPrefix(manifest, "---\n"), "\n---")
	metadata := false
	for _, line := range strings.Split(front, "\n") {
		if !strings.HasPrefix(line, " ") {
			metadata = strings.TrimSpace(line) == "metadata:"
			continue
		}
		if value, found := strings.CutPrefix(strings.TrimSpace(line), "version:"); metadata && found {
			return strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	return ""
}
