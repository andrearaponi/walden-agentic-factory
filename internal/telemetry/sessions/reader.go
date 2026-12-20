package sessions

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

// ClaudeCostSnapshot carries the positive delta cost of an ended Claude Code
// session passed to RegisterResponseMetricsHook so factory-metrics-and-lifecycle
// can emit factory.cost.usd without editing this package.
type ClaudeCostSnapshot struct {
	Agent    string
	Item     string
	Mixed    bool
	WhenNano uint64
	Amount   float64
}

var (
	hooksMu             sync.Mutex
	phaseResolverHook   func(factoryDir string) func(item string, startNano uint64) string
	responseMetricsHook func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error)

	promptItemHeadRe = regexp.MustCompile(`^\s*Item ([A-Za-z0-9._-]+):`)
)

// RegisterPhaseResolver registers an optional hook called once per export pass
// to attach factory.item.phase to session spans of an item. Passing nil clears it.
func RegisterPhaseResolver(fn func(factoryDir string) func(item string, startNano uint64) string) {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	phaseResolverHook = fn
}

// RegisterResponseMetricsHook registers an optional hook called after
// pass.PostRecords succeeds for each session batch and closing-pass file.
// Passing nil clears it.
func RegisterResponseMetricsHook(fn func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (costAdded bool, err error)) {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	responseMetricsHook = fn
}

func snapshotHooks() (
	func(factoryDir string) func(item string, startNano uint64) string,
	func(ctx context.Context, pass *telemetry.ExportContext, records []telemetry.Record, endedClaude *ClaudeCostSnapshot) (bool, error),
) {
	hooksMu.Lock()
	defer hooksMu.Unlock()
	return phaseResolverHook, responseMetricsHook
}

// Context holds per-export-cycle metadata read once for every session file.
type Context struct {
	Full                 bool
	Cleaner              *telemetry.Cleaner
	RoundID              string
	RoundTrace           string
	RoundSpan            string
	Items                map[string]ItemInfo
	Roles                map[string]string
	Panes                map[string]string // historical TUI-only rounds
	launches             *launches
	factory, realFactory string
	PhaseAt              func(item string, startNano uint64) string
	Dispatches           []telemetry.Dispatch
}

// NewContext builds a Context for one export pass from cfg.
func NewContext(cfg *telemetry.Config) *Context {
	phaseHook, _ := snapshotHooks()
	var phaseAt func(item string, startNano uint64) string
	if phaseHook != nil {
		phaseAt = phaseHook(cfg.Factory)
	}
	c := &Context{
		Full:       cfg.CaptureFull,
		Cleaner:    cfg.Cleaner,
		RoundID:    cfg.RoundID,
		RoundTrace: telemetry.TraceID(cfg.RoundID, ""),
		RoundSpan:  telemetry.RoundSpanID(cfg.RoundID),
		Items:      ReadItems(cfg.Factory, cfg.RealFactory),
		Roles:      ReadRoles(cfg.Factory),
		PhaseAt:    phaseAt,
		Dispatches: []telemetry.Dispatch{},
	}
	c.readLaunches(cfg)
	return c
}

type callReading struct {
	dispatch []DispatchRun
	kind     *string
	skills   []string
}

type heldCall struct {
	id      string
	name    *string
	when    *big.Rat
	line    int64
	reading callReading
}

type heldResult struct {
	end     *big.Rat
	failure *FailureInfo
	text    string
}

type heldResponse struct {
	id       string
	first    int64
	begin    *big.Rat
	end      *big.Rat
	usage    map[string]any
	model    string
	calls    []heldCall
	results  map[string]heldResult
	names    map[string]bool
	thinking []string
	texts    []string
	prompt   *int64
}

type readerCheckpoint struct {
	offset      int64
	state       *SessionState
	recordCount int
}

// Reader incrementally parses lines from one pi or Claude Code session file,
// building telemetry.Record values in memory and updating SessionState.
type Reader struct {
	Ctx        *Context
	Path       string
	Kind       string
	Generation int
	S          *SessionState
	Session    string
	Records    []telemetry.Record
	Content    int

	held       *heldResponse
	checkpoint *readerCheckpoint
	args       map[string]string
	prompts    map[int64]string
}

