package telemetry

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// ExportContext is passed to registered telemetry Sources during an ExportPass.
type ExportContext struct {
	Config   *Config
	Cursors  *Cursors
	Options  Options
	StateDir string
}

// SaveCursors atomically persists the current cursors to cursors.json.
func (e *ExportContext) SaveCursors() error {
	return SaveCursors(e.StateDir, e.Cursors)
}

// PostRecords splits span records into bounded chunks and posts them to /v1/traces.
func (e *ExportContext) PostRecords(ctx context.Context, records []Record, generation int) error {
	if detail := PostRecords(ctx, e.Config, records, generation); detail != "" {
		return errors.New(detail)
	}
	return nil
}

// PostResponseMetrics derives and posts gen_ai response metrics, adopting
// updated series timestamps into Cursors.Series only after HTTP 2xx.
func (e *ExportContext) PostResponseMetrics(ctx context.Context, records []Record, cost *Record) error {
	working := copySeries(e.Cursors.Series)
	metrics := ResponseMetrics(records, cost, e.Config, working)
	if len(metrics) == 0 {
		return nil
	}
	if detail := Post(ctx, "metrics", Payload("metrics", metrics, e.Config), e.Config); detail != "" {
		return errors.New(detail)
	}
	e.Cursors.Series = working
	return nil
}

// PostDerivedMetrics derives and posts lock/code metrics, adopting updated
// series timestamps into Cursors.Series only after HTTP 2xx.
func (e *ExportContext) PostDerivedMetrics(ctx context.Context, records []Record) error {
	working := copySeries(e.Cursors.Series)
	metrics := DerivedMetrics(records, e.Config, working)
	if len(metrics) == 0 {
		return nil
	}
	if detail := Post(ctx, "metrics", Payload("metrics", metrics, e.Config), e.Config); detail != "" {
		return errors.New(detail)
	}
	e.Cursors.Series = working
	return nil
}

// WidenTree merges delivered span extents into Cursors.Tree.
func (e *ExportContext) WidenTree(records []Record) {
	WidenTree(&e.Cursors.Tree, records)
}

// KeepDispatches records unique dispatches in Cursors.Tree bounded by MaxDispatches.
func (e *ExportContext) KeepDispatches(dispatches []Dispatch) {
	KeepDispatches(&e.Cursors.Tree, dispatches)
}

// Source is a pluggable telemetry source invoked during ExportPass.
// A registered Source must emit zero HTTP requests when its cursor-tracked
// inputs are absent or unchanged.
type Source interface {
	Name() string
	Order() int
	Export(ctx context.Context, pass *ExportContext, final bool) error
}

var (
	sourcesMu         sync.RWMutex
	registeredSources []Source
)

// RegisterSource registers a telemetry Source for ExportPass. It panics if s is
// nil, has an empty Name(), or duplicates an already registered Name().
func RegisterSource(s Source) {
	if s == nil || s.Name() == "" {
		panic("telemetry: source has empty Name")
	}
	sourcesMu.Lock()
	defer sourcesMu.Unlock()
	for _, existing := range registeredSources {
		if existing.Name() == s.Name() {
			panic(fmt.Sprintf("telemetry: duplicate source %q", s.Name()))
		}
	}
	registeredSources = append(registeredSources, s)
	sortSources(registeredSources)
}

func sortSources(list []Source) {
	sort.Slice(list, func(i, j int) bool {
		if list[i].Order() != list[j].Order() {
			return list[i].Order() < list[j].Order()
		}
		return list[i].Name() < list[j].Name()
	})
}

func snapshotSources(explicit []Source) []Source {
	if explicit != nil {
		cp := append([]Source(nil), explicit...)
		sortSources(cp)
		return cp
	}
	sourcesMu.RLock()
	defer sourcesMu.RUnlock()
	return append([]Source(nil), registeredSources...)
}

