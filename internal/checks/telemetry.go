package checks

import (
	"io"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

// Span describes one spool record version 1 span to append to state/telemetry/events.jsonl.
type Span struct {
	Name   string
	Start  time.Time
	End    time.Time
	SpanID string         // empty: generated via NewSpanID()
	Status string         // "ok" or "error"
	Item   string         // empty: round-level span (omits item and factory.item.id)
	Attrs  map[string]any // optional attributes; empty string values are omitted
}

// TelemetryEnabled reports whether OpenTelemetry spool emission is enabled for
// factoryDir (environment wins over factory.env, even when empty).
func TelemetryEnabled(factoryDir string) bool {
	return spool.TelemetryEnabled(factoryDir)
}

// NewSpanID returns a random non-zero 16-character lowercase hexadecimal span ID.
func NewSpanID() string {
	return spool.NewSpanID()
}

// ItemOfWorktree resolves the item ID that owns worktreeTop by reading solely
// from board/events.jsonl (never board/STATUS.md). Returns "" when worktreeTop
// does not belong to an item worktree wt/<repo>/<name> of this factory.
func ItemOfWorktree(absFactory, realFactory, worktreeTop string) string {
	return spool.ItemOfWorktree(absFactory, realFactory, worktreeTop)
}

// EmitSpan appends one spool record version 1 span line to
// <factoryDir>/state/telemetry/events.jsonl when telemetry is enabled.
// It is a complete no-op when disabled and never fails the caller on I/O errors.
func EmitSpan(factoryDir string, span Span, stderr io.Writer) {
	spool.EmitSpan(factoryDir, spool.Span{
		Name:   span.Name,
		Start:  span.Start,
		End:    span.End,
		SpanID: span.SpanID,
		Status: span.Status,
		Item:   span.Item,
		Attrs:  span.Attrs,
	}, stderr)
}