// NewReader constructs a Reader for path starting from state.
func NewReader(ctx *Context, filePath, kind string, generation int, state *SessionState) *Reader {
	base := filepath.Base(filePath)
	stem := strings.TrimSuffix(base, ".jsonl")
	return &Reader{
		Ctx:        ctx,
		Path:       filePath,
		Kind:       kind,
		Generation: generation,
		S:          state,
		Session:    kind + "/" + stem,
		Records:    []telemetry.Record{},
		args:       map[string]string{},
		prompts:    map[int64]string{},
	}
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func optStrPtr(s string) *string {
	if s == "" {
		return nil
	}
	cp := s
	return &cp
}

// Feed parses one complete newline-terminated JSONL line starting at byte offset start.
func (r *Reader) Feed(start int64, raw []byte) {
	obj, ok := parseJSONLine(raw)
	if !ok {
		return
	}
	if r.Kind == "claude" {
		if side, _ := obj["isSidechain"].(bool); side {
			return
		}
	}
	var moment *big.Rat
	if ts, ok := obj["timestamp"].(string); ok {
		if m, valid := ParseISOSeconds(ts); valid {
			moment = m
		}
	}
	queued := false
	if r.Kind == "claude" {
		_, queued = QueuedPromptText(obj)
	}
	if moment != nil && !queued && r.S.First == nil {
		r.S.First = strPtr(FormatDecimal(moment))
	}
	if r.Kind == "pi" {
		r.piLine(start, obj, moment)
	} else {
		r.claudeLine(start, obj, moment)
	}
	if moment != nil && !queued {
		formatted := FormatDecimal(moment)
		r.S.Time = &formatted
	}
}

func (r *Reader) piLine(start int64, obj map[string]any, moment *big.Rat) {
	evType, _ := obj["type"].(string)
	switch evType {
	case "session":
		if id, ok := parseNonEmptyStr(obj["id"]); ok {
			r.S.Conversation = strPtr(id)
		}
		if cwd, ok := parseNonEmptyStr(obj["cwd"]); ok {
			r.S.Cwd = strPtr(cwd)
		}
	case "session_info":
		if name, ok := parseNonEmptyStr(obj["name"]); ok {
			r.S.Agent = strPtr(name)
		}
	case "model_change":
		if mid, ok := parseNonEmptyStr(obj["modelId"]); ok {
			r.S.Model = strPtr(mid)
			r.S.CModel = strPtr(mid)
		}
		if prov, ok := parseNonEmptyStr(obj["provider"]); ok {
			r.S.Provider = strPtr(prov)
		}
	case "compaction":
		entryID, _ := parseNonEmptyStr(obj["id"])
		usage, _ := obj["usage"].(map[string]any)
		r.compaction(start, entryID, usage, moment, obj["tokensBefore"], nil, nil)
	case "message":
		msg, ok := obj["message"].(map[string]any)
		if !ok {
			return
		}
		role, _ := msg["role"].(string)
		switch role {
		case "user":
			r.CompleteTurn()
			when, ok := ParseMSSeconds(msg["timestamp"])
			if !ok {
				when = moment
			}
			text, _ := textParts(msg["content"])
			r.prompt(start, text, when, false)
			if sk := SkillPromptName(text); sk != "" {
				r.S.Skill = strPtr(sk)
			} else {
				r.S.Skill = nil
			}
		case "assistant":
			r.CompleteTurn()
			r.piResponse(start, obj, msg, moment)
		case "toolResult":
			r.piResult(msg, moment)
		}
	}
}

func (r *Reader) claudeLine(start int64, obj map[string]any, moment *big.Rat) {
	if sid, ok := parseNonEmptyStr(obj["sessionId"]); ok {
		r.S.Conversation = strPtr(sid)
	}
	if an, ok := parseNonEmptyStr(obj["agentName"]); ok {
		r.S.Agent = strPtr(an)
	}
	if cwd, ok := parseNonEmptyStr(obj["cwd"]); ok {
		r.S.Cwd = strPtr(cwd)
	}
	evType, _ := obj["type"].(string)
	msg, _ := obj["message"].(map[string]any)
	switch {
	case evType == "assistant" && msg != nil:
		r.claudePart(start, msg, moment)
	case evType == "user" && msg != nil:
		content := msg["content"]
		var results []map[string]any
		if list, ok := content.([]any); ok {
			for _, elem := range list {
				if pm, ok := elem.(map[string]any); ok && pm["type"] == "tool_result" {
					results = append(results, pm)
				}
			}
		}
		if len(results) > 0 {
			r.S.Prompt = nil
			r.S.Skill = nil
			for _, part := range results {
				r.claudeResult(part, moment)
			}
			return
		}
		isPrompt := false
		if _, ok := content.(string); ok {
			isPrompt = true
		} else if list, ok := content.([]any); ok {
			for _, elem := range list {
				if pm, ok := elem.(map[string]any); ok && pm["type"] == "text" {
					isPrompt = true
					break
				}
			}
		}
		if isPrompt {
			r.TakeQueued()
			r.FinalizeHeld()
			r.CompleteTurn()
			text, _ := textParts(content)
			summary, _ := obj["isCompactSummary"].(bool)
			r.prompt(start, text, moment, summary)
		}
	case evType == "system" && obj["subtype"] == "compact_boundary":
		meta, _ := obj["compactMetadata"].(map[string]any)
		if meta == nil {
			meta = map[string]any{}
		}
		entryID, _ := parseNonEmptyStr(obj["uuid"])
		r.compaction(start, entryID, nil, moment, meta["preTokens"], meta["postTokens"], meta["durationMs"])
	case evType == "cost-state":
		if num, ok := obj["totalCostUSD"].(json.Number); ok {
			if _, valid := parseFiniteNumber(num); valid {
				s := string(num)
				r.S.Cost = &s
			} else {
				r.S.Cost = nil
			}
		} else {
			r.S.Cost = nil
		}
	default:
		if qtext, ok := QueuedPromptText(obj); ok {
			r.queue(start, qtext, moment)
		}
	}
}

// ---------------------------------------------------------------- prompts and items

func (r *Reader) prompt(start int64, text string, when *big.Rat, summary bool) {
	if !summary {
		moment := when
		if moment == nil {
			moment, _ = ParseDecimal(r.S.Time)
		}
		if nanos, ok := RatToNanos(moment); ok {
			r.S.Asked = &AskEntry{
				Digest:   telemetry.SHA(strings.TrimSpace(text), 16),
				TimeNano: nanos,
			}
		} else {
			r.S.Asked = nil
		}
	}
	if item := r.promptItem(text); item != "" {
		r.S.Item = strPtr(item)
	}
	off := start
	r.S.Prompt = &off
	r.S.Skill = nil
	if r.Ctx.Full {
		r.prompts = map[int64]string{start: telemetry.TruncateUTF8(text, MaxKept)}
	}
}

func (r *Reader) queue(start int64, text string, when *big.Rat) {
	moment := when
	if moment == nil {
		moment, _ = ParseDecimal(r.S.Time)
	}
	var tsPtr *uint64
	if nanos, ok := RatToNanos(moment); ok {
		tsPtr = &nanos
	}
	itemPtr := optStrPtr(r.promptItem(text))
	r.S.Queued = append(r.S.Queued, QueuedPrompt{
		Offset:   start,
		TimeNano: tsPtr,
		Digest:   telemetry.SHA(strings.TrimSpace(text), 16),
		Item:     itemPtr,
	})
	if len(r.S.Queued) > MaxQueued {
		r.S.Queued = append([]QueuedPrompt(nil), r.S.Queued[len(r.S.Queued)-MaxQueued:]...)
	}
}

// TakeQueued applies deferred queued prompts in order before the next prompt,
// next response, or closing pass.
func (r *Reader) TakeQueued() {
	queued := r.S.Queued
	r.S.Queued = []QueuedPrompt{}
	for _, q := range queued {
		r.FinalizeHeld()
		r.CompleteTurn()
		if q.Item != nil && *q.Item != "" {
			r.S.Item = cloneStrPtr(q.Item)
		}
		off := q.Offset
		r.S.Prompt = &off
		r.S.Skill = nil
		if q.TimeNano != nil {
			r.S.Asked = &AskEntry{Digest: q.Digest, TimeNano: *q.TimeNano}
		} else {
			r.S.Asked = nil
		}
	}
}

func matchPromptItem(items map[string]ItemInfo, text string) string {
	if m := promptItemHeadRe.FindStringSubmatch(text); m != nil {
		if _, ok := items[m[1]]; ok {
			return m[1]
		}
	}
	var found []string
	for id := range items {
		needle := "board/" + id + "-"
		pos := 0
		for pos < len(text) {
			idx := strings.Index(text[pos:], needle)
			if idx < 0 {
				break
			}
			abs := pos + idx
			if abs == 0 || !isIDChar(text[abs-1]) {
				found = append(found, id)
				break
			}
			pos = abs + 1
		}
	}
	if len(found) == 1 {
		return found[0]
	}
	return ""
}

func chooseItem(items map[string]ItemInfo, stickyItem, agent string, names map[string]bool) (item, source string) {
	if stickyItem != "" {
		if _, ok := items[stickyItem]; ok {
			return stickyItem, "prompt"
		}
	}
	if len(names) > 0 {
		var wanted []string
		for id, info := range items {
			for wt := range info.Worktrees {
				if names[wt] {
					wanted = append(wanted, id)
					break
				}
			}
		}
		if len(wanted) == 1 {
			return wanted[0], "path"
		}
	}
	if agent != "" {
		var held []string
		for id, info := range items {
			if info.Holder == agent {
				held = append(held, id)
			}
		}
		if len(held) == 1 {
			return held[0], "holder"
		}
	}
	return "", ""
}

func (r *Reader) promptItem(text string) string {
	return matchPromptItem(r.Ctx.Items, text)
}

func (r *Reader) choose(names map[string]bool) (item, source string) {
	return chooseItem(r.Ctx.Items, r.S.itemString(), r.S.agentString(), names)
}

// ---------------------------------------------------------------- records, turns, sessions

func (r *Reader) agentAttrs() map[string]any {
	attrs := map[string]any{"agent.kind": r.Kind}
	if name := r.S.agentString(); name != "" {
		attrs["agent.name"] = name
		attrs["gen_ai.agent.name"] = name
		if l, ok := r.receivingLaunch(); ok {
			attrs["agent.role"], attrs["agent.pane"] = l.Role, l.Address
		} else if r.Ctx.launches == nil {
			if role, ok := r.Ctx.Roles[name]; ok {
				attrs["agent.role"] = role
			}
			if pane, ok := r.Ctx.Panes[name]; ok {
				attrs["agent.pane"] = pane
			}
		}
	}
	return attrs
}

func mergeAttrs(dst, src map[string]any) {
	for k, v := range src {
		dst[k] = v
	}
}

func itemAttrs(item, source string) map[string]any {
	if item == "" {
		return nil
	}
	return map[string]any{
		"factory.item.id":     item,
		"factory.item.source": source,
	}
}

func (r *Reader) scope(item string, names map[string]bool) string {
	if item != "" {
		return "item"
	}
	role := r.Ctx.Roles[r.S.agentString()]
	if l, ok := r.receivingLaunch(); ok {
		role = l.Role
	}
	if r.S.agentString() != "" && role == "tester" {
		return "integration"
	}
	if names != nil && names["_integration"] {
		return "integration"
	}
	return "round"
}

func (r *Reader) spanID(name, key string) string {
	return telemetry.SHA(name+"\x00"+r.Session+"\x00"+key, 16)
}

func (r *Reader) sessionSpan(key string) string {
	return r.spanID("agent.session", fmt.Sprintf("%s\x00%d", key, r.S.Stretch[key]))
}

func (r *Reader) openSession(item string) *OpenSession {
	entry, ok := r.S.Traces[item]
	if !ok {
		entry = &OpenSession{
			Asks:   []AskEntry{},
			Skills: []string{},
		}
		r.S.Traces[item] = entry
	}
	return entry
}

func (r *Reader) inSession(item string, startNano, endNano uint64) string {
	entry := r.openSession(item)
	if entry.Start == nil || startNano < *entry.Start {
		s := startNano
		entry.Start = &s
	}
	if entry.End == nil || endNano > *entry.End {
		e := endNano
		entry.End = &e
	}
	return r.sessionSpan(item)
}

func (r *Reader) sessionLinks(asks []AskEntry, dispatches []telemetry.Dispatch) []telemetry.Link {
	agent := r.S.agentString()
	if agent == "" {
		return nil
	}
	var firstMS, lastMS uint64
	if r.Ctx.launches != nil {
		l, ok := r.receivingLaunch()
		if !ok {
			return nil
		}
		firstMS, lastMS = l.CreatedMS, l.FinishedMS
		agent = launchKey(l)
	}
	var links []telemetry.Link
	seen := map[string]bool{}
	for _, ask := range asks {
		var ran []telemetry.Dispatch
		for _, d := range dispatches {
			// A later pass may have learned the end of a previously open
			// launch. Do not extend a dispatch into a replacement's time.
			if d.Agent != agent || d.StartNano/1_000_000 < firstMS || (lastMS != 0 && d.EndNano/1_000_000 > lastMS) {
				continue
			}
			if d.StartNano <= ask.TimeNano && ask.TimeNano <= d.EndNano {
				ran = append(ran, d)
			}
		}
		if len(ran) == 0 {
			continue
		}
		same := map[string]telemetry.Dispatch{}
		for _, d := range ran {
			if d.Digest != "" && d.Digest == ask.Digest {
				same[d.SpanID] = d
			}
		}
		var chosen telemetry.Dispatch
		if len(same) == 1 {
			for _, d := range same {
				chosen = d
			}
		} else {
			chosen = ran[0]
			for _, d := range ran[1:] {
				if d.StartNano > chosen.StartNano {
					chosen = d
				}
			}
		}
		if !seen[chosen.SpanID] {
			seen[chosen.SpanID] = true
			links = append(links, telemetry.Link{TraceID: chosen.TraceID, SpanID: chosen.SpanID})
		}
	}
	return links
}

// CloseSessions emits one agent.session span per open trace in sorted key order,
// increments each trace's stretch counter, and clears S.Traces.
func (r *Reader) CloseSessions(dispatches []telemetry.Dispatch) {
	keys := make([]string, 0, len(r.S.Traces))
	for k := range r.S.Traces {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		entry := r.S.Traces[key]
		if entry == nil || entry.Start == nil || entry.End == nil {
			continue
		}
		attrs := map[string]any{}
		if r.S.Conversation != nil && *r.S.Conversation != "" {
			attrs["gen_ai.conversation.id"] = *r.S.Conversation
		}
		if key != "" {
			attrs["factory.item.id"] = key
		}
		mergeAttrs(attrs, r.agentAttrs())
		attrs["factory.scope"] = r.scope(key, nil)
		if len(entry.Skills) > 0 {
			attrs["factory.skills.loaded"] = strings.Join(entry.Skills, ",")
		}
		parent := r.Ctx.RoundSpan
		if key != "" {
			parent = telemetry.ItemSpanID(r.Ctx.RoundID, key)
		}
		r.addNanos("agent.session", r.sessionSpan(key), parent, key,
			*entry.Start, *entry.End, "", "", attrs, nil,
			r.sessionLinks(entry.Asks, dispatches))
		r.S.Stretch[key] = r.S.Stretch[key] + 1
	}
	r.S.Traces = map[string]*OpenSession{}
}

func (r *Reader) times(start, end *big.Rat) (uint64, uint64, bool) {
	if start == nil {
		start = end
	}
	if end == nil {
		end = start
	}
	if start == nil {
		t, ok := ParseDecimal(r.S.Time)
		if !ok {
			return 0, 0, false
		}
		start = t
		end = t
	}
	if start.Cmp(end) > 0 {
		start = end
	}
	first, ok1 := RatToNanos(start)
	last, ok2 := RatToNanos(end)
	if !ok1 || !ok2 {
		return 0, 0, false
	}
	return first, last, true
}

func (r *Reader) add(name, spanID, parent, item string, start, end *big.Rat, status, statusMsg string, attrs, content map[string]any, links []telemetry.Link) (uint64, uint64, bool) {
	s, e, ok := r.times(start, end)
	if !ok {
		return 0, 0, false
	}
	r.addNanos(name, spanID, parent, item, s, e, status, statusMsg, attrs, content, links)
	return s, e, true
}

func (r *Reader) addNanos(name, spanID, parent, item string, startNano, endNano uint64, status, statusMsg string, attrs, content map[string]any, links []telemetry.Link) {
	if item != "" && r.Ctx.PhaseAt != nil {
		if phase := r.Ctx.PhaseAt(item, startNano); phase != "" {
			attrs["factory.item.phase"] = phase
		}
	}
	filtered := map[string]any{}
	if r.Ctx.Full {
		for k, v := range content {
			if s, ok := v.(string); ok && s != "" {
				filtered[k] = s
				n := len(s)
				if n > telemetry.MaxText {
					n = telemetry.MaxText
				}
				r.Content += n
			}
		}
	}
	r.Records = append(r.Records, telemetry.Record{
		Kind:          "span",
		Name:          name,
		Item:          item,
		StartNano:     startNano,
		EndNano:       endNano,
		SpanID:        spanID,
		ParentSpanID:  parent,
		NamesParent:   parent != "",
		Status:        status,
		StatusMessage: statusMsg,
		Attrs:         attrs,
		Content:       filtered,
		Links:         links,
	})
}

func setTokens(attrs map[string]any, inp, out, read, write any) {
	iVal := parseTokens(inp)
	oVal := parseTokens(out)
	rVal := parseTokens(read)
	wVal := parseTokens(write)
	attrs["gen_ai.usage.input_tokens"] = iVal + rVal + wVal
	attrs["gen_ai.usage.output_tokens"] = oVal
	attrs["gen_ai.usage.cache_read.input_tokens"] = rVal
	attrs["gen_ai.usage.cache_creation.input_tokens"] = wVal
}

func setPiCost(attrs map[string]any, usage map[string]any) {
	raw := usage["cost"]
	if m, ok := raw.(map[string]any); ok {
		raw = m["total"]
	}
	num, ok := parseFiniteNumber(raw)
	if !ok {
		return
	}
	f, _ := num.Float64()
	if !math.IsNaN(f) && !math.IsInf(f, 0) {
		attrs["factory.cost.estimated_usd"] = f
	}
}

func (r *Reader) emitResponse(rid string, attrs map[string]any, start, end *big.Rat, item, source, scope string, content map[string]any, failure *ModelFailureInfo, skill string) string {
	turnSpan := r.spanID("agent.turn", rid)
	asked := r.S.Asked
	r.S.Asked = nil
	if asked != nil {
		sess := r.openSession(item)
		sess.Asks = append(sess.Asks, *asked)
		if len(sess.Asks) > MaxAsks {
			sess.Asks = append([]AskEntry(nil), sess.Asks[len(sess.Asks)-MaxAsks:]...)
		}
	}
	mergeAttrs(attrs, r.agentAttrs())
	mergeAttrs(attrs, itemAttrs(item, source))
	attrs["factory.scope"] = scope
	status := ""
	statusMsg := ""
	if failure != nil {
		attrs["error.type"] = failure.Type
		status = "error"
		statusMsg = failure.Message
	}
	sNano, eNano, ok := r.add("gen_ai.chat", r.spanID("gen_ai.chat", rid), turnSpan, item, start, end, status, statusMsg, attrs, content, nil)
	skills := []string{}
	if skill != "" {
		skills = []string{skill}
	}
	var startPtr, endPtr *uint64
	if ok {
		sCopy, eCopy := sNano, eNano
		startPtr, endPtr = &sCopy, &eCopy
	}
	r.S.Turn = &OpenTurn{
		ID:     rid,
		Span:   turnSpan,
		Item:   optStrPtr(item),
		Source: optStrPtr(source),
		Scope:  scope,
		Start:  startPtr,
		End:    endPtr,
		Skills: skills,
	}
	return turnSpan
}

func (r *Reader) widenTurn(parentSpan string, startNano, endNano uint64) {
	turn := r.S.Turn
	if turn == nil || turn.Span != parentSpan {
		return
	}
	if turn.Start == nil || startNano < *turn.Start {
		s := startNano
		turn.Start = &s
	}
	if turn.End == nil || endNano > *turn.End {
		e := endNano
		turn.End = &e
	}
}

// CompleteTurn closes any open agent.turn, drops its unresolved pending calls,
// emits the agent.turn span, and widens its open agent.session trace.
func (r *Reader) CompleteTurn() {
	turn := r.S.Turn
	if turn == nil {
		return
	}
	r.S.Turn = nil
	keptCalls := make([]PendingCall, 0, len(r.S.Calls))
	for _, c := range r.S.Calls {
		if c.Parent != turn.Span {
			keptCalls = append(keptCalls, c)
		}
	}
	r.S.Calls = keptCalls
	if turn.Start == nil || turn.End == nil {
		return
	}
	item := derefStr(turn.Item)
	source := derefStr(turn.Source)
	attrs := map[string]any{}
	if r.S.Conversation != nil && *r.S.Conversation != "" {
		attrs["gen_ai.conversation.id"] = *r.S.Conversation
	}
	mergeAttrs(attrs, r.agentAttrs())
	mergeAttrs(attrs, itemAttrs(item, source))
	attrs["factory.scope"] = turn.Scope
	if len(turn.Skills) > 0 {
		attrs["factory.skills.loaded"] = strings.Join(turn.Skills, ",")
	}
	var links []telemetry.Link
	if item != "" {
		links = []telemetry.Link{{TraceID: r.Ctx.RoundTrace, SpanID: r.Ctx.RoundSpan}}
	}
	parent := r.inSession(item, *turn.Start, *turn.End)
	r.addNanos("agent.turn", turn.Span, parent, item, *turn.Start, *turn.End, "", "", attrs, nil, links)
	sess := r.openSession(item)
	sess.Skills = mergeSkills(sess.Skills, turn.Skills, MaxSkills)
}

func (r *Reader) compaction(start int64, entryID string, usage map[string]any, moment *big.Rat, before, after, duration any) {
	item, source := r.choose(nil)
	if entryID == "" {
		entryID = fmt.Sprintf("@%d:%d", r.Generation, start)
	}
	attrs := map[string]any{"gen_ai.operation.name": "compaction"}
	if r.S.Conversation != nil && *r.S.Conversation != "" {
		attrs["gen_ai.conversation.id"] = *r.S.Conversation
	}
	if r.S.CModel != nil && *r.S.CModel != "" {
		attrs["gen_ai.request.model"] = *r.S.CModel
	}
	if n, ok := parseCount(before); ok {
		attrs["factory.compaction.tokens_before"] = n
	}
	if n, ok := parseCount(after); ok {
		attrs["factory.compaction.tokens_after"] = n
	}
	if usage != nil {
		setTokens(attrs, usage["input"], usage["output"], usage["cacheRead"], usage["cacheWrite"])
		setPiCost(attrs, usage)
	}
	mergeAttrs(attrs, r.agentAttrs())
	mergeAttrs(attrs, itemAttrs(item, source))
	attrs["factory.scope"] = r.scope(item, nil)

	end := moment
	if end == nil {
		end, _ = ParseDecimal(r.S.Time)
	}
	begin, _ := ParseDecimal(r.S.Time)
	if dur, ok := parseCount(duration); ok && end != nil {
		sub := new(big.Rat).Sub(end, big.NewRat(dur, 1000))
		if sub.Sign() < 0 {
			begin = big.NewRat(0, 1)
		} else {
			begin = sub
		}
	}
	sNano, eNano, ok := r.times(begin, end)
	if ok {
		parent := r.inSession(item, sNano, eNano)
		r.addNanos("agent.compaction", r.spanID("agent.compaction", entryID), parent, item, sNano, eNano, "", "", attrs, nil, nil)
	}
}

// ---------------------------------------------------------------- tool calls

func (r *Reader) readCall(name string, rawArgs any) callReading {
	argsMap, _ := rawArgs.(map[string]any)
	var cmd any
	if argsMap != nil {
		cmd = argsMap["command"]
	}
	shell := name == shellToolName(r.Kind)
	var tokens []string
	if shell {
		tokens = CommandTokens(cmd)
	}
	var kindPtr *string
	if shell {
		k := CommandKind(tokens)
		kindPtr = &k
	}
	return callReading{
		dispatch: dispatchRuns(tokens, r.S.cwdString(), r.Ctx.factory, r.Ctx.realFactory),
		kind:     kindPtr,
		skills:   CallSkills(r.Kind, name, argsMap, tokens),
	}
}

func (r *Reader) pending(callID, name, parent, item, source, scope string, when *big.Rat, line int64, reading callReading) PendingCall {
	var startPtr *string
	if when != nil {
		s := FormatDecimal(when)
		startPtr = &s
	}
	runs := reading.dispatch
	if runs == nil {
		runs = []DispatchRun{}
	}
	skills := reading.skills
	if skills == nil {
		skills = []string{}
	}
	return PendingCall{
		ID:       callID,
		Parent:   parent,
		Item:     optStrPtr(item),
		Source:   optStrPtr(source),
		Scope:    scope,
		Name:     optStrPtr(name),
		Start:    startPtr,
		Line:     line,
		Dispatch: runs,
		Kind:     cloneStrPtr(reading.kind),
		Skills:   skills,
	}
}

func (r *Reader) pend(call PendingCall) {
	kept := make([]PendingCall, 0, len(r.S.Calls)+1)
	for _, c := range r.S.Calls {
		if c.ID != call.ID {
			kept = append(kept, c)
		}
	}
	kept = append(kept, call)
	if len(kept) > MaxCalls {
		kept = append([]PendingCall(nil), kept[len(kept)-MaxCalls:]...)
	}
	r.S.Calls = kept
}

func (r *Reader) popCall(callID string) *PendingCall {
	for i := len(r.S.Calls) - 1; i >= 0; i-- {
		if r.S.Calls[i].ID == callID {
			found := r.S.Calls[i]
			r.S.Calls = append(r.S.Calls[:i], r.S.Calls[i+1:]...)
			return &found
		}
	}
	return nil
}

func (r *Reader) reread(offset int64) (map[string]any, bool) {
	f, err := os.Open(r.Path)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return nil, false
	}
	br := bufio.NewReaderSize(f, 64*1024)
	line, err := br.ReadBytes('\n')
	if len(line) == 0 || line[len(line)-1] != '\n' {
		return nil, false
	}
	return parseJSONLine(line)
}

