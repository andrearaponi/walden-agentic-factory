package lock

import (
	"fmt"
	"os"
	"path/filepath"
)

func (r *runner) appendIncident(kind, detail string) {
	path := filepath.Join(r.locksDir, "incidents.log")
	line := fmt.Sprintf("%s\t%s\t%s\t%s\n", r.utcNow(), r.opts.Resource, kind, detail)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err == nil {
		_, _ = f.WriteString(line)
		_ = f.Close()
	}
	r.emitIncidentLog(kind, detail)
}
