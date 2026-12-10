package lock

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const recoverShellScript = `
_wl_keep=""
for _wl_n in $_WL_OTEL_NAMES; do
  if [ -n "${!_wl_n+set}" ]; then
    eval "_wl_kept_$_wl_n=\${$_wl_n}"
    _wl_keep="$_wl_keep $_wl_n"
  fi
done
if [ -f "$_WL_ROOT/factory.env" ]; then
  . "$_WL_ROOT/factory.env"
fi
for _wl_n in $_wl_keep; do
  eval "export $_wl_n=\"\$_wl_kept_$_wl_n\""
  unset "_wl_kept_$_wl_n"
done
unset _wl_keep _wl_n

ROOT=$_WL_ROOT
RES=$_WL_RES
LOCK_STATE=$_WL_LOCK_STATE
export LOCK_STATE
unset _WL_ROOT _WL_RES _WL_LOCK_STATE _WL_OTEL_NAMES

. "$ROOT/hooks/$RES.post.sh"
`

func (r *runner) runClear() int {
	if dirExists(r.lockPath) && r.holderRuns() {
		if r.holderPIDRuns() {
			owner, _ := r.readOwner()
			fmt.Fprintf(r.stderr, "with-lock: %s is held by a running process (%s): nothing to clear\n", r.opts.Resource, owner)
		} else {
			fmt.Fprintf(r.stderr, "with-lock: %s is held by process group %d of a holder that is gone: nothing to clear\n", r.opts.Resource, r.readGroup())
		}
		return 1
	}
	if !fileExists(r.dirtyPath) && !dirExists(r.lockPath) {
		fmt.Fprintf(r.stderr, "with-lock: %s is free: nothing to clear\n", r.opts.Resource)
		return 0
	}
	r.freeLock()
	r.appendIncident("cleared", fmt.Sprintf("from %s", r.absFactory))
	fmt.Fprintf(r.stderr, "with-lock: %s cleared: the lock is free. Nothing was run: its shared state is as it was left\n", r.opts.Resource)
	return 0
}

func (r *runner) runRecover() int {
	if !fileExists(r.dirtyPath) {
		fmt.Fprintf(r.stderr, "with-lock: %s is not dirty: nothing to recover\n", r.opts.Resource)
		return 1
	}
	if dirExists(r.lockPath) && r.holderRuns() {
		if r.holderPIDRuns() {
			owner, _ := r.readOwner()
			fmt.Fprintf(r.stderr, "with-lock: the holder of %s is still running (%s): wait for it\n", r.opts.Resource, owner)
		} else {
			fmt.Fprintf(r.stderr, "with-lock: the processes of the command of %s still run (process group %d): wait for them\n", r.opts.Resource, r.readGroup())
		}
		return 1
	}

	holderRoot := strings.TrimSpace(readFileString(filepath.Join(r.lockPath, "root")))
	holderPost := filepath.Join(holderRoot, "hooks", r.opts.Resource+".post.sh")
	if holderRoot == "" || !regularFileExists(holderPost) {
		shown := holderRoot
		if shown == "" {
			shown = "unknown"
		}
		fmt.Fprintf(r.stderr, "with-lock: there is no post hook to run for %s (factory: %s). Put its shared state back by hand, then use --clear\n", r.opts.Resource, shown)
		return 1
	}

	stateDir := filepath.Join(r.lockPath, "state")
	entries, err := os.ReadDir(stateDir)
	if err != nil || len(entries) == 0 {
		fmt.Fprintf(r.stderr, "with-lock: the hooks of %s saved nothing in LOCK_STATE, so the post hook cannot run again. Put its shared state back by hand, then use --clear\n", r.opts.Resource)
		return 1
	}

	cmd := exec.Command("bash", "-uo", "pipefail", "-c", recoverShellScript)
	cmd.Dir = r.cwd
	cmd.Stdout = r.stdout
	cmd.Stderr = r.stderr
	cmd.Env = recoverEnv(holderRoot, r.opts.Resource, stateDir)

	if err := cmd.Run(); err == nil {
		r.freeLock()
		r.appendIncident("recovered", fmt.Sprintf("the post hook of %s ran again", holderRoot))
		fmt.Fprintf(r.stderr, "with-lock: %s recovered: the post hook of %s ran again, and the lock is free\n", r.opts.Resource, holderRoot)
		return 0
	}

	r.appendIncident("recover-failed", fmt.Sprintf("the post hook of %s failed again", holderRoot))
	fmt.Fprintf(r.stderr, "with-lock: the post hook of %s failed again: it stays dirty\n", r.opts.Resource)
	return 1
}

func recoverEnv(holderRoot, res, stateDir string) []string {
	base := os.Environ()
	out := make([]string, 0, len(base)+4)
	for _, kv := range base {
		if strings.HasPrefix(kv, "_WL_") {
			continue
		}
		out = append(out, kv)
	}
	return append(out,
		"_WL_ROOT="+holderRoot,
		"_WL_RES="+res,
		"_WL_LOCK_STATE="+stateDir,
		"_WL_OTEL_NAMES="+strings.Join(round.OTelSettingNames(), " "),
	)
}