func (r *Reader) callArguments(call PendingCall) string {
	if cached, ok := r.args[call.ID]; ok {
		return cached
	}
	obj, ok := r.reread(call.Line)
	if !ok {
		return ""
	}
	msg, _ := obj["message"].(map[string]any)
	if msg == nil {
		return ""
	}
	var partType, argKey string
	if r.Kind == "pi" {
		if obj["type"] != "message" || msg["role"] != "assistant" {
			return ""
		}
		partType, argKey = "toolCall", "arguments"
	} else {
		if obj["type"] != "assistant" {
			return ""
		}
		partType, argKey = "tool_use", "input"
	}
	parts, _ := msg["content"].([]any)
	for _, elem := range parts {
		pm, ok := elem.(map[string]any)
		if !ok || pm["type"] != partType || pm["id"] != call.ID {
			continue
		}
		if val, exists := pm[argKey]; exists {
			if b, err := telemetry.MarshalJSONNoEscape(val); err == nil {
				return string(b)
			}
		}
		return ""
	}
	return ""
}

func (r *Reader) promptText(offset int64) string {
	if cached, ok := r.prompts[offset]; ok {
		return cached
	}
	obj, ok := r.reread(offset)
	if !ok {
		return ""
	}
	if r.Kind == "claude" {
		if qtext, ok := QueuedPromptText(obj); ok {
			if side, _ := obj["isSidechain"].(bool); side {
				return ""
			}
			return qtext
		}
	}
	msg, _ := obj["message"].(map[string]any)
	if msg == nil {
		return ""
	}
	if r.Kind == "pi" {
		if obj["type"] != "message" || msg["role"] != "user" {
			return ""
		}
		t, _ := textParts(msg["content"])
		return t
	}
	if obj["type"] != "user" {
		return ""
	}
	if side, _ := obj["isSidechain"].(bool); side {
		return ""
	}
	if list, ok := msg["content"].([]any); ok {
		for _, elem := range list {
			if pm, ok := elem.(map[string]any); ok && pm["type"] == "tool_result" {
				return ""
			}
		}
	}
	t, _ := textParts(msg["content"])
	return t
}

