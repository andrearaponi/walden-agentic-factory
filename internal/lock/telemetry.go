package lock

import (
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

// Snapshot the first holder while contended. Do not resolve its address
// after release, when the original launch or board mapping may be gone.
func (r *runner) observeHolder() {
	info, err := os.Stat(r.lockPath)
	if err != nil {
		return
	}
	root := readFirstLine(filepath.Join(r.lockPath, "root"))
	if root == "" {
		return
	}
	if resolveRealPath(root) != r.realFactory {
		r.otherFactory = true
		return
	}
	addr := readFirstLine(filepath.Join(r.lockPath, "pane"))
	head := readFirstLine(filepath.Join(r.lockPath, "head"))
	again, err := os.Stat(r.lockPath)
	if err != nil || !os.SameFile(info, again) {
		return
	}
	r.holderAgent = spool.HolderAgent(r.absFactory, addr)
	if head != "" {
		r.holderItem = spool.ItemOfWorktree(r.absFactory, r.realFactory, head)
	}
}

func (r *runner) emitRunSpan(exitCode int) {
	r.emitOnce.Do(func() {
		if !r.telOn {
			return
		}
		// R7.AC9: mask signals atomically before final span emission so a
		// signal arriving mid-emit never causes a second span or alters exitCode.
		r.ignoreSignals()
		if r.opts.BeforeEmit != nil {
			r.opts.BeforeEmit()
		}

		end := r.now()
		if end.Before(r.t0) {
			end = r.t0
		}

		status := "error"
		if exitCode == 0 {
			status = "ok"
		}

		var waitMS int64
		var holdMS int64
		if r.acquired {
			t1 := r.t1
			if t1.Before(r.t0) {
				t1 = r.t0
			}
			if end.Before(t1) {
				end = t1
			}
			waitMS = int64(math.Round(t1.Sub(r.t0).Seconds() * 1000))
			holdMS = int64(math.Round(end.Sub(t1).Seconds() * 1000))
		} else {
			waitMS = int64(math.Round(end.Sub(r.t0).Seconds() * 1000))
		}

		outcome := r.lockOutcome(exitCode)
		item := spool.ItemOfWorktree(r.absFactory, r.realFactory, r.worktree)

		attrs := map[string]any{
			"lock.resource":  r.opts.Resource,
			"exit_code":      exitCode,
			"wait_ms":        waitMS,
			"lock.contended": r.contended,
			"lock.outcome":   outcome,
			"timed_out":      r.timedOut,
			"dirty":          fileExists(r.dirtyPath),
		}
		if r.acquired {
			attrs["hold_ms"] = holdMS
		}
		if r.worktree != "" {
			attrs["worktree"] = r.worktree
			if r.commitSHA != "" {
				attrs["commit_sha"] = r.commitSHA
			}
		}
		if r.agent != "" {
			attrs["agent.name"] = r.agent
			attrs["agent.pane"] = r.address
		}
		if r.otherFactory {
			attrs["lock.holder.other_factory"] = true
		}
		if r.holderAgent != "" {
			attrs["lock.holder.agent"] = r.holderAgent
		}
		if r.holderItem != "" {
			attrs["lock.holder.item"] = r.holderItem
		}

		var content map[string]string
		if cmdLine := strings.Join(r.opts.Command, " "); cmdLine != "" {
			content = map[string]string{"command": cmdLine}
		}

		spool.EmitSpan(r.absFactory, spool.Span{
			Name:    "lock.run",
			Start:   r.t0,
			End:     end,
			SpanID:  r.spanID,
			Status:  status,
			Item:    item,
			Attrs:   attrs,
			Content: content,
		}, r.stderr)
	})
}

func (r *runner) lockOutcome(exitCode int) string {
	switch {
	case r.timedOut:
		return "run_timeout"
	case r.interrupted:
		return "interrupted"
	case !r.acquired && exitCode == 75:
		return "wait_timeout"
	case !r.acquired && exitCode == 76:
		return "dirty"
	case exitCode == 0:
		return "completed"
	default:
		return "failed"
	}
}

func (r *runner) emitIncidentLog(kind, detail string) {
	if !r.telOn {
		return
	}
	severity := "INFO"
	switch kind {
	case "dirty", "timed-out", "recover-failed":
		severity = "WARN"
	}

	var spanID, item string
	if r.opts.Mode == ModeRun {
		spanID = r.spanID
		item = spool.ItemOfWorktree(r.absFactory, r.realFactory, r.worktree)
	}

	attrs := map[string]any{
		"lock.resource": r.opts.Resource,
		"lock.incident": kind,
	}
	var content map[string]string
	if detail != "" {
		content = map[string]string{"lock.incident.detail": detail}
	}

	spool.EmitLog(r.absFactory, spool.Log{
		EventName: "lock.incident",
		Time:      r.now(),
		Body:      "",
		Severity:  severity,
		SpanID:    spanID,
		Item:      item,
		Attrs:     attrs,
		Content:   content,
	}, r.stderr)
}

func resolveRealPath(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return real
	}
	return abs
}
