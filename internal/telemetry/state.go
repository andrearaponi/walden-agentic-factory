package telemetry

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// MaxDispatches is the maximum number of dispatches retained in TreeState.
const MaxDispatches = 1024

var tmpCounter atomic.Uint64

// StateError represents a filesystem failure under state/telemetry/ formatted
// with only the underlying errno so local paths never leak to stderr or last.json.
type StateError struct {
	Detail string
	Err    error
}

func (e *StateError) Error() string { return e.Detail }
func (e *StateError) Unwrap() error { return e.Err }

func wrapStateError(err error) error {
	if err == nil {
		return nil
	}
	var se *StateError
	if errors.As(err, &se) {
		return err
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return &StateError{
			Detail: fmt.Sprintf("cannot write state/telemetry: %s", strings.ToLower(errno.Error())),
			Err:    err,
		}
	}
	return &StateError{
		Detail: "cannot write state/telemetry: error",
		Err:    err,
	}
}

// Cursors is the schema of state/telemetry/cursors.json.
type Cursors struct {
	Version int                     `json:"version"`
	Sources map[string]SourceCursor `json:"sources"`
	Series  map[string]uint64       `json:"series"`
	Tree    TreeState               `json:"tree"`
}

// SourceCursor tracks byte offset, generation, and optional session reader state.
type SourceCursor struct {
	Offset     int64           `json:"offset"`
	Generation int             `json:"generation"`
	Session    json.RawMessage `json:"session,omitempty"`
}

// TreeState tracks trace root extents, pending finalization, and cross-session dispatches.
type TreeState struct {
	Final      bool                 `json:"final"`
	RootsSent  bool                 `json:"roots_sent"`
	Extents    map[string][2]uint64 `json:"extents"`
	Round      *[2]uint64           `json:"round"`
	Dispatches []Dispatch           `json:"dispatches"`
}

// Dispatch records one prompt dispatch span for cross-session linking.
// It marshals and unmarshals as the 6-element heterogeneous JSON array
// [agent, digest, startNano, endNano, traceID, spanID], where Digest == ""
// encodes as JSON null.
type Dispatch struct {
	Agent     string
	Digest    string
	StartNano uint64
	EndNano   uint64
	TraceID   string
	SpanID    string
}

// MarshalJSON encodes Dispatch as [agent, digest|null, startNano, endNano, traceID, spanID].
func (d Dispatch) MarshalJSON() ([]byte, error) {
	var digest any
	if d.Digest != "" {
		digest = d.Digest
	}
	arr := [6]any{d.Agent, digest, d.StartNano, d.EndNano, d.TraceID, d.SpanID}
	return MarshalJSONNoEscape(arr)
}

// UnmarshalJSON decodes a 6-element heterogeneous JSON array into Dispatch.
func (d *Dispatch) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw []any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if len(raw) != 6 {
		return errors.New("dispatch must have 6 elements")
	}
	agent, ok := raw[0].(string)
	if !ok {
		return errors.New("dispatch agent must be string")
	}
	var digest string
	if raw[1] != nil {
		s, ok := raw[1].(string)
		if !ok || !ValidHex16(s) {
			return errors.New("dispatch digest must be null or 16-hex")
		}
		digest = s
	}
	start, ok1 := parseNonNegUint64(raw[2])
	end, ok2 := parseNonNegUint64(raw[3])
	if !ok1 || !ok2 {
		return errors.New("dispatch timestamps must be non-negative integers")
	}
	traceID, ok3 := raw[4].(string)
	spanID, ok4 := raw[5].(string)
	if !ok3 || !ok4 || !ValidHex32(traceID) || !ValidHex16(spanID) {
		return errors.New("dispatch trace/span ids invalid")
	}
	*d = Dispatch{
		Agent:     agent,
		Digest:    digest,
		StartNano: start,
		EndNano:   end,
		TraceID:   traceID,
		SpanID:    spanID,
	}
	return nil
}