func (r *Reader) failure(name string, content any) FailureInfo {
	text, _ := textParts(content)
	var cleaner *telemetry.Cleaner
	if r.Ctx.Full {
		cleaner = r.Ctx.Cleaner
	}
	return ToolFailure(r.Kind, name, text, cleaner)
}

func (r *Reader) emitCall(call PendingCall, end *big.Rat, failure *FailureInfo, text string, durationMS int64) {
	var start *big.Rat
	if r.Kind == "pi" {
		if end != nil {
			sub := new(big.Rat).Sub(end, big.NewRat(durationMS, 1000))
			if sub.Sign() < 0 {
				start = big.NewRat(0, 1)
			} else {
				start = sub
			}
		}
	} else {
		start, _ = ParseDecimal(call.Start)
	}
	item := derefStr(call.Item)
	source := derefStr(call.Source)
	callName := derefStr(call.Name)
	attrs := map[string]any{
		"gen_ai.operation.name": "execute_tool",
		"gen_ai.tool.call.id":   call.ID,
	}
	if callName != "" {
		attrs["gen_ai.tool.name"] = callName
	}
	mergeAttrs(attrs, r.agentAttrs())
	mergeAttrs(attrs, itemAttrs(item, source))
	attrs["factory.scope"] = call.Scope
	if callName == shellToolName(r.Kind) {
		k := derefStr(call.Kind)
		if k == "" {
			k = "other"
		}
		attrs["factory.cmd.kind"] = k
	}
	if len(call.Skills) > 0 {
		attrs["factory.skill.name"] = call.Skills[0]
	}
	status := ""
	statusMsg := ""
	if failure != nil {
		attrs["error.type"] = failure.Type
		attrs["factory.tool.timed_out"] = failure.Type == "command_timeout"
		if failure.Code != nil {
			attrs["process.exit_code"] = *failure.Code
		}
		status = "error"
		statusMsg = failure.Message
	}
	var content map[string]any
	if r.Ctx.Full {
		content = map[string]any{
			"gen_ai.tool.call.arguments": r.callArguments(call),
			"gen_ai.tool.call.result":    text,
		}
	}
	spanID := r.spanID("agent.tool_call", call.ID)
	sNano, eNano, ok := r.add("agent.tool_call", spanID, call.Parent, item, start, end, status, statusMsg, attrs, content, nil)
	if !ok {
		return
	}
	r.widenTurn(call.Parent, sNano, eNano)
	if r.S.Turn != nil && r.S.Turn.Span == call.Parent {
		r.S.Turn.Skills = mergeSkills(r.S.Turn.Skills, call.Skills, MaxSkills)
	}
	if failure == nil && len(call.Dispatch) > 0 {
		trace := telemetry.TraceID(r.Ctx.RoundID, item)
		dispatches := make([]telemetry.Dispatch, 0, len(call.Dispatch))
		for _, run := range call.Dispatch {
			key := r.Ctx.dispatchKey(run, sNano, eNano)
			if key == "" {
				continue
			}
			dispatches = append(dispatches, telemetry.Dispatch{
				Agent:     key,
				Digest:    run.Digest,
				StartNano: sNano,
				EndNano:   eNano,
				TraceID:   trace,
				SpanID:    spanID,
			})
		}
		r.Records[len(r.Records)-1].Dispatches = dispatches
		r.Ctx.Dispatches = append(r.Ctx.Dispatches, dispatches...)
	}
}

