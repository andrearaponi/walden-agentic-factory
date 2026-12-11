// Package lifecycle implements stage-4 factory lifecycle telemetry: exact-time
// event-log folding (board/events.jsonl), in-process live machine status
// sampling (internal/status), response metric helpers, and the reusable
// telemetry daemon loop.
package lifecycle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const (
	lifecycleFile = "lifecycle.json"
	lifecycleLock = "lifecycle.lock"
	sampleLock    = "sample.lock"
)

// MetricUnits maps each R3 factory gauge name to its OpenTelemetry unit.
var MetricUnits = map[string]string{
	"factory.items":                  "{item}",
	"factory.agents":                 "{agent}",
	"factory.questions.blocking":     "{question}",
	"factory.questions.non_blocking": "{question}",
	"factory.lock.held_seconds":      "s",
	"factory.disk.free_gb":           "GBy",
	"factory.disk.min_free_gb":       "GBy",
	"factory.attention.count":        "{line}",
}

var knownPhases = []string{
	"queued",
	"preparation",
	"reproduction",
	"spec",
	"round 0",
	"implementation",
	"review",
	"delta",
	"ready",
	"integrated",
	"delivered",
	"merged",
	"done",
	"dropped",
}

var phaseStripReplacer = strings.NewReplacer("*", "", "`", "", "_", "")

// NormalizePhase normalizes a phase string (stripping *, `, _, collapsing
// whitespace, lowercasing, matching known prefixes, and turning spaces into _)
// or returns "other" for unrecognized phases.
func NormalizePhase(raw string) string {
	cleaned := phaseStripReplacer.Replace(raw)
	text := strings.ToLower(strings.Join(strings.Fields(cleaned), " "))
	for _, p := range knownPhases {
		if strings.HasPrefix(text, p) {
			return strings.ReplaceAll(p, " ", "_")
		}
	}
	return "other"
}

// formatSec6 formats Unix nanoseconds as whole seconds plus 6 microsecond digits
// using exact integer arithmetic (avoiding float64 rounding on 16-digit timestamps).
func formatSec6(enterNano uint64) string {
	sec := enterNano / 1_000_000_000
	usec := (enterNano % 1_000_000_000) / 1_000
	return fmt.Sprintf("%d.%06d", sec, usec)
}

// PhaseSpanID returns the deterministic 16-hex span identifier for an item.phase span.
func PhaseSpanID(roundID, item string, enterNano uint64, phase string) string {
	return telemetry.SHA("item.phase\x00"+roundID+"\x00"+item+"\x00"+formatSec6(enterNano)+"\x00"+phase, 16)
}

// GaugeKey identifies a live-sample gauge series as [metricName, attrsMap] in lifecycle.json.
type GaugeKey struct {
	Metric string
	Attrs  map[string]string
}

// MarshalJSON encodes GaugeKey as the 2-element JSON array [metric, attrs].
func (g GaugeKey) MarshalJSON() ([]byte, error) {
	attrs := g.Attrs
	if attrs == nil {
		attrs = map[string]string{}
	}
	return telemetry.MarshalJSONNoEscape([2]any{g.Metric, attrs})
}

// UnmarshalJSON strictly decodes [nonEmptyMetricName, nonNullStringMap].
func (g *GaugeKey) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw []json.RawMessage
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return errors.New("trailing data in gauge key")
	}
	if len(raw) != 2 {
		return errors.New("gauge key must have 2 elements")
	}
	var metric string
	if err := json.Unmarshal(raw[0], &metric); err != nil || metric == "" {
		return errors.New("gauge key metric must be non-empty string")
	}
	var rawMap map[string]*string
	if err := json.Unmarshal(raw[1], &rawMap); err != nil || rawMap == nil {
		return errors.New("gauge key attrs must be string map")
	}
	attrs := make(map[string]string, len(rawMap))
	for k, v := range rawMap {
		if v == nil {
			return errors.New("gauge key attr value must not be null")
		}
		attrs[k] = *v
	}
	*g = GaugeKey{Metric: metric, Attrs: attrs}
	return nil
}

// CanonicalString returns a deterministic comparable key for g.
func (g GaugeKey) CanonicalString() string {
	b, _ := g.MarshalJSON()
	return string(b)
}

// LifecycleState is the strict 4-key schema persisted in state/telemetry/lifecycle.json.
type LifecycleState struct {
	Version    int        `json:"version"`
	LastSeq    int64      `json:"last_seq"`
	LivePoints []GaugeKey `json:"live_points"`
	Attention  []string   `json:"attention"`
}

