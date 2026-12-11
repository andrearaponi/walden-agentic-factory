package sessions

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"sort"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func init() {
	telemetry.RegisterSource(sessionSource{})
}

type sessionSource struct{}

func (sessionSource) Name() string { return "sessions" }
func (sessionSource) Order() int   { return 20 }

func (sessionSource) Export(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
	files := DiscoverFiles(pass.Config.Factory, pass.Config.RealFactory, DiscoverOptions{
		LookupEnv: pass.Options.LookupEnv,
	})
	if len(files) == 0 {
		return nil
	}
	sctx := NewContext(pass.Config)
	_, metricsHook := snapshotHooks()
	nowFn := pass.Options.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	for _, f := range files {
		if err := exportSession(ctx, pass, sctx, metricsHook, f.Kind, f.Path, nowFn); err != nil {
			return err
		}
	}
	return ClosingPass(ctx, pass, sctx, metricsHook, files, final)
}

// ReadSessionBatch reads complete newline-terminated lines from filePath
// starting at offset up to BatchRecords or BatchBytes without splitting inside
// a held Claude Code response.
func ReadSessionBatch(ctx *Context, filePath, kind string, generation int, offset int64, state *SessionState, nowFn func() time.Time) ([]telemetry.Record, int64, *SessionState, bool, error) {
	if nowFn == nil {
		nowFn = time.Now
	}
	f, err := os.Open(filePath)
	if err != nil {
		return nil, offset, state, true, err
	}
	defer func() { _ = f.Close() }()

	info, err := f.Stat()
	if err != nil {
		return nil, offset, state, true, err
	}
	if info.IsDir() {
		return nil, offset, state, true, errors.New("session path is a directory")
	}
	modified := info.ModTime()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, state, true, err
	}

	reader := NewReader(ctx, filePath, kind, generation, state)
	br := bufio.NewReaderSize(f, 64*1024)
	pos := offset
	for {
		line, readErr := br.ReadBytes('\n')
		if len(line) == 0 || line[len(line)-1] != '\n' {
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return nil, offset, state, true, readErr
			}
			break
		}
		start := pos
		pos += int64(len(line))
		reader.Feed(start, line)
		if len(reader.Records) >= telemetry.BatchRecords || reader.Content >= telemetry.BatchBytes {
			if reader.held == nil {
				return reader.Records, pos, reader.S, false, nil
			}
			if reader.checkpoint != nil && reader.checkpoint.recordCount > 0 {
				return reader.Records[:reader.checkpoint.recordCount],
					reader.checkpoint.offset, reader.checkpoint.state, false, nil
			}
		}
		if readErr != nil {
			break
		}
	}

	if reader.held != nil {
		if nowFn().Sub(modified) >= SessionIdle {
			reader.FinalizeHeld()
		} else if reader.checkpoint != nil {
			return reader.Records[:reader.checkpoint.recordCount],
				reader.checkpoint.offset, reader.checkpoint.state, true, nil
		}
	}
	return reader.Records, pos, reader.S, true, nil
}

// ReadToClose reads all remaining complete lines from offset and forces any
// queued prompts, held Claude Code response, and open turn to complete.
func ReadToClose(ctx *Context, filePath, kind string, generation int, offset int64, state *SessionState) (*Reader, int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, offset, err
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, offset, err
	}

	reader := NewReader(ctx, filePath, kind, generation, state)
	br := bufio.NewReaderSize(f, 64*1024)
	pos := offset
	for {
		line, readErr := br.ReadBytes('\n')
		if len(line) == 0 || line[len(line)-1] != '\n' {
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return nil, offset, readErr
			}
			break
		}
		start := pos
		pos += int64(len(line))
		reader.Feed(start, line)
		if readErr != nil {
			break
		}
	}
	reader.TakeQueued()
	reader.FinalizeHeld()
	reader.CompleteTurn()
	return reader, pos, nil
}

func saveEntry(pass *telemetry.ExportContext, filePath string, offset int64, generation int, state *SessionState, records []telemetry.Record, forceSave bool) error {
	pass.WidenTree(records)
	var dispatches []telemetry.Dispatch
	for _, rec := range records {
		dispatches = append(dispatches, rec.Dispatches...)
	}
	if len(dispatches) > 0 {
		pass.KeepDispatches(dispatches)
	}
	rawState, err := MarshalState(state)
	if err != nil {
		return err
	}
	entry := telemetry.SourceCursor{
		Offset:     offset,
		Generation: generation,
		Session:    rawState,
	}
	old, exists := pass.Cursors.Sources[filePath]
	changed := !exists || old.Offset != entry.Offset || old.Generation != entry.Generation || !bytes.Equal(old.Session, entry.Session)
	if forceSave || len(records) > 0 || changed {
		pass.Cursors.Sources[filePath] = entry
		return pass.SaveCursors()
	}
	return nil
}