// ---------------------------------------------------------------- pi

func (r *Reader) piResponse(start int64, obj, msg map[string]any, moment *big.Rat) {
	rid, ok := parseNonEmptyStr(obj["id"])
	if !ok {
		rid = fmt.Sprintf("@%d:%d", r.Generation, start)
	}
	parts, _ := msg["content"].([]any)
	type piCallItem struct {
		id      string
		name    string
		when    *big.Rat
		reading callReading
	}
	var calls []piCallItem
	names := map[string]bool{}
	var thinking, texts []string
	for _, elem := range parts {
		pm, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		pType, _ := pm["type"].(string)
		switch pType {
		case "toolCall":
			cid, ok := parseNonEmptyStr(pm["id"])
			if !ok {
				continue
			}
			if argVal, hasArg := pm["arguments"]; hasArg {
				if b, err := telemetry.MarshalJSONNoEscape(argVal); err == nil {
					argText := string(b)
					if argText != "" {
						for _, wt := range extractWorktreeNames(argText) {
							names[wt] = true
						}
						if r.Ctx.Full {
							r.args[cid] = telemetry.TruncateUTF8(argText, MaxKept)
						}
					}
				}
			}
			cname, _ := parseNonEmptyStr(pm["name"])
			calls = append(calls, piCallItem{
				id:      cid,
				name:    cname,
				when:    moment,
				reading: r.readCall(cname, pm["arguments"]),
			})
		case "thinking":
			if r.Ctx.Full {
				if t, ok := pm["thinking"].(string); ok {
					thinking = append(thinking, t)
				}
			}
		case "text":
			if r.Ctx.Full {
				if t, ok := pm["text"].(string); ok {
					texts = append(texts, t)
				}
			}
		}
	}

	item, source := r.choose(names)
	usage, _ := msg["usage"].(map[string]any)
	if usage == nil {
		usage = map[string]any{}
	}
	attrs := map[string]any{"gen_ai.operation.name": "chat"}
	provider, _ := parseNonEmptyStr(msg["provider"])
	if provider == "" {
		provider = derefStr(r.S.Provider)
	}
	model, _ := parseNonEmptyStr(msg["model"])
	if model == "" {
		model = derefStr(r.S.Model)
	}
	if model != "" {
		r.S.CModel = strPtr(model)
	}
	if provider != "" {
		attrs["gen_ai.provider.name"] = provider
	}
	if model != "" {
		attrs["gen_ai.request.model"] = model
	}
	if rm, ok := parseNonEmptyStr(msg["responseModel"]); ok {
		attrs["gen_ai.response.model"] = rm
	} else if model != "" {
		attrs["gen_ai.response.model"] = model
		attrs["factory.model.inferred"] = true
	}
	respID, _ := parseNonEmptyStr(msg["responseId"])
	if respID != "" {
		attrs["gen_ai.response.id"] = respID
	}
	if r.S.Conversation != nil && *r.S.Conversation != "" {
		attrs["gen_ai.conversation.id"] = *r.S.Conversation
	}
	setTokens(attrs, usage["input"], usage["output"], usage["cacheRead"], usage["cacheWrite"])
	setPiCost(attrs, usage)

	begin, ok := ParseMSSeconds(msg["timestamp"])
	if !ok {
		if moment != nil {
			begin = moment
		} else {
			begin, _ = ParseDecimal(r.S.Time)
		}
	}
	dur, ok := parseCount(msg["durationMs"])
	if !ok || dur < 0 {
		dur = 0
	}
	var end *big.Rat
	if begin != nil {
		end = new(big.Rat).Add(begin, big.NewRat(dur, 1000))
	}
	contentTexts := r.turnContent(r.S.Prompt, thinking, texts)
	skill := derefStr(r.S.Skill)
	r.S.Prompt = nil
	r.S.Skill = nil
	sc := r.scope(item, names)
	stopReason, _ := msg["stopReason"].(string)
	var cleaner *telemetry.Cleaner
	if r.Ctx.Full {
		cleaner = r.Ctx.Cleaner
	}
	failure := ModelFailure(stopReason, usage["output"], respID, msg["errorMessage"], cleaner)
	turnSpan := r.emitResponse(rid, attrs, begin, end, item, source, sc, contentTexts, failure, skill)
	for _, c := range calls {
		w := c.when
		if w == nil {
			w, _ = ParseDecimal(r.S.Time)
		}
		r.pend(r.pending(c.id, c.name, turnSpan, item, source, sc, w, start, c.reading))
	}
}