// NewLifecycleState returns an initialized empty LifecycleState (version 1).
func NewLifecycleState() *LifecycleState {
	return &LifecycleState{
		Version:    1,
		LastSeq:    0,
		LivePoints: []GaugeKey{},
		Attention:  []string{},
	}
}

func isJSONIntLiteral(s string) bool {
	if s == "" || strings.ContainsAny(s, ".eE") {
		return false
	}
	return true
}

func decodeLifecycle(raw []byte) (*LifecycleState, bool) {
	type rawLifecycle struct {
		Version    *json.Number       `json:"version"`
		LastSeq    *json.Number       `json:"last_seq"`
		LivePoints *[]json.RawMessage `json:"live_points"`
		Attention  *[]*string         `json:"attention"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	dec.DisallowUnknownFields()
	var parsed rawLifecycle
	if err := dec.Decode(&parsed); err != nil {
		return nil, false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	if parsed.Version == nil || parsed.LastSeq == nil || parsed.LivePoints == nil || parsed.Attention == nil {
		return nil, false
	}
	if !isJSONIntLiteral(string(*parsed.Version)) || string(*parsed.Version) != "1" {
		return nil, false
	}
	if !isJSONIntLiteral(string(*parsed.LastSeq)) {
		return nil, false
	}
	lastSeq, err := strconv.ParseInt(string(*parsed.LastSeq), 10, 64)
	if err != nil || lastSeq < 0 {
		return nil, false
	}
	live := make([]GaugeKey, 0, len(*parsed.LivePoints))
	for _, elem := range *parsed.LivePoints {
		var gk GaugeKey
		if err := json.Unmarshal(elem, &gk); err != nil {
			return nil, false
		}
		live = append(live, gk)
	}
	att := make([]string, 0, len(*parsed.Attention))
	for _, elem := range *parsed.Attention {
		if elem == nil {
			return nil, false
		}
		att = append(att, *elem)
	}
	return &LifecycleState{
		Version:    1,
		LastSeq:    lastSeq,
		LivePoints: live,
		Attention:  att,
	}, true
}

func acquireFlock(stateDir, name string) (*os.File, error) {
	if err := telemetry.EnsureState(stateDir); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(stateDir, name), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			_ = f.Close()
			return nil, err
		}
		return f, nil
	}
}

func releaseFlock(f *os.File) {
	if f == nil {
		return
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	_ = f.Close()
}

// LockSample acquires an exclusive flock on state/telemetry/sample.lock to
// serialize concurrent RunSample calls without blocking EventSource.
func LockSample(stateDir string) (*os.File, error) {
	return acquireFlock(stateDir, sampleLock)
}

func loadLifecycleUnlocked(stateDir string, setAside bool) (*LifecycleState, error) {
	path := filepath.Join(stateDir, lifecycleFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewLifecycleState(), nil
	}
	if err != nil {
		return nil, err
	}
	st, ok := decodeLifecycle(raw)
	if !ok {
		if setAside {
			if err := os.Rename(path, path+".bad"); err != nil {
				return nil, err
			}
		}
		return NewLifecycleState(), nil
	}
	return st, nil
}

// LoadLifecycle reads state/telemetry/lifecycle.json under the short-lived
// state/telemetry/lifecycle.lock. When setAside is true, invalid or corrupt
// files are renamed to lifecycle.json.bad and an empty state is returned.
func LoadLifecycle(stateDir string, setAside bool) (*LifecycleState, error) {
	if !setAside {
		return loadLifecycleUnlocked(stateDir, false)
	}
	lk, err := acquireFlock(stateDir, lifecycleLock)
	if err != nil {
		return nil, err
	}
	defer releaseFlock(lk)
	return loadLifecycleUnlocked(stateDir, true)
}

// UpdateLifecycle acquires the short-lived state/telemetry/lifecycle.lock,
// re-loads the current lifecycle.json, applies mutate to update only the
// caller's owned fields, and atomically writes lifecycle.json via WriteWhole.
func UpdateLifecycle(stateDir string, mutate func(*LifecycleState)) error {
	lk, err := acquireFlock(stateDir, lifecycleLock)
	if err != nil {
		return err
	}
	defer releaseFlock(lk)

	st, err := loadLifecycleUnlocked(stateDir, true)
	if err != nil {
		return err
	}
	mutate(st)
	st.Version = 1
	if st.LivePoints == nil {
		st.LivePoints = []GaugeKey{}
	}
	if st.Attention == nil {
		st.Attention = []string{}
	}
	data, err := telemetry.MarshalJSONNoEscape(st)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return telemetry.WriteWhole(stateDir, lifecycleFile, data)
}