func copySeries(src map[string]uint64) map[string]uint64 {
	dst := make(map[string]uint64, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

// WidenTree merges the start/end timestamps of delivered span records into
// tree.Extents (per item) and tree.Round.
func WidenTree(tree *TreeState, records []Record) {
	if tree.Extents == nil {
		tree.Extents = map[string][2]uint64{}
	}
	for _, rec := range records {
		key := rec.Item
		if cur, ok := tree.Extents[key]; ok {
			if rec.StartNano < cur[0] {
				cur[0] = rec.StartNano
			}
			if rec.EndNano > cur[1] {
				cur[1] = rec.EndNano
			}
			tree.Extents[key] = cur
		} else {
			tree.Extents[key] = [2]uint64{rec.StartNano, rec.EndNano}
		}

		if tree.Round != nil {
			r := *tree.Round
			if rec.StartNano < r[0] {
				r[0] = rec.StartNano
			}
			if rec.EndNano > r[1] {
				r[1] = rec.EndNano
			}
			tree.Round = &r
		} else {
			r := [2]uint64{rec.StartNano, rec.EndNano}
			tree.Round = &r
		}
	}
}

// KeepDispatches appends unique dispatches to tree.Dispatches, retaining at
// most the newest MaxDispatches entries.
func KeepDispatches(tree *TreeState, dispatches []Dispatch) {
	if tree.Dispatches == nil {
		tree.Dispatches = []Dispatch{}
	}
	for _, d := range dispatches {
		found := false
		for _, existing := range tree.Dispatches {
			if existing == d {
				found = true
				break
			}
		}
		if !found {
			tree.Dispatches = append(tree.Dispatches, d)
		}
	}
	if len(tree.Dispatches) > MaxDispatches {
		tree.Dispatches = append([]Dispatch(nil), tree.Dispatches[len(tree.Dispatches)-MaxDispatches:]...)
	}
}

// ExportRoots emits factory.item (one per non-empty item in tree.Extents,
// linked to factory.round) and factory.round at most once per round.
func ExportRoots(ctx context.Context, cfg *Config, cursors *Cursors, stateDir string, nowFn func() time.Time) error {
	if cursors.Tree.RootsSent {
		return nil
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	rid := cfg.RoundID
	roundLink := Link{TraceID: TraceID(rid, ""), SpanID: RoundSpanID(rid)}

	keys := make([]string, 0, len(cursors.Tree.Extents))
	for k := range cursors.Tree.Extents {
		if k != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	records := make([]Record, 0, len(keys)+1)
	for _, item := range keys {
		ext := cursors.Tree.Extents[item]
		records = append(records, Record{
			Kind:      "span",
			Name:      "factory.item",
			Item:      item,
			StartNano: ext[0],
			EndNano:   ext[1],
			SpanID:    ItemSpanID(rid, item),
			Attrs: map[string]any{
				"factory.item.id": item,
				"factory.scope":   "item",
			},
			Links: []Link{roundLink},
		})
	}

	var roundExt [2]uint64
	if cursors.Tree.Round != nil {
		roundExt = *cursors.Tree.Round
	} else {
		now := uint64(nowFn().UnixNano())
		roundExt = [2]uint64{now, now}
	}
	records = append(records, Record{
		Kind:      "span",
		Name:      "factory.round",
		Item:      "",
		StartNano: roundExt[0],
		EndNano:   roundExt[1],
		SpanID:    RoundSpanID(rid),
		Attrs: map[string]any{
			"factory.scope": "round",
		},
	})

	if detail := PostRecords(ctx, cfg, records, 0); detail != "" {
		return errors.New(detail)
	}
	cursors.Tree.RootsSent = true
	return SaveCursors(stateDir, cursors)
}

// ExportPass runs one locked export cycle across state/telemetry/events.jsonl,
// any registered Sources, and (when final) trace root spans. When telemetry is
// disabled it returns nil immediately without touching state/telemetry/.
func ExportPass(ctx context.Context, factoryDir string, final bool, opts Options) error {
	var settings Settings
	if opts.Resolved != nil {
		settings = *opts.Resolved
	} else {
		settings = ReadSettings(factoryDir, opts)
	}
	if DisabledReason(settings) != "" {
		return nil
	}

	cfg := NewConfig(factoryDir, settings, opts)
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	if err := EnsureState(stateDir); err != nil {
		return errors.New(cfg.Cleaner.Basic(err.Error()))
	}
	if opts.BeforeLock != nil {
		opts.BeforeLock()
	}
	lockFile, err := LockExport(stateDir)
	if err != nil {
		return errors.New(cfg.Cleaner.Basic(err.Error()))
	}
	defer func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	}()
	if opts.AfterLock != nil {
		opts.AfterLock()
	}

	err = exportLocked(ctx, cfg, stateDir, final, opts, nowFn)
	if err != nil {
		cleaned := cfg.Cleaner.Basic(err.Error())
		var se *StateError
		if !errors.As(err, &se) {
			_ = WriteLast(stateDir, nowFn(), false, cleaned, cfg.Cleaner)
		}
		return errors.New(cleaned)
	}
	if err := WriteLast(stateDir, nowFn(), true, "ok", cfg.Cleaner); err != nil {
		return errors.New(cfg.Cleaner.Basic(err.Error()))
	}
	return nil
}

func exportLocked(ctx context.Context, cfg *Config, stateDir string, final bool, opts Options, nowFn func() time.Time) error {
	if cfg.EndpointError != "" {
		return errors.New(cfg.EndpointError)
	}
	cursors, err := LoadCursors(stateDir, true)
	if err != nil {
		return err
	}
	if final && !cursors.Tree.Final {
		cursors.Tree.Final = true
		if err := SaveCursors(stateDir, cursors); err != nil {
			return err
		}
	}
	final = cursors.Tree.Final

	if err := exportSpool(ctx, cfg, stateDir, cursors); err != nil {
		return err
	}

	pass := &ExportContext{
		Config:   cfg,
		Cursors:  cursors,
		Options:  opts,
		StateDir: stateDir,
	}
	for _, src := range snapshotSources(opts.Sources) {
		if err := src.Export(ctx, pass, final); err != nil {
			return err
		}
	}

	if final {
		if err := ExportRoots(ctx, cfg, cursors, stateDir, nowFn); err != nil {
			return err
		}
		cursors.Tree.Final = false
		if err := SaveCursors(stateDir, cursors); err != nil {
			return err
		}
	}
	return nil
}

func exportSpool(ctx context.Context, cfg *Config, stateDir string, cursors *Cursors) error {
	spoolPath := filepath.Join(stateDir, SourceEvents)
	entry := cursors.Sources[SourceEvents]
	info, err := os.Stat(spoolPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return wrapStateError(err)
	}
	reset := info.Size() < entry.Offset
	if reset {
		entry.Offset = 0
		entry.Generation++
	}

	for {
		lines, end, err := ReadBatch(spoolPath, entry.Offset)
		if err != nil {
			return wrapStateError(err)
		}
		if len(lines) == 0 {
			if reset {
				cursors.Sources[SourceEvents] = entry
				return SaveCursors(stateDir, cursors)
			}
			return nil
		}

		var (
			traces   []OTLPSpan
			logs     []OTLPLogRecord
			metrics  []OTLPMetric
			records  []Record
			spanRecs []Record
		)
		for _, line := range lines {
			rec, ok := ParseLine(line.Raw)
			if !ok {
				continue
			}
			records = append(records, *rec)
			switch rec.Kind {
			case "span":
				PlaceSpoolSpan(rec, cfg.RoundID)
				traces = append(traces, ToSpan(*rec, line.Offset, entry.Generation, cfg))
				spanRecs = append(spanRecs, *rec)
			case "log":
				logs = append(logs, ToLog(*rec, cfg))
			case "metric":
				metrics = append(metrics, ToMetric(*rec, cfg))
			}
		}

		seriesCopy := copySeries(cursors.Series)
		derived := DerivedMetrics(records, cfg, seriesCopy)
		metrics = append(metrics, derived...)

		if len(traces) > 0 {
			if detail := Post(ctx, "traces", Payload("traces", traces, cfg), cfg); detail != "" {
				return errors.New(detail)
			}
		}
		if len(logs) > 0 {
			if detail := Post(ctx, "logs", Payload("logs", logs, cfg), cfg); detail != "" {
				return errors.New(detail)
			}
		}
		if len(metrics) > 0 {
			if detail := Post(ctx, "metrics", Payload("metrics", metrics, cfg), cfg); detail != "" {
				return errors.New(detail)
			}
		}

		WidenTree(&cursors.Tree, spanRecs)
		if len(derived) > 0 {
			cursors.Series = seriesCopy
		}
		entry.Offset = end
		cursors.Sources[SourceEvents] = entry
		if err := SaveCursors(stateDir, cursors); err != nil {
			return err
		}
		reset = false
	}
}

// FormatStatus writes the strictly read-only status summary of telemetry to w
// without creating, modifying, or removing any file under state/telemetry/.
func FormatStatus(w io.Writer, factoryDir string, opts Options) error {
	settings := ReadSettings(factoryDir, opts)
	if reason := DisabledReason(settings); reason != "" {
		_, err := fmt.Fprintf(w, "telemetry: disabled (%s)\n", reason)
		return err
	}

	cfg := NewConfig(factoryDir, settings, opts)
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}

	say := func(line string) {
		_, _ = fmt.Fprintln(w, cfg.Cleaner.Basic(line))
	}

	say("telemetry: enabled")
	say("endpoint: " + cfg.ShownEndpoint)
	if cfg.CaptureFull {
		say("capture: full")
	} else {
		say("capture: metadata")
	}

	if ProbeDaemon(stateDir) {
		if pid := ReadPID(stateDir); pid > 0 {
			say(fmt.Sprintf("daemon: running (pid %d)", pid))
		} else {
			say("daemon: running (pid unknown)")
		}
	} else {
		say("daemon: not running")
	}

	var size int64
	if info, err := os.Stat(filepath.Join(stateDir, SourceEvents)); err == nil && !info.IsDir() {
		size = info.Size()
	}
	var offset int64
	if cursors, err := LoadCursors(stateDir, false); err == nil {
		offset = cursors.Sources[SourceEvents].Offset
	}
	pending := size
	if offset >= 0 && offset <= size {
		pending = size - offset
	}
	say(fmt.Sprintf("pending: %s %d bytes", SourceEvents, pending))

	last := "never"
	if le, ok := ReadLast(stateDir); ok {
		sec := int64(le.Time)
		nsec := int64((le.Time - float64(sec)) * 1e9)
		moment := time.Unix(sec, nsec).In(zone).Format("2006-01-02 15:04:05")
		if le.OK {
			last = moment + " ok"
		} else {
			last = fmt.Sprintf("%s failed (%s)", moment, le.Detail)
		}
	}
	say("last export: " + last)
	return nil
}
