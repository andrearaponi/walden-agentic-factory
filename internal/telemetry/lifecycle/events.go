package lifecycle

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func init() {
	telemetry.RegisterSource(eventSource{})
}

type eventSource struct{}

func (eventSource) Name() string { return "lifecycle" }
func (eventSource) Order() int   { return 10 }

// PhaseTransition records one phase change of an item derived from board/events.jsonl.
type PhaseTransition struct {
	TimeNano uint64
	Item     string
	From     string // "" for item.added entering queued
	To       string
}

// PhaseTimeline holds the append-only normalized phase transitions per item
// folded from board/events.jsonl.
type PhaseTimeline struct {
	transitions map[string][]PhaseTransition
}

func newPhaseTimeline() *PhaseTimeline {
	return &PhaseTimeline{transitions: map[string][]PhaseTransition{}}
}

func (pt *PhaseTimeline) add(tr PhaseTransition) {
	pt.transitions[tr.Item] = append(pt.transitions[tr.Item], tr)
}

// Transitions returns a copy of all phase transitions recorded for item.
func (pt *PhaseTimeline) Transitions(item string) []PhaseTransition {
	if pt == nil {
		return nil
	}
	list := pt.transitions[item]
	if len(list) == 0 {
		return nil
	}
	out := make([]PhaseTransition, len(list))
	copy(out, list)
	return out
}

// PhaseEntryAt returns the last phase transition of item at or before nano.
func (pt *PhaseTimeline) PhaseEntryAt(item string, nano uint64) (PhaseTransition, bool) {
	if pt == nil || item == "" {
		return PhaseTransition{}, false
	}
	list := pt.transitions[item]
	if len(list) == 0 {
		return PhaseTransition{}, false
	}
	// First index with TimeNano > nano; the transition before it is the last <= nano.
	idx := sort.Search(len(list), func(i int) bool {
		return list[i].TimeNano > nano
	})
	if idx == 0 {
		return PhaseTransition{}, false
	}
	return list[idx-1], true
}

// PhaseAt returns the normalized phase of item at nano, or "" when none existed.
func (pt *PhaseTimeline) PhaseAt(item string, nano uint64) string {
	if tr, ok := pt.PhaseEntryAt(item, nano); ok {
		return tr.To
	}
	return ""
}

type itemPhasePair struct {
	id    string
	phase string
}

type appliedEvent struct {
	event  board.Event
	data   map[string]any
	atNano uint64
	items  []itemPhasePair
}

func splitCompleteLines(content []byte) [][]byte {
	var lines [][]byte
	for {
		end := bytes.IndexByte(content, '\n')
		if end < 0 {
			return lines
		}
		lines = append(lines, content[:end])
		content = content[end+1:]
	}
}

func decodeEventData(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var m map[string]any
	if err := dec.Decode(&m); err != nil || m == nil {
		return map[string]any{}
	}
	return m
}

func readAndApplyEvents(factoryDir string) []appliedEvent {
	raw, err := os.ReadFile(filepath.Join(factoryDir, "board", "events.jsonl"))
	if err != nil || len(raw) == 0 {
		return nil
	}
	lines := splitCompleteLines(raw)
	if len(lines) == 0 {
		return nil
	}
	st, err := board.Fold(nil)
	if err != nil {
		return nil
	}
	applied := make([]appliedEvent, 0, len(lines))
	for _, line := range lines {
		e, decErr := board.DecodeLine(line)
		if decErr != nil {
			continue
		}
		prevSeq := st.LastSeq
		if e.Seq > st.LastSeq {
			st.LastSeq = e.Seq - 1
		}
		if applyErr := board.Apply(st, e); applyErr != nil {
			st.LastSeq = prevSeq
			continue
		}
		t, timeErr := time.Parse(time.RFC3339Nano, e.At)
		if timeErr != nil {
			continue
		}
		snap := make([]itemPhasePair, len(st.Items))
		for i, it := range st.Items {
			snap[i] = itemPhasePair{id: it.ID, phase: NormalizePhase(it.Phase)}
		}
		applied = append(applied, appliedEvent{
			event:  e,
			data:   decodeEventData(e.Data),
			atNano: uint64(t.UTC().UnixNano()),
			items:  snap,
		})
	}
	return applied
}

