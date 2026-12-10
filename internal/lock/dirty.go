package lock

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func (r *runner) markDirty(why string) {
	owner := strings.TrimSpace(readFileString(filepath.Join(r.lockPath, "owner")))
	root := strings.TrimSpace(readFileString(filepath.Join(r.lockPath, "root")))
	ownerShown := owner
	if ownerShown == "" {
		ownerShown = "unknown"
	}
	rootShown := root
	if rootShown == "" {
		rootShown = "unknown"
	}
	rootCmd := root
	if rootCmd == "" {
		rootCmd = "<factory>"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "%s %s was left dirty: %s\n", r.utcNow(), r.opts.Resource, why)
	fmt.Fprintf(&b, "  holder:  %s\n", ownerShown)
	fmt.Fprintf(&b, "  factory: %s\n", rootShown)
	fmt.Fprintf(&b, "  Its shared state may not have been put back. Nobody can use %s until one of:\n", r.opts.Resource)
	fmt.Fprintf(&b, "    %s/bin/factory lock %s --recover   the post hook of that holder runs again\n", rootCmd, r.opts.Resource)
	fmt.Fprintf(&b, "    %s/bin/factory lock %s --clear     after the state was put back by hand\n", rootCmd, r.opts.Resource)

	tmp := filepath.Join(r.locksDir, fmt.Sprintf(".%s.dirty.%d", r.opts.Resource, r.pid))
	_ = os.WriteFile(tmp, []byte(b.String()), 0o644)
	defer func() { _ = os.Remove(tmp) }()

	if err := os.Link(tmp, r.dirtyPath); err == nil {
		r.appendIncident("dirty", fmt.Sprintf("%s (%s)", why, ownerShown))
		r.notifyDirty(
			fmt.Sprintf("%s is dirty", r.opts.Resource),
			fmt.Sprintf("%s. Nobody can use it until it is recovered or cleared.", why),
		)
	}
}

func (r *runner) refuseDirty() int {
	if b, err := os.ReadFile(r.dirtyPath); err == nil {
		_, _ = r.stderr.Write(b)
	}
	fmt.Fprintf(r.stderr, "with-lock: %s is dirty: the command was not run\n", r.opts.Resource)
	return 76
}

func (r *runner) notifyDirty(title, body string) {
	if r.opts.Notify != nil {
		r.opts.Notify(title, body)
		return
	}
	script := filepath.Join(r.absFactory, "bin", "notify.sh")
	info, err := os.Stat(script)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return
	}
	cmd := exec.Command(script, title, body)
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	_ = cmd.Run()
}

func readFileString(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}
