package checks

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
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
	absFactory, err := filepath.Abs(factoryDir)
	if err != nil {
		absFactory = factoryDir
	}
	realFactory, err := filepath.EvalSymlinks(absFactory)
	if err != nil {
		realFactory = absFactory
	}
	return (&round.Folder{Dir: absFactory, RealDir: realFactory}).TelemetryEnabled()
}

// NewSpanID returns a random non-zero 16-character lowercase hexadecimal span ID.
func NewSpanID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	id := hex.EncodeToString(b[:])
	if id == "0000000000000000" {
		return "0000000000000001"
	}
	return id
}

// ItemOfWorktree resolves the item ID that owns worktreeTop by reading solely
// from board/events.jsonl (never board/STATUS.md). Returns "" when worktreeTop
// does not belong to an item worktree wt/<repo>/<name> of this factory.
func ItemOfWorktree(absFactory, realFactory, worktreeTop string) string {
	if worktreeTop == "" || absFactory == "" {
		return ""
	}
	if realFactory == "" {
		if r, err := filepath.EvalSymlinks(absFactory); err == nil {
			realFactory = r
		} else {
			realFactory = absFactory
		}
	}
	realTop, err := filepath.EvalSymlinks(worktreeTop)
	if err != nil {
		realTop = worktreeTop
	}
	rel, err := filepath.Rel(realFactory, realTop)
	if err != nil {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 3 || parts[0] != "wt" || parts[1] == "" || parts[2] == "" || strings.HasPrefix(parts[2], "_") {
		return ""
	}
	repo, name := parts[1], parts[2]
	wantPath := "wt/" + repo + "/" + name

	logPath := filepath.Join(absFactory, "board", "events.jsonl")
	info, err := os.Stat(logPath)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	snap, err := (&round.Folder{Dir: absFactory, RealDir: realFactory}).ReadLog()
	if err != nil || snap == nil || snap.State == nil {
		return ""
	}
	for _, it := range snap.State.Items {
		for _, wt := range it.Worktrees {
			if wt.Repo == repo && path.Clean(filepath.ToSlash(wt.Path)) == wantPath {
				return it.ID
			}
		}
	}
	return ""
}

type spoolSpanRecord struct {
	V      int            `json:"v"`
	Kind   string         `json:"kind"`
	Name   string         `json:"name"`
	Start  json.Number    `json:"start"`
	End    json.Number    `json:"end"`
	SpanID string         `json:"span_id"`
	Status string         `json:"status"`
	Item   string         `json:"item,omitempty"`
	Attrs  map[string]any `json:"attrs"`
}

// EmitSpan appends one spool record version 1 span line to
// <factoryDir>/state/telemetry/events.jsonl when telemetry is enabled.
// It is a complete no-op when disabled and never fails the caller on I/O errors.
func EmitSpan(factoryDir string, span Span, stderr io.Writer) {
	if !TelemetryEnabled(factoryDir) {
		return
	}
	absFactory, err := filepath.Abs(factoryDir)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	info, err := os.Stat(absFactory)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	if !info.IsDir() {
		warnTelemetry(stderr, fmt.Sprintf("%s is not a directory", absFactory))
		return
	}

	startUs := span.Start.UnixMicro()
	if startUs < 0 {
		startUs = 0
	}
	endUs := span.End.UnixMicro()
	if endUs < startUs {
		endUs = startUs
	}

	spanID := span.SpanID
	if spanID == "" {
		spanID = NewSpanID()
	}
	status := span.Status
	if status != "ok" && status != "error" {
		status = "error"
	}

	attrs := make(map[string]any, len(span.Attrs)+1)
	for k, v := range span.Attrs {
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		attrs[k] = v
	}
	if span.Item != "" {
		attrs["factory.item.id"] = span.Item
	}

	rec := spoolSpanRecord{
		V:      1,
		Kind:   "span",
		Name:   span.Name,
		Start:  formatMicros(startUs),
		End:    formatMicros(endUs),
		SpanID: spanID,
		Status: status,
		Item:   span.Item,
		Attrs:  attrs,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	line = append(line, '\n')

	telDir := filepath.Join(absFactory, "state", "telemetry")
	if err := os.MkdirAll(telDir, 0o755); err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	spoolPath := filepath.Join(telDir, "events.jsonl")
	f, err := os.OpenFile(spoolPath, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	_, writeErr := f.Write(line)
	closeErr := f.Close()
	if writeErr != nil {
		warnTelemetry(stderr, writeErr.Error())
		return
	}
	if closeErr != nil {
		warnTelemetry(stderr, closeErr.Error())
	}
}

func formatMicros(us int64) json.Number {
	return json.Number(fmt.Sprintf("%d.%06d", us/1e6, us%1e6))
}

func warnTelemetry(stderr io.Writer, detail string) {
	if stderr == nil {
		return
	}
	fmt.Fprintf(stderr, "factory telemetry: cannot write state/telemetry: %s\n", detail)
}
