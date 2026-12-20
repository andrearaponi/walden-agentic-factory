package lifecycle

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const defaultSampleTimeout = 60 * time.Second

// LiveSampleOptions configures an in-process live machine status sample.
type LiveSampleOptions struct {
	Snapshot   func() herdr.Projection                                                            // nil: standalone status read; non-nil: serve's latest snapshot
	LookupEnv  func(string) (string, bool)                                                        // nil: os.LookupEnv
	Now        func() time.Time                                                                   // nil: time.Now
	After      func(time.Duration) <-chan time.Time                                               // nil: time.After
	Zone       *time.Location                                                                     // nil: view.MachineZone()
	Timeout    time.Duration                                                                      // <= 0: 60s
	StatusRead func(ctx context.Context, dir string, opts status.Options) (*status.Result, error) // nil: status.Read
	StatusOpts *status.Options                                                                    // optional overrides (Herdr, DiskFree, Projection, Audience)
}

func formatTimeNanoJSON(nano uint64) json.Number {
	return json.Number(fmt.Sprintf("%d.%09d", nano/1_000_000_000, nano%1_000_000_000))
}

func formatFloatJSON(f float64) json.Number {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		f = 0
	}
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return json.Number(s)
}

func parseHeldSince(owner string) (time.Time, bool) {
	parts := strings.Fields(owner)
	if len(parts) < 2 {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02T15:04:05Z", "2006-01-02T15:04:05"} {
		if t, err := time.ParseInLocation(layout, parts[1], time.UTC); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func appendSpoolLines(stateDir string, lines [][]byte) error {
	if len(lines) == 0 {
		return nil
	}
	p := filepath.Join(stateDir, telemetry.SourceEvents)
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for _, line := range lines {
		if _, err := f.Write(line); err != nil {
			return err
		}
	}
	return nil
}

func marshalSpoolMetric(timeNum json.Number, name, unit string, val json.Number, attrs map[string]string) ([]byte, error) {
	attrMap := make(map[string]any, len(attrs))
	for k, v := range attrs {
		attrMap[k] = v
	}
	rec := map[string]any{
		"v":     1,
		"kind":  "metric",
		"name":  name,
		"time":  timeNum,
		"value": val,
		"unit":  unit,
		"attrs": attrMap,
	}
	b, err := telemetry.MarshalJSONNoEscape(rec)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func marshalSpoolAttentionLog(timeNum json.Number, text string) ([]byte, error) {
	rec := map[string]any{
		"v":        1,
		"kind":     "log",
		"time":     timeNum,
		"severity": "WARN",
		"body":     "attention",
		"attrs":    map[string]any{"event.name": "factory.attention"},
		"content":  map[string]any{"factory.attention.text": text},
	}
	b, err := telemetry.MarshalJSONNoEscape(rec)
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// RunSample takes one in-process live machine status reading via internal/status,
// appends live-state gauges and new factory.attention logs to state/telemetry/events.jsonl
// (sending zero HTTP requests), and updates LivePoints and Attention in lifecycle.json.
func RunSample(ctx context.Context, factoryDir string, opts LiveSampleOptions) (count int, disabled bool, err error) {
	if ctx == nil {
		ctx = context.Background()
	}
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	statusRead := opts.StatusRead
	if statusRead == nil {
		statusRead = status.Read
	}

	telOpts := telemetry.Options{
		LookupEnv: lookup,
		Now:       nowFn,
		Zone:      zone,
	}
	settings := telemetry.ReadSettings(factoryDir, telOpts)
	if telemetry.DisabledReason(settings) != "" {
		return 0, true, nil
	}

	cfg := telemetry.NewConfig(factoryDir, settings, telOpts)
	stateDir := filepath.Join(cfg.Factory, "state", "telemetry")
	if err := telemetry.EnsureState(stateDir); err != nil {
		return 0, false, err
	}

	sampleLk, err := LockSample(stateDir)
	if err != nil {
		return 0, false, err
	}
	defer releaseFlock(sampleLk)

	prevState, err := LoadLifecycle(stateDir, true)
	if err != nil {
		return 0, false, err
	}

	moment := nowFn().UTC()
	momentNano := uint64(moment.UnixNano())
	timeNum := formatTimeNanoJSON(momentNano)

	getenv := func(k string) string {
		v, _ := lookup(k)
		return v
	}
	checkSec, lowDiskGB, lockStaleMin, envErr := status.ParseEnvLimits(getenv)
	if envErr != nil {
		return 0, false, fmt.Errorf("factory status failed (%s)", envErr.Error())
	}

	statusOpts := status.DefaultOptions()
	statusOpts.CheckSeconds = checkSec
	statusOpts.LowDiskGB = lowDiskGB
	statusOpts.LockStaleMin = lockStaleMin
	statusOpts.WithTelemetry = false
	statusOpts.Now = func() time.Time { return moment }
	statusOpts.After = afterFn
	statusOpts.Zone = zone
	if o := opts.StatusOpts; o != nil {
		statusOpts.Herdr, statusOpts.Projection = o.Herdr, o.Projection
		statusOpts.DiskFree, statusOpts.Audience = o.DiskFree, o.Audience
	}
	if opts.Snapshot != nil {
		p := opts.Snapshot()
		statusOpts.Projection = &p
	}

	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = defaultSampleTimeout
	}
	statusCtx, cancelStatus := context.WithCancel(ctx)
	defer cancelStatus()

	type statusResp struct {
		res *status.Result
		err error
	}
	resCh := make(chan statusResp, 1)
	go func() {
		r, rerr := statusRead(statusCtx, cfg.Factory, statusOpts)
		resCh <- statusResp{res: r, err: rerr}
	}()

	var (
		res     *status.Result
		readErr error
	)
	select {
	case out := <-resCh:
		res, readErr = out.res, out.err
	case <-afterFn(timeout):
		cancelStatus()
		secs := int(timeout / time.Second)
		if secs <= 0 {
			secs = 60
		}
		return 0, false, fmt.Errorf("factory status failed (no answer in %d s)", secs)
	case <-ctx.Done():
		cancelStatus()
		return 0, false, ctx.Err()
	}

	if readErr != nil {
		if ctx.Err() != nil {
			return 0, false, ctx.Err()
		}
		return 0, false, fmt.Errorf("factory status failed (%s)", readErr.Error())
	}
	if res == nil || res.Data == nil {
		return 0, false, fmt.Errorf("factory status failed (empty reading)")
	}
	data := res.Data

	var (
		lines       [][]byte
		currentLive []GaugeKey
	)
	curSeen := map[string]bool{}
	addLive := func(metric string, attrs map[string]string, val json.Number) error {
		gk := GaugeKey{Metric: metric, Attrs: attrs}
		keyStr := gk.CanonicalString()
		if !curSeen[keyStr] {
			curSeen[keyStr] = true
			currentLive = append(currentLive, gk)
		}
		line, err := marshalSpoolMetric(timeNum, metric, MetricUnits[metric], val, attrs)
		if err != nil {
			return err
		}
		lines = append(lines, line)
		return nil
	}

	// 1. factory.agents
	for _, ag := range data.Agents {
		if ag.Name == "" || ag.Status == "" {
			continue
		}
		attrs := map[string]string{
			"agent.name":   ag.Name,
			"agent.status": ag.Status,
		}
		if ag.Role != "" {
			attrs["agent.role"] = ag.Role
		}
		if err := addLive("factory.agents", attrs, json.Number("1")); err != nil {
			return 0, false, err
		}
	}

	// 2. factory.lock.held_seconds
	for _, r := range data.Resources {
		if r.State != "held" || r.Name == "" {
			continue
		}
		since, ok := parseHeldSince(r.Owner)
		if !ok {
			continue
		}
		secs := moment.Sub(since).Seconds()
		if secs < 0 {
			secs = 0
		}
		secs = math.Round(secs*1000) / 1000
		attrs := map[string]string{
			"lock.resource": r.Name,
			"lock.held_by":  r.By,
		}
		if err := addLive("factory.lock.held_seconds", attrs, formatFloatJSON(secs)); err != nil {
			return 0, false, err
		}
	}

	// 3. factory.disk.free_gb
	if err := addLive("factory.disk.free_gb", map[string]string{}, formatFloatJSON(data.DiskFreeGB)); err != nil {
		return 0, false, err
	}

	// 4. factory.disk.min_free_gb
	if err := addLive("factory.disk.min_free_gb", map[string]string{}, json.Number(strconv.Itoa(lowDiskGB))); err != nil {
		return 0, false, err
	}

	// 5. factory.attention.count
	if err := addLive("factory.attention.count", map[string]string{}, json.Number(strconv.Itoa(len(data.Attention)))); err != nil {
		return 0, false, err
	}

	// 6. Zero-closing for disappeared live gauge series (R3.AC11).
	for _, old := range prevState.LivePoints {
		if curSeen[old.CanonicalString()] {
			continue
		}
		unit, ok := MetricUnits[old.Metric]
		if !ok {
			continue
		}
		zeroVal := json.Number("0")
		if old.Metric == "factory.lock.held_seconds" || old.Metric == "factory.disk.free_gb" {
			zeroVal = json.Number("0.0")
		}
		line, err := marshalSpoolMetric(timeNum, old.Metric, unit, zeroVal, old.Attrs)
		if err != nil {
			return 0, false, err
		}
		lines = append(lines, line)
	}

	// 7. New factory.attention logs (R8.AC1-AC3).
	prevAtt := make(map[string]bool, len(prevState.Attention))
	for _, h := range prevState.Attention {
		prevAtt[h] = true
	}
	seenAtt := map[string]bool{}
	currentAtt := make([]string, 0, len(data.Attention))
	for _, lineText := range data.Attention {
		h := telemetry.SHA(lineText, 32)
		if seenAtt[h] {
			continue
		}
		seenAtt[h] = true
		currentAtt = append(currentAtt, h)
		if !prevAtt[h] {
			logLine, err := marshalSpoolAttentionLog(timeNum, lineText)
			if err != nil {
				return 0, false, err
			}
			lines = append(lines, logLine)
		}
	}

	if err := appendSpoolLines(stateDir, lines); err != nil {
		return 0, false, err
	}
	if err := UpdateLifecycle(stateDir, func(s *LifecycleState) {
		s.LivePoints = currentLive
		s.Attention = currentAtt
	}); err != nil {
		return 0, false, err
	}
	return len(lines), false, nil
}

// ---------------------------------------------------------------- session phase attachment (R13) & response metrics (R15-R18)

var strictDecimalRe = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)

// ReadPhaseTimeline reads board/events.jsonl strictly read-only and returns
// its folded PhaseTimeline.
func ReadPhaseTimeline(factoryDir string) *PhaseTimeline {
	return FoldTimeline(factoryDir)
}

// AttachSessionPhase attaches factory.item.phase to a session span record
// using the phase timeline at rec.StartNano, leaving it absent when rec.Item
// is empty or no phase existed at rec.StartNano.
func AttachSessionPhase(timeline *PhaseTimeline, rec *telemetry.Record) {
	if timeline == nil || rec == nil || rec.Item == "" {
		return
	}
	if phase := timeline.PhaseAt(rec.Item, rec.StartNano); phase != "" {
		if rec.Attrs == nil {
			rec.Attrs = map[string]any{}
		}
		rec.Attrs["factory.item.phase"] = phase
	}
}

// PhaseResolver adapts ReadPhaseTimeline to sessions.RegisterPhaseResolver.
func PhaseResolver(factoryDir string) func(item string, startNano uint64) string {
	tl := ReadPhaseTimeline(factoryDir)
	return func(item string, startNano uint64) string {
		return tl.PhaseAt(item, startNano)
	}
}

// ClaudeCostSnapshot matches sessions.ClaudeCostSnapshot field-for-field so
// the integration bridge converts directly without intermediate formatting.
type ClaudeCostSnapshot struct {
	Agent    string
	Item     string
	Mixed    bool
	WhenNano uint64
	Amount   float64
}

func parseStrictRat(s string) (*big.Rat, bool) {
	if !strictDecimalRe.MatchString(s) {
		return nil, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, false
	}
	return new(big.Rat).SetString(s)
}

// ClaudeCostDelta computes the positive exact delta (cost - costAdded) using
// math/big.Rat, defaulting costAdded == nil to "0" and rejecting non-decimal
// or non-finite inputs ("1/2", "0x10", "n/a", "NaN", "Inf").
func ClaudeCostDelta(cost, costAdded *string) (float64, bool) {
	if cost == nil {
		return 0, false
	}
	cRat, ok := parseStrictRat(*cost)
	if !ok {
		return 0, false
	}
	addedStr := "0"
	if costAdded != nil {
		addedStr = *costAdded
	}
	aRat, ok := parseStrictRat(addedStr)
	if !ok {
		return 0, false
	}
	diff := new(big.Rat).Sub(cRat, aRat)
	if diff.Sign() <= 0 {
		return 0, false
	}
	f, _ := diff.Float64()
	if math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, false
	}
	return f, true
}

// ClaudeCostSnapshotFromTotals constructs a ClaudeCostSnapshot when whenNano > 0
// and ClaudeCostDelta(cost, costAdded) yields a positive delta; else returns nil.
func ClaudeCostSnapshotFromTotals(agent, item string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot {
	if whenNano == 0 {
		return nil
	}
	amount, ok := ClaudeCostDelta(cost, costAdded)
	if !ok {
		return nil
	}
	return &ClaudeCostSnapshot{
		Agent:    agent,
		Item:     item,
		Mixed:    false,
		WhenNano: whenNano,
		Amount:   amount,
	}
}

// MixedClaudeCostSnapshotFromTotals constructs a mixed-attribution
// ClaudeCostSnapshot when whenNano > 0 and ClaudeCostDelta(cost, costAdded)
// yields a positive delta; else returns nil.
func MixedClaudeCostSnapshotFromTotals(agent string, whenNano uint64, cost, costAdded *string) *ClaudeCostSnapshot {
	if whenNano == 0 {
		return nil
	}
	amount, ok := ClaudeCostDelta(cost, costAdded)
	if !ok {
		return nil
	}
	return &ClaudeCostSnapshot{
		Agent:    agent,
		Item:     "",
		Mixed:    true,
		WhenNano: whenNano,
		Amount:   amount,
	}
}

// EmitResponseMetrics posts gen_ai.client.token.usage, gen_ai.client.operation.duration,
// and factory.cost.usd via pass.PostResponseMetrics and reports whether a Claude
// session cost snapshot was included.
func EmitResponseMetrics(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error) {
	var costRec *telemetry.Record
	if endedClaude != nil && endedClaude.WhenNano != 0 &&
		!math.IsNaN(endedClaude.Amount) && !math.IsInf(endedClaude.Amount, 0) && endedClaude.Amount > 0 {
		var r telemetry.Record
		if endedClaude.Mixed {
			r = telemetry.MixedCostRecord(endedClaude.Agent, endedClaude.WhenNano, endedClaude.Amount)
		} else {
			r = telemetry.CostRecord(endedClaude.Agent, endedClaude.Item, endedClaude.WhenNano, endedClaude.Amount)
		}
		costRec = &r
	}
	if err := pass.PostResponseMetrics(ctx, records, costRec); err != nil {
		return false, err
	}
	return costRec != nil, nil
}
