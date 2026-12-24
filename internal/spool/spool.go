// Package spool writes OpenTelemetry spool record version 1 lines (spans and
// logs) to <factory>/state/telemetry/events.jsonl directly in-process.
package spool

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Span describes one spool record version 1 span to append to
// <factory>/state/telemetry/events.jsonl.
type Span struct {
	Name    string
	Start   time.Time
	End     time.Time
	SpanID  string            // empty: generated via NewSpanID()
	Status  string            // "ok" or "error" (defaults to "error")
	Item    string            // empty: omits item and factory.item.id
	Attrs   map[string]any    // empty string values omitted
	Content map[string]string // empty string values omitted; omitted from JSON if empty
}

// Log describes one spool record version 1 log record to append to
// <factory>/state/telemetry/events.jsonl.
type Log struct {
	EventName string            // written to attrs["event.name"]
	Time      time.Time         // epoch seconds, 6 decimals
	Body      string            // always serialized (may be "")
	Severity  string            // "INFO", "WARN", "ERROR" (defaults to "INFO")
	SpanID    string            // empty: omitted
	Item      string            // empty: omits item and factory.item.id
	Attrs     map[string]any    // empty string values omitted
	Content   map[string]string // empty string values omitted; omitted from JSON if empty
}

// TelemetryEnabled reports whether OpenTelemetry spool emission is enabled for
// factoryDir (environment wins over factory.env, even when empty). It does not
// require team.tsv to exist.
func TelemetryEnabled(factoryDir string) bool {
	absFactory, realFactory := resolveFactory(factoryDir)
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

// LaunchAgent resolves a caller without opening Core. A worker and a
// journal have different evidence: callers need both environment markers;
// journals already belong to a verified local round root.
func LaunchAgent(dir, address, marker string) string {
	if marker == "" {
		return ""
	}
	return registeredAgent(dir, address, marker)
}

func HolderAgent(dir, address string) string { return registeredAgent(dir, address, "") }

func registeredAgent(dir, address, marker string) string {
	if dir == "" || !round.AddressShaped(address) {
		return ""
	}
	f, err := round.Open(dir)
	if err != nil {
		return ""
	}
	r, err := f.Terminals()
	if err != nil || r == nil {
		return ""
	}
	rows, err := f.Team()
	if err != nil {
		return ""
	}
	name := ""
	for _, row := range rows {
		l := r.Members[row.Name]
		if l.Address == address && (marker == "" || marker == l.ID) && r.ReadyMember(row) {
			if name != "" {
				return ""
			}
			name = row.Name
		}
	}
	return name
}

type spanRecord struct {
	V       int               `json:"v"`
	Kind    string            `json:"kind"`
	Name    string            `json:"name"`
	Start   json.Number       `json:"start"`
	End     json.Number       `json:"end"`
	SpanID  string            `json:"span_id"`
	Status  string            `json:"status"`
	Item    string            `json:"item,omitempty"`
	Attrs   map[string]any    `json:"attrs"`
	Content map[string]string `json:"content,omitempty"`
}

type logRecord struct {
	V        int               `json:"v"`
	Kind     string            `json:"kind"`
	Time     json.Number       `json:"time"`
	Body     string            `json:"body"`
	Severity string            `json:"severity"`
	SpanID   string            `json:"span_id,omitempty"`
	Item     string            `json:"item,omitempty"`
	Attrs    map[string]any    `json:"attrs"`
	Content  map[string]string `json:"content,omitempty"`
}

// EmitSpan appends one spool record version 1 span line to
// <factoryDir>/state/telemetry/events.jsonl when telemetry is enabled.
// It is a complete no-op when disabled and never fails the caller on I/O errors.
func EmitSpan(factoryDir string, span Span, stderr io.Writer) {
	if !recording(factoryDir, stderr) {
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

	attrs := cleanAttrs(span.Attrs, span.Item, "")
	content := cleanContent(span.Content)

	rec := spanRecord{
		V:       1,
		Kind:    "span",
		Name:    span.Name,
		Start:   formatMicros(startUs),
		End:     formatMicros(endUs),
		SpanID:  spanID,
		Status:  status,
		Item:    span.Item,
		Attrs:   attrs,
		Content: content,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	appendLine(factoryDir, append(line, '\n'), stderr)
}

// EmitLog appends one spool record version 1 log line to
// <factoryDir>/state/telemetry/events.jsonl when telemetry is enabled.
// It is a complete no-op when disabled and never fails the caller on I/O errors.
func EmitLog(factoryDir string, log Log, stderr io.Writer) {
	if !recording(factoryDir, stderr) {
		return
	}

	timeUs := log.Time.UnixMicro()
	if timeUs < 0 {
		timeUs = 0
	}

	severity := normalizeSeverity(log.Severity)
	attrs := cleanAttrs(log.Attrs, log.Item, log.EventName)
	content := cleanContent(log.Content)

	rec := logRecord{
		V:        1,
		Kind:     "log",
		Time:     formatMicros(timeUs),
		Body:     log.Body,
		Severity: severity,
		SpanID:   log.SpanID,
		Item:     log.Item,
		Attrs:    attrs,
		Content:  content,
	}
	line, err := json.Marshal(rec)
	if err != nil {
		warnTelemetry(stderr, err.Error())
		return
	}
	appendLine(factoryDir, append(line, '\n'), stderr)
}

// recording reports whether a line is to be written for factoryDir.
//
// A factory path that names a file, or lies below one, is no round: it has no
// record that could hold this command back, and no line can be written under
// it. The caller is told so when its own environment has telemetry on, with or
// without a launch ID. That permits nothing: no line is written and nothing is
// sent. A folder is judged by its records as they are, damaged ones included.
func recording(factoryDir string, stderr io.Writer) bool {
	absFactory, realFactory := resolveFactory(factoryDir)
	folder := &round.Folder{Dir: absFactory, RealDir: realFactory}
	// Only the path of the factory itself counts here, not one under it.
	info, err := os.Stat(absFactory)
	below := errors.Is(err, syscall.ENOTDIR)
	if !below && (err != nil || info.IsDir()) {
		return folder.TelemetryEnabled()
	}
	if folder.TelemetrySettings(withoutLaunchID, false).Enabled() {
		warnTelemetry(stderr, fmt.Sprintf("%s is not a directory", absFactory))
	}
	return false
}

// withoutLaunchID is the environment of this process without its launch ID.
func withoutLaunchID(name string) (string, bool) {
	if name == round.LaunchEnv {
		return "", false
	}
	return os.LookupEnv(name)
}

func appendLine(factoryDir string, line []byte, stderr io.Writer) {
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

func resolveFactory(factoryDir string) (absFactory, realFactory string) {
	absFactory, err := filepath.Abs(factoryDir)
	if err != nil {
		absFactory = factoryDir
	}
	realFactory, err = filepath.EvalSymlinks(absFactory)
	if err != nil {
		realFactory = absFactory
	}
	return absFactory, realFactory
}

func cleanAttrs(in map[string]any, item, eventName string) map[string]any {
	attrs := make(map[string]any, len(in)+2)
	for k, v := range in {
		if s, ok := v.(string); ok && s == "" {
			continue
		}
		attrs[k] = v
	}
	if eventName != "" {
		attrs["event.name"] = eventName
	}
	if item != "" {
		attrs["factory.item.id"] = item
	}
	return attrs
}

func cleanContent(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		if v == "" {
			continue
		}
		out[k] = v
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func normalizeSeverity(sev string) string {
	switch sev {
	case "TRACE", "DEBUG", "INFO", "WARN", "WARNING", "ERROR", "FATAL":
		return sev
	default:
		return "INFO"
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