// NewTree returns an initialized empty TreeState with non-nil Extents and Dispatches.
func NewTree() TreeState {
	return TreeState{
		Extents:    map[string][2]uint64{},
		Round:      nil,
		Dispatches: []Dispatch{},
	}
}

// NewCursors returns a fresh empty Cursors structure (version 1).
func NewCursors() *Cursors {
	return &Cursors{
		Version: 1,
		Sources: map[string]SourceCursor{},
		Series:  map[string]uint64{},
		Tree:    NewTree(),
	}
}

// LastExport holds the contents of state/telemetry/last.json.
type LastExport struct {
	Time   float64 `json:"time"`
	OK     bool    `json:"ok"`
	Detail string  `json:"detail"`
}

// SpoolLine is one complete newline-terminated line read from events.jsonl.
type SpoolLine struct {
	Offset int64
	Raw    []byte
}

// EnsureState creates <factory>/state/telemetry if missing.
func EnsureState(stateDir string) error {
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return wrapStateError(err)
	}
	return nil
}

// WriteWhole atomically replaces <stateDir>/<name> via unique temp + Sync + Rename.
func WriteWhole(stateDir, name string, data []byte) error {
	dst := filepath.Join(stateDir, name)
	seq := tmpCounter.Add(1)
	tmp := fmt.Sprintf("%s.tmp.%d.%d", dst, os.Getpid(), seq)

	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return wrapStateError(err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return wrapStateError(err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return wrapStateError(err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return wrapStateError(err)
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return wrapStateError(err)
	}
	return nil
}

func parseNonNegUint64(v any) (uint64, bool) {
	num, ok := v.(json.Number)
	if !ok || !isJSONIntLiteral(num) {
		return 0, false
	}
	u, err := strconv.ParseUint(string(num), 10, 64)
	if err != nil {
		return 0, false
	}
	return u, true
}

func parseNonNegInt64(v any) (int64, bool) {
	num, ok := v.(json.Number)
	if !ok || !isJSONIntLiteral(num) {
		return 0, false
	}
	n, err := strconv.ParseInt(string(num), 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

func parseExtent(v any) ([2]uint64, bool) {
	list, ok := v.([]any)
	if !ok || len(list) != 2 {
		return [2]uint64{}, false
	}
	a, ok1 := parseNonNegUint64(list[0])
	b, ok2 := parseNonNegUint64(list[1])
	if !ok1 || !ok2 {
		return [2]uint64{}, false
	}
	return [2]uint64{a, b}, true
}

func parseTreeRaw(raw json.RawMessage) (TreeState, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var obj map[string]any
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return TreeState{}, false
	}
	if len(obj) != 5 {
		return TreeState{}, false
	}
	finalVal, ok1 := obj["final"].(bool)
	rootsSent, ok2 := obj["roots_sent"].(bool)
	rawExtents, ok3 := obj["extents"].(map[string]any)
	rawRound, hasRound := obj["round"]
	rawDispatches, ok4 := obj["dispatches"].([]any)
	if !ok1 || !ok2 || !ok3 || !hasRound || !ok4 {
		return TreeState{}, false
	}

	extents := make(map[string][2]uint64, len(rawExtents))
	for k, v := range rawExtents {
		ext, ok := parseExtent(v)
		if !ok {
			return TreeState{}, false
		}
		extents[k] = ext
	}

	var roundExt *[2]uint64
	if rawRound != nil {
		ext, ok := parseExtent(rawRound)
		if !ok {
			return TreeState{}, false
		}
		roundExt = &ext
	}

	if len(rawDispatches) > MaxDispatches {
		return TreeState{}, false
	}
	dispatches := make([]Dispatch, 0, len(rawDispatches))
	for _, elem := range rawDispatches {
		b, err := MarshalJSONNoEscape(elem)
		if err != nil {
			return TreeState{}, false
		}
		var d Dispatch
		if err := json.Unmarshal(b, &d); err != nil {
			return TreeState{}, false
		}
		dispatches = append(dispatches, d)
	}

	return TreeState{
		Final:      finalVal,
		RootsSent:  rootsSent,
		Extents:    extents,
		Round:      roundExt,
		Dispatches: dispatches,
	}, true
}

// LoadCursors reads state/telemetry/cursors.json. Missing files return fresh
// empty Cursors. Invalid top-level JSON or invalid sources rename cursors.json
// to cursors.json.bad when setAside is true. Corrupt series or tree reset in
// place without renaming cursors.json and without losing Sources.
func LoadCursors(stateDir string, setAside bool) (*Cursors, error) {
	path := filepath.Join(stateDir, "cursors.json")
	raw, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return NewCursors(), nil
	}
	if err != nil {
		return nil, wrapStateError(err)
	}

	invalid := func() (*Cursors, error) {
		if setAside {
			if err := os.Rename(path, path+".bad"); err != nil {
				return nil, wrapStateError(err)
			}
		}
		return NewCursors(), nil
	}

	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var top map[string]json.RawMessage
	if err := dec.Decode(&top); err != nil || top == nil {
		return invalid()
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return invalid()
	}

	rawSources, hasSources := top["sources"]
	if !hasSources {
		return invalid()
	}
	var srcMap map[string]json.RawMessage
	if err := json.Unmarshal(rawSources, &srcMap); err != nil || srcMap == nil {
		return invalid()
	}

	cursors := NewCursors()
	if rawVer, ok := top["version"]; ok {
		var v int
		if err := json.Unmarshal(rawVer, &v); err == nil && v > 0 {
			cursors.Version = v
		}
	}

	for name, rawEntry := range srcMap {
		entryDec := json.NewDecoder(bytes.NewReader(rawEntry))
		entryDec.UseNumber()
		var entryObj map[string]any
		if err := entryDec.Decode(&entryObj); err != nil || entryObj == nil {
			return invalid()
		}
		off, ok1 := parseNonNegInt64(entryObj["offset"])
		gen64, ok2 := parseNonNegInt64(entryObj["generation"])
		if !ok1 || !ok2 {
			return invalid()
		}
		sc := SourceCursor{
			Offset:     off,
			Generation: int(gen64),
		}
		// Preserve raw session JSON verbatim if present and non-null.
		var rawFields map[string]json.RawMessage
		if err := json.Unmarshal(rawEntry, &rawFields); err == nil {
			if sess, ok := rawFields["session"]; ok && len(sess) > 0 && string(bytes.TrimSpace(sess)) != "null" {
				sc.Session = append(json.RawMessage(nil), sess...)
			}
		}
		cursors.Sources[name] = sc
	}

	// Partial recovery for series: corrupt series resets to {} without .bad rename.
	if rawSeries, ok := top["series"]; ok {
		sDec := json.NewDecoder(bytes.NewReader(rawSeries))
		sDec.UseNumber()
		var sObj map[string]any
		if err := sDec.Decode(&sObj); err == nil && sObj != nil {
			parsed := make(map[string]uint64, len(sObj))
			allValid := true
			for k, v := range sObj {
				ts, ok := parseNonNegUint64(v)
				if !ok {
					allValid = false
					break
				}
				parsed[k] = ts
			}
			if allValid {
				cursors.Series = parsed
			}
		}
	}

	// Partial recovery for tree: corrupt tree resets to NewTree() without .bad rename.
	if rawTree, ok := top["tree"]; ok {
		if parsed, ok := parseTreeRaw(rawTree); ok {
			cursors.Tree = parsed
		}
	}

	return cursors, nil
}

// SaveCursors atomically persists cursors to state/telemetry/cursors.json.
func SaveCursors(stateDir string, cursors *Cursors) error {
	if cursors.Version == 0 {
		cursors.Version = 1
	}
	if cursors.Sources == nil {
		cursors.Sources = map[string]SourceCursor{}
	}
	if cursors.Series == nil {
		cursors.Series = map[string]uint64{}
	}
	if cursors.Tree.Extents == nil {
		cursors.Tree.Extents = map[string][2]uint64{}
	}
	if cursors.Tree.Dispatches == nil {
		cursors.Tree.Dispatches = []Dispatch{}
	}
	data, err := MarshalJSONNoEscape(cursors)
	if err != nil {
		return wrapStateError(err)
	}
	data = append(data, '\n')
	return WriteWhole(stateDir, "cursors.json", data)
}

// ReadBatch reads complete newline-terminated lines from path starting at offset,
// capped at BatchRecords lines and BatchBytes total bytes (always returning at
// least the first complete line even if it exceeds BatchBytes).
func ReadBatch(path string, offset int64) ([]SpoolLine, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, offset, err
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, err
	}

	r := bufio.NewReaderSize(f, 64*1024)
	var lines []SpoolLine
	pos := offset
	total := 0

	for len(lines) < BatchRecords {
		line, readErr := r.ReadBytes('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			return nil, offset, readErr
		}
		if len(line) == 0 || line[len(line)-1] != '\n' {
			break
		}
		if len(lines) > 0 && total+len(line) > BatchBytes {
			break
		}
		lines = append(lines, SpoolLine{Offset: pos, Raw: line})
		pos += int64(len(line))
		total += len(line)
		if readErr != nil {
			break
		}
	}
	return lines, pos, nil
}

// WriteLast atomically records the timestamp, status, and cleaned detail of
// the last export pass in state/telemetry/last.json.
func WriteLast(stateDir string, when time.Time, ok bool, detail string, cleaner *Cleaner) error {
	if cleaner != nil {
		detail = cleaner.Basic(detail)
	}
	entry := LastExport{
		Time:   float64(when.UnixNano()) / 1e9,
		OK:     ok,
		Detail: detail,
	}
	data, err := MarshalJSONNoEscape(entry)
	if err != nil {
		return wrapStateError(err)
	}
	data = append(data, '\n')
	return WriteWhole(stateDir, "last.json", data)
}

// ReadLast reads state/telemetry/last.json strictly read-only.
func ReadLast(stateDir string) (*LastExport, bool) {
	raw, err := os.ReadFile(filepath.Join(stateDir, "last.json"))
	if err != nil {
		return nil, false
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, false
	}
	ts, ok := doc["time"].(float64)
	if !ok || math.IsNaN(ts) || math.IsInf(ts, 0) {
		return nil, false
	}
	okFlag, _ := doc["ok"].(bool)
	detail := ""
	if v, exists := doc["detail"]; exists && v != nil {
		if s, ok := v.(string); ok {
			detail = s
		} else {
			detail = fmt.Sprint(v)
		}
	}
	return &LastExport{Time: ts, OK: okFlag, Detail: detail}, true
}

// LockExport acquires an exclusive flock on state/telemetry/export.lock.
func LockExport(stateDir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(stateDir, "export.lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, wrapStateError(err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if err != nil {
			_ = f.Close()
			return nil, wrapStateError(err)
		}
		return f, nil
	}
}

// ProbeDaemon reports whether a daemon currently holds state/telemetry/daemon.lock.
// It opens the lock strictly read-only and never creates or modifies any file.
func ProbeDaemon(stateDir string) bool {
	fd, err := syscall.Open(filepath.Join(stateDir, "daemon.lock"), syscall.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer func() { _ = syscall.Close(fd) }()
	if err := syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return true
	}
	_ = syscall.Flock(fd, syscall.LOCK_UN)
	return false
}

// ReadPID reads the positive integer PID from state/telemetry/daemon.pid, or 0 if absent/invalid.
func ReadPID(stateDir string) int {
	raw, err := os.ReadFile(filepath.Join(stateDir, "daemon.pid"))
	if err != nil {
		return 0
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return 0
	}
	for i := 0; i < len(trimmed); i++ {
		if trimmed[i] < '0' || trimmed[i] > '9' {
			return 0
		}
	}
	pid, err := strconv.Atoi(trimmed)
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}