type askedInfo struct {
	item     string
	blocking bool
	atNano   uint64
}

type findingKey struct {
	item string
	id   string
}

type openFinding struct {
	severity   string
	owner      string
	title      string
	round      int
	openedNano uint64
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func dataStr(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func dataBool(m map[string]any, key string) bool {
	b, _ := m[key].(bool)
	return b
}

func dataInt64(m map[string]any, key string) int64 {
	num, ok := m[key].(json.Number)
	if !ok {
		return 0
	}
	n, err := strconv.ParseInt(string(num), 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func dataStrList(m map[string]any, key string) []string {
	list, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, elem := range list {
		if s, ok := elem.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func nonEmptyContent(key, val string) map[string]any {
	if val == "" {
		return map[string]any{}
	}
	return map[string]any{key: val}
}

func nonNegWholeSec(endNano, startNano uint64) int64 {
	if endNano <= startNano {
		return 0
	}
	return int64((endNano - startNano) / 1_000_000_000)
}

// enrichBoardLog attaches R14 item/phase/spanId fields to a board log record
// when it names an item and the phase timeline has a phase at rec.TimeNano.
func enrichBoardLog(roundID string, timeline *PhaseTimeline, rec *telemetry.Record) {
	if rec == nil || rec.Item == "" {
		return
	}
	if rec.Attrs == nil {
		rec.Attrs = map[string]any{}
	}
	rec.Attrs["factory.item.id"] = rec.Item
	if tr, ok := timeline.PhaseEntryAt(rec.Item, rec.TimeNano); ok {
		rec.Attrs["factory.item.phase"] = tr.To
		rec.SpanID = PhaseSpanID(roundID, rec.Item, tr.TimeNano, tr.To)
	}
}

func gaugeMetricRecord(name string, timeNano uint64, val int, attrs map[string]any) telemetry.Record {
	if attrs == nil {
		attrs = map[string]any{}
	}
	return telemetry.Record{
		Kind:     "metric",
		Name:     name,
		TimeNano: timeNano,
		Value:    json.Number(strconv.Itoa(val)),
		Unit:     MetricUnits[name],
		Attrs:    attrs,
	}
}

func foldApplied(applied []appliedEvent, emitAfterSeq int64, roundID string, buildRecords bool) (
	timeline *PhaseTimeline,
	spans []telemetry.Record,
	logs []telemetry.Record,
	metrics []telemetry.Record,
) {
	timeline = newPhaseTimeline()
	itemPhase := map[string]string{}
	itemEnter := map[string]uint64{}
	phaseCounts := map[string]int{}
	openBlocking := 0
	openNonBlocking := 0
	asked := map[int64]askedInfo{}
	openFindings := map[findingKey]openFinding{}

	for _, ae := range applied {
		e := ae.event
		eNano := ae.atNano
		emit := buildRecords && e.Seq > emitAfterSeq

		// 1. Phase transitions & factory.items gauge points.
		phaseChanged := false
		for _, pair := range ae.items {
			prev, had := itemPhase[pair.id]
			if !had || prev != pair.phase {
				phaseChanged = true
				from := ""
				if had {
					from = prev
				}
				timeline.add(PhaseTransition{
					TimeNano: eNano,
					Item:     pair.id,
					From:     from,
					To:       pair.phase,
				})
				if had && emit {
					prevAt := itemEnter[pair.id]
					endNano := eNano
					if endNano < prevAt {
						endNano = prevAt
					}
					spans = append(spans, telemetry.Record{
						Kind:         "span",
						Name:         "item.phase",
						Item:         pair.id,
						StartNano:    prevAt,
						EndNano:      endNano,
						SpanID:       PhaseSpanID(roundID, pair.id, prevAt, prev),
						ParentSpanID: telemetry.ItemSpanID(roundID, pair.id),
						NamesParent:  true,
						Attrs: map[string]any{
							"factory.item.id":               pair.id,
							"factory.item.phase":            prev,
							"factory.item.next_phase":       pair.phase,
							"factory.item.phase.entry_seen": true,
							"factory.scope":                 "item",
						},
					})
				}
				itemPhase[pair.id] = pair.phase
				itemEnter[pair.id] = eNano
			}
		}
		if phaseChanged {
			newCounts := map[string]int{}
			for _, ph := range itemPhase {
				newCounts[ph]++
			}
			if emit {
				allPhases := map[string]bool{}
				for ph := range newCounts {
					allPhases[ph] = true
				}
				for ph := range phaseCounts {
					allPhases[ph] = true
				}
				sortedPhases := make([]string, 0, len(allPhases))
				for ph := range allPhases {
					sortedPhases = append(sortedPhases, ph)
				}
				sort.Strings(sortedPhases)
				for _, ph := range sortedPhases {
					if cnt := newCounts[ph]; cnt > 0 {
						metrics = append(metrics, gaugeMetricRecord("factory.items", eNano, cnt, map[string]any{
							"factory.item.phase": ph,
						}))
					} else if phaseCounts[ph] > 0 {
						metrics = append(metrics, gaugeMetricRecord("factory.items", eNano, 0, map[string]any{
							"factory.item.phase": ph,
						}))
					}
				}
			}
			phaseCounts = newCounts
		}

		// 2. Event-specific gauges and board logs (R3.AC3-AC4, R5-R7, R14).
		switch e.Type {
		case "log.opened":
			if emit {
				metrics = append(metrics,
					gaugeMetricRecord("factory.questions.blocking", eNano, 0, nil),
					gaugeMetricRecord("factory.questions.non_blocking", eNano, 0, nil),
				)
			}

		case "question.asked":
			num := dataInt64(ae.data, "number")
			blocking := dataBool(ae.data, "blocking")
			itemStr := derefStr(e.Item)
			asked[num] = askedInfo{item: itemStr, blocking: blocking, atNano: eNano}
			if blocking {
				openBlocking++
			} else {
				openNonBlocking++
			}
			if emit {
				if blocking {
					metrics = append(metrics, gaugeMetricRecord("factory.questions.blocking", eNano, openBlocking, nil))
				} else {
					metrics = append(metrics, gaugeMetricRecord("factory.questions.non_blocking", eNano, openNonBlocking, nil))
				}
				numStr := strconv.FormatInt(num, 10)
				rec := telemetry.Record{
					Kind:     "log",
					TimeNano: eNano,
					Item:     itemStr,
					Severity: "INFO",
					Body:     "question " + numStr,
					Attrs: map[string]any{
						"event.name":                   "operator.question",
						"operator.question.number":     numStr,
						"operator.question.blocking":   blocking,
						"operator.question.by_default": dataStr(ae.data, "default") != "",
					},
					Content: nonEmptyContent("operator.question.text", dataStr(ae.data, "question")),
				}
				enrichBoardLog(roundID, timeline, &rec)
				logs = append(logs, rec)
			}

		case "question.answered":
			num := dataInt64(ae.data, "number")
			info, hasAsked := asked[num]
			if hasAsked {
				if info.blocking && openBlocking > 0 {
					openBlocking--
				} else if !info.blocking && openNonBlocking > 0 {
					openNonBlocking--
				}
				delete(asked, num)
			}
			if emit {
				if hasAsked {
					if info.blocking {
						metrics = append(metrics, gaugeMetricRecord("factory.questions.blocking", eNano, openBlocking, nil))
					} else {
						metrics = append(metrics, gaugeMetricRecord("factory.questions.non_blocking", eNano, openNonBlocking, nil))
					}
				}
				numStr := strconv.FormatInt(num, 10)
				outcome := "as recommended"
				if dataBool(ae.data, "changed") {
					outcome = "changed"
				}
				attrs := map[string]any{
					"event.name":                "operator.decision",
					"operator.question.number":  numStr,
					"operator.decision.outcome": outcome,
				}
				if hasAsked {
					attrs["wait_seconds"] = nonNegWholeSec(eNano, info.atNano)
				}
				rec := telemetry.Record{
					Kind:     "log",
					TimeNano: eNano,
					Item:     info.item,
					Severity: "INFO",
					Body:     "decision of question " + numStr,
					Attrs:    attrs,
					Content:  nonEmptyContent("operator.decision.text", dataStr(ae.data, "answer")),
				}
				enrichBoardLog(roundID, timeline, &rec)
				logs = append(logs, rec)
			}

		case "decision":
			if emit {
				// Bare decisions carry no item (round trace), preserving 0.6.0 R5.AC11 parity.
				logs = append(logs, telemetry.Record{
					Kind:     "log",
					TimeNano: eNano,
					Item:     "",
					Severity: "INFO",
					Body:     "decision",
					Attrs: map[string]any{
						"event.name": "operator.decision",
					},
					Content: nonEmptyContent("operator.decision.text", dataStr(ae.data, "decision")),
				})
			}

		case "review.round":
			itemStr := derefStr(e.Item)
			roundNum := int(dataInt64(ae.data, "round"))
			if rawFindings, ok := ae.data["findings"].([]any); ok {
				for _, elem := range rawFindings {
					fm, ok := elem.(map[string]any)
					if !ok {
						continue
					}
					fid := dataStr(fm, "id")
					sev := dataStr(fm, "severity")
					owner := dataStr(fm, "owner")
					title := dataStr(fm, "title")
					openFindings[findingKey{item: itemStr, id: fid}] = openFinding{
						severity:   sev,
						owner:      owner,
						title:      title,
						round:      roundNum,
						openedNano: eNano,
					}
					if emit {
						logSev := "INFO"
						if sev == "blocker" || sev == "major" {
							logSev = "WARN"
						}
						rec := telemetry.Record{
							Kind:     "log",
							TimeNano: eNano,
							Item:     itemStr,
							Severity: logSev,
							Body:     "finding " + fid + " opened",
							Attrs: map[string]any{
								"event.name":              "review.finding.opened",
								"review.finding.id":       fid,
								"review.finding.severity": sev,
								"review.finding.owner":    owner,
								"review.finding.state":    "open",
								"review.round":            roundNum,
							},
							Content: nonEmptyContent("review.finding.text", title),
						}
						enrichBoardLog(roundID, timeline, &rec)
						logs = append(logs, rec)
					}
				}
			}
			for _, cid := range dataStrList(ae.data, "closes") {
				key := findingKey{item: itemStr, id: cid}
				of, ok := openFindings[key]
				delete(openFindings, key)
				if ok && emit {
					rec := telemetry.Record{
						Kind:     "log",
						TimeNano: eNano,
						Item:     itemStr,
						Severity: "INFO",
						Body:     "finding " + cid + " closed",
						Attrs: map[string]any{
							"event.name":                        "review.finding.closed",
							"review.finding.id":                 cid,
							"review.finding.severity":           of.severity,
							"review.finding.owner":              of.owner,
							"review.finding.state":              "closed",
							"review.round":                      of.round,
							"review.finding.resolution_seconds": nonNegWholeSec(eNano, of.openedNano),
						},
						Content: nonEmptyContent("review.finding.text", of.title),
					}
					enrichBoardLog(roundID, timeline, &rec)
					logs = append(logs, rec)
				}
			}

		case "finding.closed", "finding.left":
			itemStr := derefStr(e.Item)
			fid := dataStr(ae.data, "finding")
			key := findingKey{item: itemStr, id: fid}
			of, ok := openFindings[key]
			delete(openFindings, key)
			if ok && emit {
				stateVal := "closed"
				if e.Type == "finding.left" {
					stateVal = "left"
				}
				rec := telemetry.Record{
					Kind:     "log",
					TimeNano: eNano,
					Item:     itemStr,
					Severity: "INFO",
					Body:     "finding " + fid + " closed",
					Attrs: map[string]any{
						"event.name":                        "review.finding.closed",
						"review.finding.id":                 fid,
						"review.finding.severity":           of.severity,
						"review.finding.owner":              of.owner,
						"review.finding.state":              stateVal,
						"review.round":                      of.round,
						"review.finding.resolution_seconds": nonNegWholeSec(eNano, of.openedNano),
					},
					Content: nonEmptyContent("review.finding.text", of.title),
				}
				enrichBoardLog(roundID, timeline, &rec)
				logs = append(logs, rec)
			}

		case "signal":
			if emit {
				attrs := map[string]any{
					"event.name": "retro.signal",
					"retro.who":  e.Actor,
				}
				if src := dataStr(ae.data, "source"); src != "" {
					attrs["retro.source"] = src
				}
				logs = append(logs, telemetry.Record{
					Kind:     "log",
					TimeNano: eNano,
					Item:     "",
					Severity: "INFO",
					Body:     "signal from " + e.Actor,
					Attrs:    attrs,
					Content:  nonEmptyContent("retro.fact", dataStr(ae.data, "fact")),
				})
			}
		}
	}
	return timeline, spans, logs, metrics
}

// FoldTimeline reads board/events.jsonl strictly read-only and returns the
// append-only PhaseTimeline of normalized phase transitions.
func FoldTimeline(factoryDir string) *PhaseTimeline {
	applied := readAndApplyEvents(factoryDir)
	if len(applied) == 0 {
		return newPhaseTimeline()
	}
	tl, _, _, _ := foldApplied(applied, 0, "", false)
	return tl
}

func postLogRecords(ctx context.Context, cfg *telemetry.Config, records []telemetry.Record) error {
	if len(records) == 0 {
		return nil
	}
	var chunks [][]telemetry.OTLPLogRecord
	size := 0
	for _, rec := range records {
		weight := len(rec.Body)
		if weight > telemetry.MaxText {
			weight = telemetry.MaxText
		}
		for _, v := range rec.Content {
			if s, ok := v.(string); ok {
				n := len(s)
				if n > telemetry.MaxText {
					n = telemetry.MaxText
				}
				weight += n
			}
		}
		if len(chunks) == 0 || len(chunks[len(chunks)-1]) >= telemetry.BatchRecords || size+weight > telemetry.BatchBytes {
			chunks = append(chunks, []telemetry.OTLPLogRecord{})
			size = 0
		}
		chunks[len(chunks)-1] = append(chunks[len(chunks)-1], telemetry.ToLog(rec, cfg))
		size += weight
	}
	for _, chunk := range chunks {
		if detail := telemetry.Post(ctx, "logs", telemetry.Payload("logs", chunk, cfg), cfg); detail != "" {
			return errors.New(detail)
		}
	}
	return nil
}

func postMetricRecords(ctx context.Context, cfg *telemetry.Config, records []telemetry.Record) error {
	if len(records) == 0 {
		return nil
	}
	for start := 0; start < len(records); start += telemetry.BatchRecords {
		end := start + telemetry.BatchRecords
		if end > len(records) {
			end = len(records)
		}
		chunk := make([]telemetry.OTLPMetric, 0, end-start)
		for _, rec := range records[start:end] {
			chunk = append(chunk, telemetry.ToMetric(rec, cfg))
		}
		if detail := telemetry.Post(ctx, "metrics", telemetry.Payload("metrics", chunk, cfg), cfg); detail != "" {
			return errors.New(detail)
		}
	}
	return nil
}

func (eventSource) Export(ctx context.Context, pass *telemetry.ExportContext, _ bool) error {
	applied := readAndApplyEvents(pass.Config.Factory)
	if len(applied) == 0 {
		return nil
	}
	state, err := LoadLifecycle(pass.StateDir, true)
	if err != nil {
		return err
	}
	maxSeq := applied[len(applied)-1].event.Seq
	effectiveLastSeq := state.LastSeq
	if maxSeq < effectiveLastSeq {
		effectiveLastSeq = 0
	} else if maxSeq <= effectiveLastSeq {
		return nil
	}

	_, spans, logs, metrics := foldApplied(applied, effectiveLastSeq, pass.Config.RoundID, true)

	if len(spans) > 0 {
		if err := pass.PostRecords(ctx, spans, 0); err != nil {
			return err
		}
	}
	if err := postLogRecords(ctx, pass.Config, logs); err != nil {
		return err
	}
	if err := postMetricRecords(ctx, pass.Config, metrics); err != nil {
		return err
	}

	if len(spans) > 0 {
		pass.WidenTree(spans)
		if err := pass.SaveCursors(); err != nil {
			return err
		}
	}
	return UpdateLifecycle(pass.StateDir, func(s *LifecycleState) {
		s.LastSeq = maxSeq
	})
}