func exportSession(
	ctx context.Context,
	pass *telemetry.ExportContext,
	sctx *Context,
	metricsHook func(context.Context, *telemetry.ExportContext, []telemetry.Record, *ClaudeCostSnapshot) (bool, error),
	kind, filePath string,
	nowFn func() time.Time,
) error {
	info, err := os.Stat(filePath)
	if err != nil || info.IsDir() {
		return nil
	}
	size := info.Size()
	old, hasOld := pass.Cursors.Sources[filePath]
	offset, generation := int64(0), 0
	if hasOld {
		offset, generation = old.Offset, old.Generation
	}

	var (
		state    *SessionState
		upgraded bool
	)
	if size < offset {
		offset = 0
		generation++
	} else if hasOld {
		var loadErr error
		state, upgraded, loadErr = LoadState(sctx.Roles, old.Session, filePath, kind, offset)
		if loadErr != nil {
			return nil
		}
		if state == nil {
			offset = 0
		}
	}
	if size == offset {
		if upgraded {
			return saveEntry(pass, filePath, offset, generation, state, nil, true)
		}
		return nil
	}
	if state == nil {
		state = NewSessionState(kind)
	}

	for {
		records, end, newState, done, err := ReadSessionBatch(sctx, filePath, kind, generation, offset, state, nowFn)
		if err != nil {
			return nil
		}
		if len(records) > 0 {
			if err := pass.PostRecords(ctx, records, generation); err != nil {
				return err
			}
		}
		if metricsHook != nil {
			if _, err := metricsHook(ctx, pass, records, nil); err != nil {
				return err
			}
		}
		if err := saveEntry(pass, filePath, end, generation, newState, records, false); err != nil {
			return err
		}
		if done {
			return nil
		}
		offset = end
		state = CopyState(newState)
	}
}

type indexedFile struct {
	kind  string
	entry telemetry.SourceCursor
	state *SessionState
}

// HasEnded reports whether another discovered session file of the same agent
// has a first line strictly later than state.Time.
func HasEnded(state *SessionState, filePath string, index map[string]*SessionState) bool {
	if state == nil || state.Agent == nil || *state.Agent == "" || state.Time == nil {
		return false
	}
	curTime, ok := ParseDecimal(state.Time)
	if !ok {
		return false
	}
	agent := *state.Agent
	for otherPath, other := range index {
		if otherPath == filePath || other == nil || other.Agent == nil || *other.Agent != agent || other.First == nil {
			continue
		}
		otherFirst, ok := ParseDecimal(other.First)
		if ok && otherFirst.Cmp(curTime) > 0 {
			return true
		}
	}
	return false
}

func buildClaudeCostSnapshot(s *SessionState) *ClaudeCostSnapshot {
	diff := CostToAdd(s)
	if diff == nil || s.Time == nil {
		return nil
	}
	tRat, ok := ParseDecimal(s.Time)
	if !ok {
		return nil
	}
	whenNano, ok := RatToNanos(tRat)
	if !ok {
		return nil
	}
	amt, _ := diff.Float64()
	if math.IsNaN(amt) || math.IsInf(amt, 0) || amt <= 0 {
		return nil
	}
	item := ""
	if s.Last != nil && s.Last.Item != nil {
		item = *s.Last.Item
	}
	return &ClaudeCostSnapshot{
		Agent:    s.agentString(),
		Item:     item,
		WhenNano: whenNano,
		Amount:   amt,
	}
}

// ClosingPass flushes open turns and emits agent.session spans for every
// discovered session file that has ended (or all files when final is true).
func ClosingPass(
	ctx context.Context,
	pass *telemetry.ExportContext,
	sctx *Context,
	metricsHook func(context.Context, *telemetry.ExportContext, []telemetry.Record, *ClaudeCostSnapshot) (bool, error),
	files []FileRef,
	final bool,
) error {
	index := map[string]*indexedFile{}
	stateIndex := map[string]*SessionState{}
	for _, f := range files {
		entry, ok := pass.Cursors.Sources[f.Path]
		if !ok {
			continue
		}
		state, _, err := LoadState(sctx.Roles, entry.Session, f.Path, f.Kind, entry.Offset)
		if err != nil || state == nil {
			continue
		}
		index[f.Path] = &indexedFile{kind: f.Kind, entry: entry, state: state}
		stateIndex[f.Path] = state
	}

	paths := make([]string, 0, len(index))
	for p := range index {
		paths = append(paths, p)
	}
	sort.Strings(paths)

	type closeRead struct {
		reader *Reader
		end    int64
	}
	var reads []closeRead
	for _, p := range paths {
		item := index[p]
		if !(final || HasEnded(item.state, p, stateIndex)) {
			continue
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() {
			continue
		}
		size := info.Size()
		hasPendingCost := metricsHook != nil && item.kind == "claude" && CostToAdd(item.state) != nil
		if size < item.entry.Offset || !(item.state.Turn != nil || len(item.state.Traces) > 0 || item.entry.Offset < size || hasPendingCost) {
			continue
		}
		reader, end, err := ReadToClose(sctx, p, item.kind, item.entry.Generation, item.entry.Offset, CopyState(item.state))
		if err != nil {
			continue
		}
		reads = append(reads, closeRead{reader: reader, end: end})
	}

	// Read all closing files first so cross-file dispatches within the closing pass link.
	for _, cr := range reads {
		allDispatches := make([]telemetry.Dispatch, 0, len(sctx.Dispatches)+len(pass.Cursors.Tree.Dispatches))
		allDispatches = append(allDispatches, sctx.Dispatches...)
		allDispatches = append(allDispatches, pass.Cursors.Tree.Dispatches...)
		cr.reader.CloseSessions(allDispatches)

		if len(cr.reader.Records) > 0 {
			if err := pass.PostRecords(ctx, cr.reader.Records, cr.reader.Generation); err != nil {
				return err
			}
		}
		costAdded := false
		if metricsHook != nil {
			var snap *ClaudeCostSnapshot
			if cr.reader.Kind == "claude" {
				snap = buildClaudeCostSnapshot(cr.reader.S)
			}
			added, err := metricsHook(ctx, pass, cr.reader.Records, snap)
			if err != nil {
				return err
			}
			costAdded = added
		}
		if costAdded {
			cr.reader.S.CostAdded = cloneStrPtr(cr.reader.S.Cost)
		}
		if err := saveEntry(pass, cr.reader.Path, cr.end, cr.reader.Generation, cr.reader.S, cr.reader.Records, costAdded); err != nil {
			return err
		}
	}
	return nil
}
