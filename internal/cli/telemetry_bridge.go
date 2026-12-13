package cli

import (
	"context"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
)

func init() {
	sessions.RegisterPhaseResolver(lifecycle.PhaseResolver)
	sessions.RegisterResponseMetricsHook(func(
		ctx context.Context,
		pass *telemetry.ExportContext,
		records []telemetry.Record,
		endedClaude *sessions.ClaudeCostSnapshot,
	) (bool, error) {
		var snap *lifecycle.ClaudeCostSnapshot
		if endedClaude != nil {
			snap = &lifecycle.ClaudeCostSnapshot{
				Agent:    endedClaude.Agent,
				Item:     endedClaude.Item,
				Mixed:    endedClaude.Mixed,
				WhenNano: endedClaude.WhenNano,
				Amount:   endedClaude.Amount,
			}
		}
		return lifecycle.EmitResponseMetrics(ctx, pass, records, snap)
	})
}