func (r *Reader) turnContent(promptOffset *int64, thinking, texts []string) map[string]any {
	if !r.Ctx.Full {
		return nil
	}
	pText := ""
	if promptOffset != nil {
		pText = r.promptText(*promptOffset)
	}
	return map[string]any{
		"factory.prompt":     pText,
		"factory.thinking":   strings.Join(thinking, "\n"),
		"factory.completion": strings.Join(texts, "\n"),
	}
}

func (r *Reader) piResult(msg map[string]any, moment *big.Rat) {
	r.S.Prompt = nil
	r.S.Skill = nil
	callID, _ := msg["toolCallId"].(string)
	call := r.popCall(callID)
	if call == nil {
		return
	}
	end, ok := ParseMSSeconds(msg["timestamp"])
	if !ok {
		if moment != nil {
			end = moment
		} else {
			end, _ = ParseDecimal(r.S.Time)
		}
	}
	dur, ok := parseCount(msg["durationMs"])
	if !ok || dur < 0 {
		dur = 0
	}
	text := ""
	if r.Ctx.Full {
		t, _ := textParts(msg["content"])
		text = telemetry.TruncateUTF8(t, MaxKept)
	}
	var fail *FailureInfo
	if isErr, _ := msg["isError"].(bool); isErr {
		f := r.failure(derefStr(call.Name), msg["content"])
		fail = &f
	}
	r.emitCall(*call, end, fail, text, dur)
}

