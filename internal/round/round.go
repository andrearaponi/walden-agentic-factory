// Package round is the shared read-only reader for a factory folder:
// it validates team.tsv, reads and folds board/events.jsonl in one pass
// without taking any lock, parses factory.env, team.tsv, state/panes.tsv,
// and lock directories, and provides phase, item, question, and event helpers.
package round

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// Folder is a validated factory folder on disk.
type Folder struct {
	Dir     string // filepath.Abs of target folder
	RealDir string // filepath.EvalSymlinks(Dir), or Dir on fallback
}

// Snapshot is one read-only fold of board/events.jsonl together with any
// problems found while reading it.
type Snapshot struct {
	Events []board.Event
	State  *board.State
	Report eventlog.Report
}

// TeamMember is one non-comment row of team.tsv.
type TeamMember struct {
	Name    string
	Role    string
	Kind    string   // third column when present (used by factory-close)
	Columns []string // all trimmed TAB-separated columns
}

// Open validates that dir is a factory folder containing a regular team.tsv file.
func Open(dir string) (*Folder, error) {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve factory folder %q: %w", dir, err)
	}
	teamPath := filepath.Join(absDir, "team.tsv")
	info, err := os.Stat(teamPath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a factory folder: it has no team.tsv", absDir)
	}
	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		realDir = absDir
	}
	return &Folder{Dir: absDir, RealDir: realDir}, nil
}

// ReadLog reads and folds board/events.jsonl without taking state/events.lock.
// A missing or empty file returns an empty open State with no error.
// Corrupt lines and trailing cut bytes are recorded in Snapshot.Report while
// all valid events continue to be folded.
func (f *Folder) ReadLog() (*Snapshot, error) {
	logPath := filepath.Join(f.Dir, "board", "events.jsonl")
	content, err := os.ReadFile(logPath)
	if errors.Is(err, fs.ErrNotExist) {
		state, foldErr := board.Fold(nil)
		if foldErr != nil {
			return nil, foldErr
		}
		return &Snapshot{
			Events: []board.Event{},
			State:  state,
			Report: eventlog.Report{},
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cannot read board/events.jsonl: %w", err)
	}
	if len(content) == 0 {
		state, foldErr := board.Fold(nil)
		if foldErr != nil {
			return nil, foldErr
		}
		return &Snapshot{
			Events: []board.Event{},
			State:  state,
			Report: eventlog.Report{},
		}, nil
	}

	lines, cut := splitLinesBytes(content)
	state, foldErr := board.Fold(nil)
	if foldErr != nil {
		return nil, foldErr
	}
	report := eventlog.Report{Events: len(lines), Cut: cut}
	events := make([]board.Event, 0, len(lines))
	for i, line := range lines {
		e, decErr := board.DecodeLine(line)
		if decErr == nil {
			state.LastSeq = int64(i)
			decErr = board.Apply(state, e)
		}
		if decErr != nil {
			report.Problems = append(report.Problems, eventlog.Problem{Line: i + 1, Err: decErr})
			continue
		}
		report.LastSeq = e.Seq
		events = append(events, e)
	}
	state.LastSeq = report.LastSeq
	return &Snapshot{
		Events: events,
		State:  state,
		Report: report,
	}, nil
}

func splitLinesBytes(content []byte) (lines [][]byte, cut int) {
	for {
		end := bytes.IndexByte(content, '\n')
		if end < 0 {
			return lines, len(content)
		}
		lines = append(lines, content[:end])
		content = content[end+1:]
	}
}

// RequireClean returns nil when the log has no invalid complete lines
// (skipping any trailing cut line). Otherwise it returns an error naming the
// first problem line and factory log verify.
func (s *Snapshot) RequireClean() error {
	if s == nil || len(s.Report.Problems) == 0 {
		return nil
	}
	first := s.Report.Problems[0]
	return fmt.Errorf("board/events.jsonl: line %d: %v (run factory log verify)", first.Line, first.Err)
}

// Setting returns the value of key from the last matching KEY= line in
// factory.env using event-log unquoting with no $VAR expansion.
func (f *Folder) Setting(key string) string {
	content, err := os.ReadFile(filepath.Join(f.Dir, "factory.env"))
	if err != nil {
		return ""
	}
	value := ""
	prefix := key + "="
	for _, line := range strings.Split(string(content), "\n") {
		if rest, found := strings.CutPrefix(strings.TrimLeft(line, " \t"), prefix); found {
			value = unquote(rest)
		}
	}
	return value
}

func unquote(value string) string {
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		inside, _, closed := strings.Cut(value[1:], value[:1])
		if !closed {
			return ""
		}
		return inside
	}
	if end := strings.IndexAny(value, " \t\r#"); end >= 0 {
		return value[:end]
	}
	return value
}

