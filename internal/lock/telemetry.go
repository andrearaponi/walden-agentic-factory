package lock

import (
	"math"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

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
		if r.paneID != "" {
			if agent := spool.PaneAgent(r.absFactory, r.paneID); agent != "" {
				attrs["agent.name"] = agent
			}
		}
		// R7.AC3 / finding 0.9: guard holder attribution on non-empty holderRoot
		// so unsigned or pre-journal locks never emit lock.holder.other_factory=true.
		if r.contended && r.holderRoot != "" {
			realHolder := resolveRealPath(r.holderRoot)
			if realHolder != r.realFactory {
				attrs["lock.holder.other_factory"] = true
			} else {
				if r.holderPane != "" {
					if ha := spool.PaneAgent(r.absFactory, r.holderPane); ha != "" {
						attrs["lock.holder.agent"] = ha
					}
				}
				if r.holderHead != "" {
					if hi := spool.ItemOfWorktree(r.absFactory, r.realFactory, r.holderHead); hi != "" {
						attrs["lock.holder.item"] = hi
					}
				}
			}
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