// ---------------------------------------------------------------- Claude Code

func (r *Reader) claudePart(start int64, msg map[string]any, moment *big.Rat) {
	if m, ok := msg["model"].(string); ok && strings.HasPrefix(m, "<") {
		return
	}
	mid, _ := parseNonEmptyStr(msg["id"])
	if mid != "" && r.S.Last != nil && r.S.Last.ID == mid && !(r.held != nil && r.held.id == mid) {
		r.latePart(start, msg, moment)
		return
	}
	if !(r.held != nil && mid != "" && r.held.id == mid) {
		r.TakeQueued()
		r.FinalizeHeld()
		r.CompleteTurn()
		r.checkpoint = &readerCheckpoint{
			offset:      start,
			state:       CopyState(r.S),
			recordCount: len(r.Records),
		}
		prompt := r.S.Prompt
		r.S.Prompt = nil
		begin, ok := ParseDecimal(r.S.Time)
		if !ok {
			begin = moment
		}
		r.held = &heldResponse{
			id:      mid,
			first:   start,
			begin:   begin,
			results: map[string]heldResult{},
			names:   map[string]bool{},
			prompt:  prompt,
		}
		if m, ok := parseNonEmptyStr(msg["model"]); ok {
			r.S.CModel = strPtr(m)
		}
	}
	held := r.held
	var parts []any
	if s, ok := msg["content"].(string); ok {
		parts = []any{map[string]any{"type": "text", "text": s}}
	} else if list, ok := msg["content"].([]any); ok {
		parts = list
	}
	for _, elem := range parts {
		pm, ok := elem.(map[string]any)
		if !ok {
			continue
		}
		pType, _ := pm["type"].(string)
		switch pType {
		case "tool_use":
			cid, ok := parseNonEmptyStr(pm["id"])
			if !ok {
				continue
			}
			exists := false
			for _, c := range held.calls {
				if c.id == cid {
					exists = true
					break
				}
			}
			if !exists {
				cname, _ := parseNonEmptyStr(pm["name"])
				when := moment
				if when == nil {
					when, _ = ParseDecimal(r.S.Time)
				}
				held.calls = append(held.calls, heldCall{
					id:      cid,
					name:    optStrPtr(cname),
					when:    when,
					line:    start,
					reading: r.readCall(cname, pm["input"]),
				})
			}
			if inVal, hasIn := pm["input"]; hasIn {
				if b, err := telemetry.MarshalJSONNoEscape(inVal); err == nil {
					argText := string(b)
					if argText != "" {
						for _, wt := range extractWorktreeNames(argText) {
							held.names[wt] = true
						}
						if r.Ctx.Full {
							r.args[cid] = telemetry.TruncateUTF8(argText, MaxKept)
						}
					}
				}
			}
		case "thinking":
			if r.Ctx.Full {
				if t, ok := pm["thinking"].(string); ok {
					held.thinking = append(held.thinking, t)
				}
			}
		case "text":
			if r.Ctx.Full {
				if t, ok := pm["text"].(string); ok {
					held.texts = append(held.texts, t)
				}
			}
		}
	}
	if u, ok := msg["usage"].(map[string]any); ok {
		held.usage = u
	} else {
		held.usage = map[string]any{}
	}
	if m, ok := parseNonEmptyStr(msg["model"]); ok {
		held.model = m
	}
	if moment != nil {
		held.end = moment
	}
}