// OTelSettingNames returns a fresh slice of the 8 OpenTelemetry setting names
// whose process-environment values take precedence over factory.env.
func OTelSettingNames() []string {
	return []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_SERVICE_NAME",
		"OTEL_RESOURCE_ATTRIBUTES",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
	}
}

// TelemetrySetting returns a telemetry setting: the process environment wins
// whenever key is set (even if empty), falling back to factory.env.
func (f *Folder) TelemetrySetting(key string) string {
	if val, ok := os.LookupEnv(key); ok {
		return val
	}
	return f.Setting(key)
}

// TelemetryEnabled reports whether OpenTelemetry export is enabled for this folder.
func (f *Folder) TelemetryEnabled() bool {
	if strings.EqualFold(strings.TrimSpace(f.TelemetrySetting("OTEL_SDK_DISABLED")), "true") {
		return false
	}
	return strings.TrimSpace(f.TelemetrySetting("OTEL_EXPORTER_OTLP_ENDPOINT")) != ""
}

// Round returns the round name: last ROUND= in factory.env, else state.Round
// from log.opened, else the base name of the factory folder.
func (f *Folder) Round(state *board.State) string {
	if r := f.Setting("ROUND"); r != "" {
		return r
	}
	if state != nil && state.Round != "" {
		return state.Round
	}
	return filepath.Base(f.Dir)
}

// LockDir resolves the machine-wide lock directory: LOCK_DIR from factory.env
// (expanding a leading ~ to $HOME), else $XDG_STATE_HOME/agentic-factory/locks,
// else $HOME/.local/state/agentic-factory/locks.
func (f *Folder) LockDir() string {
	if dir := f.Setting("LOCK_DIR"); dir != "" {
		return expandTilde(dir)
	}
	if xdg := os.Getenv("XDG_STATE_HOME"); xdg != "" {
		return filepath.Join(xdg, "agentic-factory", "locks")
	}
	return filepath.Join(os.Getenv("HOME"), ".local", "state", "agentic-factory", "locks")
}

func expandTilde(p string) string {
	home := os.Getenv("HOME")
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// Team reads non-comment, non-empty rows of team.tsv with at least two
// TAB-separated columns (name and role).
func (f *Folder) Team() ([]TeamMember, error) {
	content, err := os.ReadFile(filepath.Join(f.Dir, "team.tsv"))
	if err != nil {
		return nil, err
	}
	members := make([]TeamMember, 0)
	for _, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 {
			continue
		}
		cols := make([]string, len(parts))
		for i, p := range parts {
			cols[i] = strings.TrimSpace(p)
		}
		if cols[0] == "" {
			continue
		}
		kind := ""
		if len(cols) >= 3 {
			kind = cols[2]
		}
		members = append(members, TeamMember{
			Name:    cols[0],
			Role:    cols[1],
			Kind:    kind,
			Columns: cols,
		})
	}
	return members, nil
}

// Panes reads recorded agent -> pane_id mappings from state/panes.tsv.
// A missing file returns an empty map with no error.
func (f *Folder) Panes() (map[string]string, error) {
	content, err := os.ReadFile(filepath.Join(f.Dir, "state", "panes.tsv"))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	panes := make(map[string]string)
	for _, raw := range strings.Split(string(content), "\n") {
		line := strings.TrimSuffix(raw, "\r")
		if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 || parts[0] == "" {
			continue
		}
		panes[parts[0]] = parts[1]
	}
	return panes, nil
}