func (r *Reader) latePart(start int64, msg map[string]any, moment *big.Rat) {
	last := r.S.Last
	if r.S.Turn == nil || last == nil || r.S.Turn.Span != last.Span {
		return
	}
	parts, _ := msg["content"].([]any)
	for _, elem := range parts {
		pm, ok := elem.(map[string]any)
		if !ok || pm["type"] != "tool_use" {
			continue
		}
		cid, ok := parseNonEmptyStr(pm["id"])
		if !ok {
			continue
		}
		if inVal, hasIn := pm["input"]; hasIn {
			if b, err := telemetry.MarshalJSONNoEscape(inVal); err == nil {
				argText := string(b)
				if argText != "" && r.Ctx.Full {
					r.args[cid] = telemetry.TruncateUTF8(argText, MaxKept)
				}
			}
		}
		cname, _ := parseNonEmptyStr(pm["name"])
		when := moment
		if when == nil {
			when, _ = ParseDecimal(r.S.Time)
		}
		r.pend(r.pending(cid, cname, last.Span, derefStr(last.Item), derefStr(last.Source),
			r.S.Turn.Scope, when, start, r.readCall(cname, pm["input"])))
	}
}

func (r *Reader) claudeResult(part map[string]any, moment *big.Rat) {
	callID, _ := part["tool_use_id"].(string)
	text := ""
	if r.Ctx.Full {
		t, _ := textParts(part["content"])
		text = telemetry.TruncateUTF8(t, MaxKept)
	}
	end := moment
	if end == nil {
		end, _ = ParseDecimal(r.S.Time)
	}
	isErr, _ := part["is_error"].(bool)
	makeFail := func(name string) *FailureInfo {
		if !isErr {
			return nil
		}
		f := r.failure(name, part["content"])
		return &f
	}
	if r.held != nil {
		for _, c := range r.held.calls {
			if c.id == callID {
				if _, exists := r.held.results[callID]; !exists {
					r.held.results[callID] = heldResult{
						end:     end,
						failure: makeFail(derefStr(c.name)),
						text:    text,
					}
				}
				return
			}
		}
	}
	call := r.popCall(callID)
	if call != nil {
		r.emitCall(*call, end, makeFail(derefStr(call.Name)), text, 0)
	}
}

// FinalizeHeld emits the gen_ai.chat span for a held Claude Code response,
// opens its turn, emits any interleaved tool results, and pends remaining calls.
func (r *Reader) FinalizeHeld() {
	held := r.held
	if held == nil {
		return
	}
	r.held = nil
	rid := held.id
	if rid == "" {
		rid = fmt.Sprintf("@%d:%d", r.Generation, held.first)
	}
	item, source := r.choose(held.names)
	r.S.RecordCostItem(item)
	usage := held.usage
	if usage == nil {
		usage = map[string]any{}
	}
	attrs := map[string]any{
		"gen_ai.operation.name": "chat",
		"gen_ai.provider.name":  "anthropic",
	}
	if held.model != "" {
		attrs["gen_ai.request.model"] = held.model
		attrs["gen_ai.response.model"] = held.model
	}
	if held.id != "" {
		attrs["gen_ai.response.id"] = held.id
	}
	if r.S.Conversation != nil && *r.S.Conversation != "" {
		attrs["gen_ai.conversation.id"] = *r.S.Conversation
	}
	setTokens(attrs, usage["input_tokens"], usage["output_tokens"],
		usage["cache_read_input_tokens"], usage["cache_creation_input_tokens"])
	texts := r.turnContent(held.prompt, held.thinking, held.texts)
	end := held.end
	if end == nil {
		end = held.begin
	}
	sc := r.scope(item, held.names)
	failure := ModelFailure("", usage["output_tokens"], held.id, nil, nil)
	turnSpan := r.emitResponse(rid, attrs, held.begin, end, item, source, sc, texts, failure, "")
	for _, c := range held.calls {
		call := r.pending(c.id, derefStr(c.name), turnSpan, item, source, sc, c.when, c.line, c.reading)
		if res, ok := held.results[c.id]; ok {
			r.emitCall(call, res.end, res.failure, res.text, 0)
		} else {
			r.pend(call)
		}
	}
	if held.id != "" {
		r.S.Last = &LastResponse{
			ID:     held.id,
			Span:   turnSpan,
			Item:   optStrPtr(item),
			Source: optStrPtr(source),
		}
	} else {
		r.S.Last = nil
	}
}
