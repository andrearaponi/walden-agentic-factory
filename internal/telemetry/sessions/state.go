package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"math"
	"math/big"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const (
	// SessionIdle is the quiet period after which a held Claude Code response completes.
	SessionIdle = 60 * time.Second
	// MaxCalls is the maximum number of pending tool calls kept per session cursor.
	MaxCalls = 256
	// MaxKept is the in-memory cap on cached prompt/argument/result text in bytes.
	MaxKept = 262144
	// MaxAsks is the maximum number of prompt ask entries kept per open session trace.
	MaxAsks = 64
	// MaxRuns is the maximum number of herdr dispatch runs kept per pending tool call.
	MaxRuns = 16
	// MaxQueued is the maximum number of deferred queued prompts kept per session cursor.
	MaxQueued = 16
	// MaxCallSkills is the maximum number of skills kept per pending tool call.
	MaxCallSkills = 4
	// MaxSkills is the maximum number of skills kept per turn or open session.
	MaxSkills = 32
	// MaxCostItems is the maximum number of distinct attribution targets kept in SessionState.CostItems.
	MaxCostItems = 256
)

// AttributionClass classifies a session along one attribution dimension (item, phase, model, or role).
type AttributionClass string

const (
	// AttributionNone indicates zero non-empty targets (pure round, no phase, missing model, or unassigned role).
	AttributionNone AttributionClass = "none"
	// AttributionValue indicates every observation belonged to one single non-empty target.
	AttributionValue AttributionClass = "value"
	// AttributionMixed indicates two or more distinct targets were observed (including a non-empty target mixed with "").
	AttributionMixed AttributionClass = "mixed"
)

// DimensionAttribution holds the classification of one session along a dimension.
type DimensionAttribution struct {
	Class AttributionClass
	Value string // non-empty iff Class == AttributionValue
}

// ClassifyDimension classifies a slice of attribution targets (where "" represents
// pure round, no phase, missing model, or unassigned role) into AttributionNone,
// AttributionValue, or AttributionMixed.
func ClassifyDimension(values []string) DimensionAttribution {
	seen := make(map[string]struct{}, 2)
	var only string
	for _, v := range values {
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		only = v
		if len(seen) >= 2 {
			return DimensionAttribution{Class: AttributionMixed}
		}
	}
	if len(seen) == 0 || only == "" {
		return DimensionAttribution{Class: AttributionNone}
	}
	return DimensionAttribution{Class: AttributionValue, Value: only}
}

// ClassifySessionItem classifies a Claude Code session's lifetime response targets
// into a single item (item != "", mixed == false), pure round (item == "", mixed == false),
// or mixed (item == "", mixed == true).
func ClassifySessionItem(targets []string) (item string, mixed bool) {
	attr := ClassifyDimension(targets)
	switch attr.Class {
	case AttributionValue:
		return attr.Value, false
	case AttributionMixed:
		return "", true
	default:
		return "", false
	}
}

var (
	isoTimeRe     = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(\.\d{1,9})?(Z|[+-]\d{2}:\d{2})?$`)
	decimalTextRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	strictDecRe   = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)
	worktreeRe    = regexp.MustCompile(`wt/[A-Za-z0-9._-]+/([A-Za-z0-9._-]+)`)
)

// AskEntry records [digest, timeNano] of a prompt for dispatch link matching.
type AskEntry struct {
	Digest   string
	TimeNano uint64
}

// MarshalJSON encodes AskEntry as the 2-element JSON array [digest, timeNano].
func (a AskEntry) MarshalJSON() ([]byte, error) {
	return telemetry.MarshalJSONNoEscape([2]any{a.Digest, a.TimeNano})
}

// UnmarshalJSON decodes a 2-element JSON array [digest, timeNano].
func (a *AskEntry) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw []any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if len(raw) != 2 {
		return errors.New("ask entry must have 2 elements")
	}
	digest, ok := raw[0].(string)
	if !ok || !telemetry.ValidHex16(digest) {
		return errors.New("ask entry digest invalid")
	}
	ts, ok := parseNonNegUint64(raw[1])
	if !ok {
		return errors.New("ask entry timestamp invalid")
	}
	*a = AskEntry{Digest: digest, TimeNano: ts}
	return nil
}

// DispatchRun records [target, digestOrNull] until the tool result is known.
type DispatchRun struct {
	Agent  string
	Digest string
}

// MarshalJSON encodes DispatchRun as [agent, digestOrNull] mapping "" <-> null.
func (d DispatchRun) MarshalJSON() ([]byte, error) {
	var digest any
	if d.Digest != "" {
		digest = d.Digest
	}
	return telemetry.MarshalJSONNoEscape([2]any{d.Agent, digest})
}

// UnmarshalJSON decodes [agent, digestOrNull] into DispatchRun.
func (d *DispatchRun) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw []any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if len(raw) != 2 {
		return errors.New("dispatch run must have 2 elements")
	}
	agent, ok := raw[0].(string)
	if !ok {
		return errors.New("dispatch run agent must be string")
	}
	digest := ""
	if raw[1] != nil {
		s, ok := raw[1].(string)
		if !ok || !telemetry.ValidHex16(s) {
			return errors.New("dispatch run digest invalid")
		}
		digest = s
	}
	*d = DispatchRun{Agent: agent, Digest: digest}
	return nil
}

// QueuedPrompt records [offset, timeNanoOrNull, digest, itemOrNull] for a
// deferred Claude Code queued_command prompt attachment.
type QueuedPrompt struct {
	Offset   int64
	TimeNano *uint64
	Digest   string
	Item     *string
}

// MarshalJSON encodes QueuedPrompt as the 4-element JSON array.
func (q QueuedPrompt) MarshalJSON() ([]byte, error) {
	var ts any
	if q.TimeNano != nil {
		ts = *q.TimeNano
	}
	var item any
	if q.Item != nil {
		item = *q.Item
	}
	return telemetry.MarshalJSONNoEscape([4]any{q.Offset, ts, q.Digest, item})
}

// UnmarshalJSON decodes a 4-element JSON array into QueuedPrompt.
func (q *QueuedPrompt) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var raw []any
	if err := dec.Decode(&raw); err != nil {
		return err
	}
	if len(raw) != 4 {
		return errors.New("queued prompt must have 4 elements")
	}
	off, ok := parseNonNegInt64(raw[0])
	if !ok {
		return errors.New("queued prompt offset invalid")
	}
	var ts *uint64
	if raw[1] != nil {
		u, ok := parseNonNegUint64(raw[1])
		if !ok {
			return errors.New("queued prompt timestamp invalid")
		}
		ts = &u
	}
	digest, ok := raw[2].(string)
	if !ok || !telemetry.ValidHex16(digest) {
		return errors.New("queued prompt digest invalid")
	}
	var item *string
	if raw[3] != nil {
		s, ok := raw[3].(string)
		if !ok {
			return errors.New("queued prompt item invalid")
		}
		item = &s
	}
	*q = QueuedPrompt{Offset: off, TimeNano: ts, Digest: digest, Item: item}
	return nil
}

// PendingCall tracks an in-flight tool call waiting for its result line.
type PendingCall struct {
	ID       string        `json:"id"`
	Parent   string        `json:"parent"`
	Item     *string       `json:"item"`
	Source   *string       `json:"source"`
	Scope    string        `json:"scope"`
	Name     *string       `json:"name"`
	Start    *string       `json:"start"`
	Line     int64         `json:"line"`
	Dispatch []DispatchRun `json:"dispatch"`
	Kind     *string       `json:"kind"`
	Skills   []string      `json:"skills"`
}

// LastResponse records the most recently delivered Claude Code response so late
// interleaved tool_use parts attach to its open turn.
type LastResponse struct {
	ID     string  `json:"id"`
	Span   string  `json:"span"`
	Item   *string `json:"item"`
	Source *string `json:"source"`
}

// OpenTurn tracks an open agent.turn waiting for the next prompt/response or close.
type OpenTurn struct {
	ID     string   `json:"id"`
	Span   string   `json:"span"`
	Item   *string  `json:"item"`
	Source *string  `json:"source"`
	Scope  string   `json:"scope"`
	Start  *uint64  `json:"start"`
	End    *uint64  `json:"end"`
	Skills []string `json:"skills"`
}

// OpenSession tracks an open agent.session span for one trace key in a session file.
type OpenSession struct {
	Start  *uint64    `json:"start"`
	End    *uint64    `json:"end"`
	Asks   []AskEntry `json:"asks"`
	Skills []string   `json:"skills"`
}

// SessionState is the 0.6.0-compatible cursor state persisted in SourceCursor.Session.
type SessionState struct {
	Kind         string                  `json:"kind"`
	Conversation *string                 `json:"conversation"`
	Agent        *string                 `json:"agent"`
	Model        *string                 `json:"model"`
	Provider     *string                 `json:"provider"`
	Item         *string                 `json:"item"`
	Prompt       *int64                  `json:"prompt"`
	Time         *string                 `json:"time"`
	Calls        []PendingCall           `json:"calls"`
	Last         *LastResponse           `json:"last"`
	First        *string                 `json:"first"`
	Asked        *AskEntry               `json:"asked"`
	Turn         *OpenTurn               `json:"turn"`
	Traces       map[string]*OpenSession `json:"traces"`
	Stretch      map[string]int          `json:"stretch"`
	Cwd          *string                 `json:"cwd"`
	CModel       *string                 `json:"cmodel"`
	Skill        *string                 `json:"skill"`
	Queued       []QueuedPrompt          `json:"queued"`
	Cost         *string                 `json:"cost,omitempty"`
	CostAdded    *string                 `json:"cost_added,omitempty"`
	CostItems    *[]string               `json:"cost_items,omitempty"`
}

// NewSessionState initializes a fresh SessionState with non-nil slices and maps.
func NewSessionState(kind string) *SessionState {
	s := &SessionState{
		Kind:    kind,
		Calls:   []PendingCall{},
		Traces:  map[string]*OpenSession{},
		Stretch: map[string]int{},
		Queued:  []QueuedPrompt{},
	}
	if kind == "claude" {
		zero := "0"
		s.CostAdded = &zero
		empty := []string{}
		s.CostItems = &empty
	}
	return s
}

func cloneStrSlicePtr(p *[]string) *[]string {
	if p == nil {
		return nil
	}
	cp := make([]string, len(*p))
	copy(cp, *p)
	return &cp
}

// RecordCostItem records an attribution target ("" for round trace, or an item ID)
// into s.CostItems in deduplicated sorted order, bounded by MaxCostItems.
func (s *SessionState) RecordCostItem(item string) {
	if s == nil {
		return
	}
	if s.CostItems == nil {
		empty := []string{}
		s.CostItems = &empty
	}
	cur := *s.CostItems
	for _, existing := range cur {
		if existing == item {
			return
		}
	}
	if len(cur) >= MaxCostItems {
		return
	}
	cur = append(cur, item)
	sort.Strings(cur)
	*s.CostItems = cur
}

func (s *SessionState) costItemsSlice() []string {
	if s == nil || s.CostItems == nil {
		return nil
	}
	return *s.CostItems
}

func seedLegacyCostItems(s *SessionState) {
	if s == nil {
		return
	}
	empty := []string{}
	s.CostItems = &empty
	for k := range s.Stretch {
		s.RecordCostItem(k)
	}
	for k := range s.Traces {
		s.RecordCostItem(k)
	}
	if s.Turn != nil {
		s.RecordCostItem(derefStr(s.Turn.Item))
	}
	if s.Last != nil {
		s.RecordCostItem(derefStr(s.Last.Item))
	}
}

func cloneStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneInt64Ptr(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneUint64Ptr(p *uint64) *uint64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func strPtr(s string) *string { return &s }

// CopyState returns a deep copy of s so checkpoint rollbacks never alias mutable slices/maps.
func CopyState(s *SessionState) *SessionState {
	if s == nil {
		return nil
	}
	cp := &SessionState{
		Kind:         s.Kind,
		Conversation: cloneStrPtr(s.Conversation),
		Agent:        cloneStrPtr(s.Agent),
		Model:        cloneStrPtr(s.Model),
		Provider:     cloneStrPtr(s.Provider),
		Item:         cloneStrPtr(s.Item),
		Prompt:       cloneInt64Ptr(s.Prompt),
		Time:         cloneStrPtr(s.Time),
		Calls:        make([]PendingCall, len(s.Calls)),
		First:        cloneStrPtr(s.First),
		Traces:       make(map[string]*OpenSession, len(s.Traces)),
		Stretch:      make(map[string]int, len(s.Stretch)),
		Cwd:          cloneStrPtr(s.Cwd),
		CModel:       cloneStrPtr(s.CModel),
		Skill:        cloneStrPtr(s.Skill),
		Queued:       make([]QueuedPrompt, len(s.Queued)),
		Cost:         cloneStrPtr(s.Cost),
		CostAdded:    cloneStrPtr(s.CostAdded),
		CostItems:    cloneStrSlicePtr(s.CostItems),
	}
	for i, c := range s.Calls {
		runs := make([]DispatchRun, len(c.Dispatch))
		copy(runs, c.Dispatch)
		skills := make([]string, len(c.Skills))
		copy(skills, c.Skills)
		cp.Calls[i] = PendingCall{
			ID:       c.ID,
			Parent:   c.Parent,
			Item:     cloneStrPtr(c.Item),
			Source:   cloneStrPtr(c.Source),
			Scope:    c.Scope,
			Name:     cloneStrPtr(c.Name),
			Start:    cloneStrPtr(c.Start),
			Line:     c.Line,
			Dispatch: runs,
			Kind:     cloneStrPtr(c.Kind),
			Skills:   skills,
		}
	}
	if s.Last != nil {
		cp.Last = &LastResponse{
			ID:     s.Last.ID,
			Span:   s.Last.Span,
			Item:   cloneStrPtr(s.Last.Item),
			Source: cloneStrPtr(s.Last.Source),
		}
	}
	if s.Asked != nil {
		a := *s.Asked
		cp.Asked = &a
	}
	if s.Turn != nil {
		skills := make([]string, len(s.Turn.Skills))
		copy(skills, s.Turn.Skills)
		cp.Turn = &OpenTurn{
			ID:     s.Turn.ID,
			Span:   s.Turn.Span,
			Item:   cloneStrPtr(s.Turn.Item),
			Source: cloneStrPtr(s.Turn.Source),
			Scope:  s.Turn.Scope,
			Start:  cloneUint64Ptr(s.Turn.Start),
			End:    cloneUint64Ptr(s.Turn.End),
			Skills: skills,
		}
	}
	for k, osess := range s.Traces {
		asks := make([]AskEntry, len(osess.Asks))
		copy(asks, osess.Asks)
		skills := make([]string, len(osess.Skills))
		copy(skills, osess.Skills)
		cp.Traces[k] = &OpenSession{
			Start:  cloneUint64Ptr(osess.Start),
			End:    cloneUint64Ptr(osess.End),
			Asks:   asks,
			Skills: skills,
		}
	}
	for k, v := range s.Stretch {
		cp.Stretch[k] = v
	}
	for i, q := range s.Queued {
		cp.Queued[i] = QueuedPrompt{
			Offset:   q.Offset,
			TimeNano: cloneUint64Ptr(q.TimeNano),
			Digest:   q.Digest,
			Item:     cloneStrPtr(q.Item),
		}
	}
	return cp
}

// ItemInfo holds item attribution metadata folded from board/events.jsonl.
type ItemInfo struct {
	ID        string
	Worktrees map[string]bool
	Holder    string
}

// ReadItems folds items, worktree folder names, and active step holders from
// board/events.jsonl via internal/round without locking or reading board/STATUS.md.
// Missing, empty, or unreadable files yield an empty map.
func ReadItems(absFactory, realFactory string) map[string]ItemInfo {
	items := map[string]ItemInfo{}
	folder := &round.Folder{Dir: absFactory, RealDir: realFactory}
	snap, err := folder.ReadLog()
	if err != nil || snap == nil || snap.State == nil {
		return items
	}
	for _, it := range snap.State.Items {
		if it == nil || it.ID == "" {
			continue
		}
		if _, dup := items[it.ID]; dup {
			continue
		}
		wts := map[string]bool{}
		for _, wt := range it.Worktrees {
			if wt.Path == "" {
				continue
			}
			base := path.Base(filepath.ToSlash(wt.Path))
			if base != "" && base != "." && base != "/" {
				wts[base] = true
			}
		}
		holder := ""
		if it.Step != nil {
			holder = it.Step.Holder
		}
		items[it.ID] = ItemInfo{
			ID:        it.ID,
			Worktrees: wts,
			Holder:    holder,
		}
	}
	return items
}

func readTable(filePath string, role bool) map[string]string {
	table := map[string]string{}
	data, err := os.ReadFile(filePath)
	if err != nil || !utf8.Valid(data) {
		return table
	}
	for _, raw := range strings.Split(string(data), "\n") {
		line := raw
		if role {
			if strings.HasPrefix(raw, "#off ") {
				line = raw[len("#off "):]
			} else if strings.HasPrefix(raw, "#") || strings.TrimSpace(raw) == "" {
				continue
			}
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if _, exists := table[key]; !exists {
			table[key] = val
		}
	}
	return table
}

// ReadRoles reads {agent: role} from <factoryDir>/team.tsv including "#off " rows
// with at least 3 TAB-separated columns.
func ReadRoles(factoryDir string) map[string]string {
	return readTable(filepath.Join(factoryDir, "team.tsv"), true)
}

// ReadPanes reads {agent: pane} from <factoryDir>/state/panes.tsv with at least
// 3 TAB-separated columns.
func ReadPanes(factoryDir string) map[string]string {
	return readTable(filepath.Join(factoryDir, "state", "panes.tsv"), false)
}

// ---------------------------------------------------------------- exact numbers and times

func isStrictDecimal(s string) bool {
	return strictDecRe.MatchString(s)
}

// IsCostText reports whether s is a finite decimal string (supporting scientific
// notation like "1.5e-5", rejecting non-decimal rational/hex forms like "1/2" or "0x10").
func IsCostText(s string) bool {
	if !isStrictDecimal(s) {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return false
	}
	_, ok := new(big.Rat).SetString(s)
	return ok
}

// CostToAdd returns the positive exact cost delta (Cost - CostAdded) for a Claude
// Code session, or nil if Cost is absent or did not grow.
func CostToAdd(s *SessionState) *big.Rat {
	if s == nil || s.Cost == nil || !IsCostText(*s.Cost) {
		return nil
	}
	cost, ok := new(big.Rat).SetString(*s.Cost)
	if !ok {
		return nil
	}
	addedStr := "0"
	if s.CostAdded != nil {
		addedStr = *s.CostAdded
	}
	if !IsCostText(addedStr) {
		return nil
	}
	added, ok := new(big.Rat).SetString(addedStr)
	if !ok {
		return nil
	}
	diff := new(big.Rat).Sub(cost, added)
	if diff.Sign() <= 0 {
		return nil
	}
	return diff
}

// ParseDecimal parses an exact decimal text matching ^-?\d+(\.\d+)?$.
func ParseDecimal(s *string) (*big.Rat, bool) {
	if s == nil || !decimalTextRe.MatchString(*s) {
		return nil, false
	}
	r, ok := new(big.Rat).SetString(*s)
	return r, ok
}

// ParseISOSeconds parses an ISO-8601 timestamp into exact Unix seconds as *big.Rat.
func ParseISOSeconds(text string) (*big.Rat, bool) {
	m := isoTimeRe.FindStringSubmatch(text)
	if m == nil {
		return nil, false
	}
	zone := m[3]
	if zone == "" || zone == "Z" {
		zone = "+00:00"
	}
	t, err := time.Parse("2006-01-02T15:04:05-07:00", m[1]+zone)
	if err != nil {
		return nil, false
	}
	whole := t.Unix()
	if whole < 0 {
		return nil, false
	}
	res := big.NewRat(whole, 1)
	if m[2] != "" {
		frac, ok := new(big.Rat).SetString("0" + m[2])
		if !ok {
			return nil, false
		}
		res.Add(res, frac)
	}
	return res, true
}

// ParseMSSeconds parses a non-negative millisecond JSON number into exact seconds as *big.Rat.
func ParseMSSeconds(v any) (*big.Rat, bool) {
	num, ok := parseFiniteNumber(v)
	if !ok {
		return nil, false
	}
	if num.Sign() < 0 {
		return nil, false
	}
	return new(big.Rat).Quo(num, big.NewRat(1000, 1)), true
}

func parseFiniteNumber(v any) (*big.Rat, bool) {
	switch x := v.(type) {
	case json.Number:
		s := string(x)
		if !isStrictDecimal(s) {
			return nil, false
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, false
		}
		return new(big.Rat).SetString(s)
	case int:
		return big.NewRat(int64(x), 1), true
	case int64:
		return big.NewRat(x, 1), true
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, false
		}
		s := strconv.FormatFloat(x, 'g', -1, 64)
		return new(big.Rat).SetString(s)
	default:
		return nil, false
	}
}

// RatToNanos converts a non-negative Unix seconds *big.Rat to uint64 nanoseconds.
func RatToNanos(r *big.Rat) (uint64, bool) {
	if r == nil || r.Sign() < 0 {
		return 0, false
	}
	scaled := new(big.Rat).Mul(r, big.NewRat(1_000_000_000, 1))
	q := new(big.Int).Quo(scaled.Num(), scaled.Denom())
	if !q.IsUint64() {
		return 0, false
	}
	return q.Uint64(), true
}

// FormatDecimal formats a *big.Rat as an exact fixed-point decimal string with
// no scientific notation, matching ^-?\d+(\.\d+)?$.
func FormatDecimal(r *big.Rat) string {
	if r == nil {
		return ""
	}
	d := new(big.Int).Set(r.Denom())
	two := big.NewInt(2)
	five := big.NewInt(5)
	rem := new(big.Int)
	zero := big.NewInt(0)
	p2, p5 := 0, 0
	for {
		q, _ := new(big.Int).QuoRem(d, two, rem)
		if rem.Cmp(zero) != 0 {
			break
		}
		d = q
		p2++
	}
	for {
		q, _ := new(big.Int).QuoRem(d, five, rem)
		if rem.Cmp(zero) != 0 {
			break
		}
		d = q
		p5++
	}
	if d.Cmp(big.NewInt(1)) == 0 {
		prec := p2
		if p5 > prec {
			prec = p5
		}
		return r.FloatString(prec)
	}
	s := r.FloatString(9)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(s, "0")
		s = strings.TrimRight(s, ".")
	}
	return s
}

// ---------------------------------------------------------------- JSON helpers

func parseJSONLine(raw []byte) (map[string]any, bool) {
	if !utf8.Valid(raw) {
		return nil, false
	}
	return decodeJSONObject(raw)
}

func parseCount(v any) (int64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	s := string(num)
	if s == "" || strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func parseTokens(v any) int64 {
	n, ok := parseCount(v)
	if !ok || n < 0 {
		return 0
	}
	return n
}

func parseNonEmptyStr(v any) (string, bool) {
	s, ok := v.(string)
	if !ok || s == "" {
		return "", false
	}
	return s, true
}

func parseNonNegUint64(v any) (uint64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	s := string(num)
	if s == "" || strings.ContainsAny(s, ".eE-") {
		return 0, false
	}
	u, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return u, true
}

func parseNonNegInt64(v any) (int64, bool) {
	n, ok := parseCount(v)
	if !ok || n < 0 {
		return 0, false
	}
	return n, true
}

func isValidOffset(v any, below int64) (int64, bool) {
	n, ok := parseNonNegInt64(v)
	if !ok || n >= below {
		return 0, false
	}
	return n, true
}

func isValidScope(s string) bool {
	return s == "item" || s == "round" || s == "integration"
}

func textParts(content any) (string, bool) {
	switch c := content.(type) {
	case string:
		return c, true
	case []any:
		var parts []string
		for _, p := range c {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			if pm["type"] == "text" {
				if t, ok := pm["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n"), true
	default:
		return "", false
	}
}

func isIDChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
}

// extractWorktreeNames scans s for wt/<repo>/<name> not preceded by an ID char,
// advancing pos = absStart + 1 on a rejected left boundary so overlapping
// occurrences like "awt/wt/repo/core" are never skipped.
func extractWorktreeNames(s string) []string {
	var out []string
	pos := 0
	for pos < len(s) {
		loc := worktreeRe.FindStringSubmatchIndex(s[pos:])
		if loc == nil {
			break
		}
		absStart := pos + loc[0]
		if absStart > 0 && isIDChar(s[absStart-1]) {
			pos = absStart + 1
			continue
		}
		out = append(out, s[pos+loc[2]:pos+loc[3]])
		pos = pos + loc[1]
	}
	return out
}

// ---------------------------------------------------------------- cursor state validation and upgrade

var (
	firstFields = []string{
		"kind", "conversation", "agent", "model", "provider",
		"item", "prompt", "time", "calls", "last",
	}
	hierarchyFields = append(append([]string(nil), firstFields...),
		"first", "asked", "turn", "traces", "stretch", "cwd",
	)
	currentFields = append(append([]string(nil), hierarchyFields...),
		"cmodel", "skill", "queued",
	)

	firstCallFields = []string{
		"id", "parent", "item", "source", "name", "start", "line",
	}
	hierarchyCallFields = append(append([]string(nil), firstCallFields...),
		"scope", "dispatch",
	)
	currentCallFields = append(append([]string(nil), hierarchyCallFields...),
		"kind", "skills",
	)

	hierarchyTurnFields = []string{"id", "span", "item", "source", "scope", "start", "end"}
	currentTurnFields   = append(append([]string(nil), hierarchyTurnFields...), "skills")

	hierarchyTraceFields = []string{"start", "end", "asks"}
	currentTraceFields   = append(append([]string(nil), hierarchyTraceFields...), "skills")
)

func hasExactKeys(obj map[string]any, required []string, optional map[string]bool) bool {
	if len(obj) < len(required) {
		return false
	}
	reqSet := make(map[string]bool, len(required))
	for _, k := range required {
		reqSet[k] = true
		if _, ok := obj[k]; !ok {
			return false
		}
	}
	for k := range obj {
		if !reqSet[k] && !optional[k] {
			return false
		}
	}
	return true
}

func parseOptStr(obj map[string]any, key string) (*string, bool) {
	v := obj[key]
	if v == nil {
		return nil, true
	}
	s, ok := v.(string)
	if !ok {
		return nil, false
	}
	return &s, true
}

func parseOptUint64(obj map[string]any, key string) (*uint64, bool) {
	v := obj[key]
	if v == nil {
		return nil, true
	}
	u, ok := parseNonNegUint64(v)
	if !ok {
		return nil, false
	}
	return &u, true
}

func parseAskAny(v any) (AskEntry, bool) {
	list, ok := v.([]any)
	if !ok || len(list) != 2 {
		return AskEntry{}, false
	}
	digest, ok := list[0].(string)
	if !ok || !telemetry.ValidHex16(digest) {
		return AskEntry{}, false
	}
	ts, ok := parseNonNegUint64(list[1])
	if !ok {
		return AskEntry{}, false
	}
	return AskEntry{Digest: digest, TimeNano: ts}, true
}

func parseRunAny(v any) (DispatchRun, bool) {
	list, ok := v.([]any)
	if !ok || len(list) != 2 {
		return DispatchRun{}, false
	}
	agent, ok := list[0].(string)
	if !ok {
		return DispatchRun{}, false
	}
	digest := ""
	if list[1] != nil {
		s, ok := list[1].(string)
		if !ok || !telemetry.ValidHex16(s) {
			return DispatchRun{}, false
		}
		digest = s
	}
	return DispatchRun{Agent: agent, Digest: digest}, true
}

func parseSkillsAny(v any, most int) ([]string, bool) {
	list, ok := v.([]any)
	if !ok || len(list) > most {
		return nil, false
	}
	out := make([]string, len(list))
	for i, elem := range list {
		s, ok := elem.(string)
		if !ok {
			return nil, false
		}
		out[i] = s
	}
	return out, true
}

func parseQueuedAny(v any, offset int64) (QueuedPrompt, bool) {
	list, ok := v.([]any)
	if !ok || len(list) != 4 {
		return QueuedPrompt{}, false
	}
	off, ok := isValidOffset(list[0], offset)
	if !ok {
		return QueuedPrompt{}, false
	}
	var ts *uint64
	if list[1] != nil {
		u, ok := parseNonNegUint64(list[1])
		if !ok {
			return QueuedPrompt{}, false
		}
		ts = &u
	}
	digest, ok := list[2].(string)
	if !ok || !telemetry.ValidHex16(digest) {
		return QueuedPrompt{}, false
	}
	var item *string
	if list[3] != nil {
		s, ok := list[3].(string)
		if !ok {
			return QueuedPrompt{}, false
		}
		item = &s
	}
	return QueuedPrompt{Offset: off, TimeNano: ts, Digest: digest, Item: item}, true
}

func parseCallAny(v any, offset int64, shape string) (PendingCall, bool) {
	obj, ok := v.(map[string]any)
	if !ok {
		return PendingCall{}, false
	}
	var fields []string
	switch shape {
	case "current":
		fields = currentCallFields
	case "hierarchy":
		fields = hierarchyCallFields
	case "first":
		fields = firstCallFields
	default:
		return PendingCall{}, false
	}
	if !hasExactKeys(obj, fields, nil) {
		return PendingCall{}, false
	}
	id, ok := obj["id"].(string)
	if !ok {
		return PendingCall{}, false
	}
	parent, ok := obj["parent"].(string)
	if !ok || !telemetry.ValidHex16(parent) {
		return PendingCall{}, false
	}
	item, ok1 := parseOptStr(obj, "item")
	source, ok2 := parseOptStr(obj, "source")
	name, ok3 := parseOptStr(obj, "name")
	if !ok1 || !ok2 || !ok3 {
		return PendingCall{}, false
	}
	start, ok := parseOptStr(obj, "start")
	if !ok || (start != nil && !decimalTextRe.MatchString(*start)) {
		return PendingCall{}, false
	}
	line, ok := isValidOffset(obj["line"], offset)
	if !ok {
		return PendingCall{}, false
	}
	call := PendingCall{
		ID:       id,
		Parent:   parent,
		Item:     item,
		Source:   source,
		Name:     name,
		Start:    start,
		Line:     line,
		Dispatch: []DispatchRun{},
		Skills:   []string{},
	}
	if shape != "first" {
		scope, ok := obj["scope"].(string)
		if !ok || !isValidScope(scope) {
			return PendingCall{}, false
		}
		call.Scope = scope
		runsRaw, ok := obj["dispatch"].([]any)
		if !ok || len(runsRaw) > MaxRuns {
			return PendingCall{}, false
		}
		runs := make([]DispatchRun, len(runsRaw))
		for i, r := range runsRaw {
			parsed, ok := parseRunAny(r)
			if !ok {
				return PendingCall{}, false
			}
			runs[i] = parsed
		}
		call.Dispatch = runs
	}
	if shape == "current" {
		k, ok := parseOptStr(obj, "kind")
		if !ok {
			return PendingCall{}, false
		}
		skills, ok := parseSkillsAny(obj["skills"], MaxCallSkills)
		if !ok {
			return PendingCall{}, false
		}
		call.Kind = k
		call.Skills = skills
	}
	return call, true
}

func parseSessionShape(obj map[string]any, kind string, offset int64, shape string) (*SessionState, bool) {
	var (
		fields      []string
		turnFields  []string
		traceFields []string
	)
	switch shape {
	case "current":
		fields = currentFields
		turnFields = currentTurnFields
		traceFields = currentTraceFields
	case "hierarchy":
		fields = hierarchyFields
		turnFields = hierarchyTurnFields
		traceFields = hierarchyTraceFields
	case "first":
		fields = firstFields
	default:
		return nil, false
	}

	var optional map[string]bool
	if kind == "claude" && shape != "first" {
		optional = map[string]bool{"cost": true, "cost_added": true, "cost_items": true}
	}
	if !hasExactKeys(obj, fields, optional) {
		return nil, false
	}
	if k, ok := obj["kind"].(string); !ok || k != kind {
		return nil, false
	}

	var costPtr, costAddedPtr *string
	var costItemsPtr *[]string
	if rawCost, hasCost := obj["cost"]; hasCost && rawCost != nil {
		cs, ok := rawCost.(string)
		if !ok || !IsCostText(cs) {
			return nil, false
		}
		costPtr = &cs
	}
	if rawAdded, hasAdded := obj["cost_added"]; hasAdded {
		ca, ok := rawAdded.(string)
		if !ok || !IsCostText(ca) {
			return nil, false
		}
		costAddedPtr = &ca
	}
	if rawItems, hasItems := obj["cost_items"]; hasItems {
		itemsList, ok := parseSkillsAny(rawItems, MaxCostItems)
		if !ok {
			return nil, false
		}
		costItemsPtr = &itemsList
	}

	conv, ok1 := parseOptStr(obj, "conversation")
	agent, ok2 := parseOptStr(obj, "agent")
	model, ok3 := parseOptStr(obj, "model")
	prov, ok4 := parseOptStr(obj, "provider")
	item, ok5 := parseOptStr(obj, "item")
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
		return nil, false
	}

	var promptPtr *int64
	if obj["prompt"] != nil {
		p, ok := isValidOffset(obj["prompt"], offset)
		if !ok {
			return nil, false
		}
		promptPtr = &p
	}

	timePtr, ok := parseOptStr(obj, "time")
	if !ok || (timePtr != nil && !decimalTextRe.MatchString(*timePtr)) {
		return nil, false
	}

	callsRaw, ok := obj["calls"].([]any)
	if !ok || len(callsRaw) > MaxCalls {
		return nil, false
	}
	calls := make([]PendingCall, len(callsRaw))
	for i, c := range callsRaw {
		pc, ok := parseCallAny(c, offset, shape)
		if !ok {
			return nil, false
		}
		calls[i] = pc
	}

	var lastPtr *LastResponse
	if obj["last"] != nil {
		lm, ok := obj["last"].(map[string]any)
		if !ok || !hasExactKeys(lm, []string{"id", "span", "item", "source"}, nil) {
			return nil, false
		}
		lid, ok := lm["id"].(string)
		if !ok {
			return nil, false
		}
		lspan, ok := lm["span"].(string)
		if !ok || !telemetry.ValidHex16(lspan) {
			return nil, false
		}
		litem, ok1 := parseOptStr(lm, "item")
		lsource, ok2 := parseOptStr(lm, "source")
		if !ok1 || !ok2 {
			return nil, false
		}
		lastPtr = &LastResponse{ID: lid, Span: lspan, Item: litem, Source: lsource}
	}

	state := &SessionState{
		Kind:         kind,
		Conversation: conv,
		Agent:        agent,
		Model:        model,
		Provider:     prov,
		Item:         item,
		Prompt:       promptPtr,
		Time:         timePtr,
		Calls:        calls,
		Last:         lastPtr,
		Traces:       map[string]*OpenSession{},
		Stretch:      map[string]int{},
		Queued:       []QueuedPrompt{},
		Cost:         costPtr,
		CostAdded:    costAddedPtr,
		CostItems:    costItemsPtr,
	}

	if shape == "first" {
		return state, true
	}

	if shape == "current" {
		cmodel, ok1 := parseOptStr(obj, "cmodel")
		skill, ok2 := parseOptStr(obj, "skill")
		if !ok1 || !ok2 {
			return nil, false
		}
		qRaw, ok := obj["queued"].([]any)
		if !ok || len(qRaw) > MaxQueued {
			return nil, false
		}
		queued := make([]QueuedPrompt, len(qRaw))
		for i, q := range qRaw {
			qp, ok := parseQueuedAny(q, offset)
			if !ok {
				return nil, false
			}
			queued[i] = qp
		}
		state.CModel = cmodel
		state.Skill = skill
		state.Queued = queued
	}

	firstPtr, ok := parseOptStr(obj, "first")
	if !ok || (firstPtr != nil && !decimalTextRe.MatchString(*firstPtr)) {
		return nil, false
	}
	state.First = firstPtr

	if obj["asked"] != nil {
		ask, ok := parseAskAny(obj["asked"])
		if !ok {
			return nil, false
		}
		state.Asked = &ask
	}

	cwdPtr, ok := parseOptStr(obj, "cwd")
	if !ok {
		return nil, false
	}
	state.Cwd = cwdPtr

	if obj["turn"] != nil {
		tm, ok := obj["turn"].(map[string]any)
		if !ok || !hasExactKeys(tm, turnFields, nil) {
			return nil, false
		}
		tid, ok := tm["id"].(string)
		if !ok {
			return nil, false
		}
		tspan, ok := tm["span"].(string)
		if !ok || !telemetry.ValidHex16(tspan) {
			return nil, false
		}
		tscope, ok := tm["scope"].(string)
		if !ok || !isValidScope(tscope) {
			return nil, false
		}
		titem, ok1 := parseOptStr(tm, "item")
		tsource, ok2 := parseOptStr(tm, "source")
		tstart, ok3 := parseOptUint64(tm, "start")
		tend, ok4 := parseOptUint64(tm, "end")
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, false
		}
		tskills := []string{}
		if shape == "current" {
			tskills, ok = parseSkillsAny(tm["skills"], MaxSkills)
			if !ok {
				return nil, false
			}
		}
		state.Turn = &OpenTurn{
			ID:     tid,
			Span:   tspan,
			Item:   titem,
			Source: tsource,
			Scope:  tscope,
			Start:  tstart,
			End:    tend,
			Skills: tskills,
		}
	}

	tracesRaw, ok := obj["traces"].(map[string]any)
	if !ok {
		return nil, false
	}
	for k, v := range tracesRaw {
		em, ok := v.(map[string]any)
		if !ok || !hasExactKeys(em, traceFields, nil) {
			return nil, false
		}
		estart, ok1 := parseOptUint64(em, "start")
		eend, ok2 := parseOptUint64(em, "end")
		if !ok1 || !ok2 {
			return nil, false
		}
		asksRaw, ok := em["asks"].([]any)
		if !ok || len(asksRaw) > MaxAsks {
			return nil, false
		}
		asks := make([]AskEntry, len(asksRaw))
		for i, a := range asksRaw {
			pa, ok := parseAskAny(a)
			if !ok {
				return nil, false
			}
			asks[i] = pa
		}
		eskills := []string{}
		if shape == "current" {
			eskills, ok = parseSkillsAny(em["skills"], MaxSkills)
			if !ok {
				return nil, false
			}
		}
		state.Traces[k] = &OpenSession{
			Start:  estart,
			End:    eend,
			Asks:   asks,
			Skills: eskills,
		}
	}

	stretchRaw, ok := obj["stretch"].(map[string]any)
	if !ok {
		return nil, false
	}
	for k, v := range stretchRaw {
		cnt, ok := parseNonNegInt64(v)
		if !ok || cnt > math.MaxInt {
			return nil, false
		}
		state.Stretch[k] = int(cnt)
	}

	return state, true
}

func firstTime(filePath, kind string, offset int64) (*string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReaderSize(f, 64*1024)
	var pos int64
	for pos < offset {
		line, readErr := r.ReadBytes('\n')
		if len(line) == 0 || line[len(line)-1] != '\n' {
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return nil, readErr
			}
			break
		}
		pos += int64(len(line))
		obj, ok := parseJSONLine(line)
		if !ok {
			if readErr != nil {
				break
			}
			continue
		}
		if kind == "claude" {
			if side, _ := obj["isSidechain"].(bool); side {
				if readErr != nil {
					break
				}
				continue
			}
		}
		if ts, ok := obj["timestamp"].(string); ok {
			if sec, ok := ParseISOSeconds(ts); ok {
				formatted := FormatDecimal(sec)
				return &formatted, nil
			}
		}
		if readErr != nil {
			break
		}
	}
	return nil, nil
}

// LoadState validates a SourceCursor.Session JSON payload against the three
// 0.6.0 cursor shapes ("current", "first", "hierarchy") and upgrades older
// shapes in place. It returns:
//   - (state, upgraded, nil) on valid/upgraded state;
//   - (nil, false, nil) on damaged/unknown JSON (caller resets this file's offset to 0);
//   - (nil, false, err) when upgrading a "first" cursor fails to read the file (caller skips file without resetting offset).
func LoadState(roles map[string]string, rawSession json.RawMessage, filePath, kind string, offset int64) (*SessionState, bool, error) {
	if len(rawSession) == 0 {
		return nil, false, nil
	}
	obj, ok := decodeJSONObject(rawSession)
	if !ok {
		return nil, false, nil
	}
	if s, ok := parseSessionShape(obj, kind, offset, "current"); ok {
		if kind == "claude" && s.CostItems == nil {
			seedLegacyCostItems(s)
		}
		return CopyState(s), false, nil
	}
	if s, ok := parseSessionShape(obj, kind, offset, "first"); ok {
		ft, err := firstTime(filePath, kind, offset)
		if err != nil {
			return nil, false, err
		}
		role := ""
		if s.Agent != nil {
			role = roles[*s.Agent]
		}
		for i := range s.Calls {
			if s.Calls[i].Item != nil && *s.Calls[i].Item != "" {
				s.Calls[i].Scope = "item"
			} else if role == "tester" {
				s.Calls[i].Scope = "integration"
			} else {
				s.Calls[i].Scope = "round"
			}
			s.Calls[i].Dispatch = []DispatchRun{}
			s.Calls[i].Kind = nil
			s.Calls[i].Skills = []string{}
		}
		s.First = ft
		s.Asked = nil
		s.Turn = nil
		s.Traces = map[string]*OpenSession{}
		s.Stretch = map[string]int{}
		s.Cwd = nil
		if kind == "pi" {
			s.CModel = cloneStrPtr(s.Model)
		} else {
			s.CModel = nil
		}
		s.Skill = nil
		s.Queued = []QueuedPrompt{}
		if kind == "claude" {
			seedLegacyCostItems(s)
		}
		return CopyState(s), true, nil
	}
	if s, ok := parseSessionShape(obj, kind, offset, "hierarchy"); ok {
		if kind == "pi" {
			s.CModel = cloneStrPtr(s.Model)
		} else {
			s.CModel = nil
		}
		s.Skill = nil
		s.Queued = []QueuedPrompt{}
		for i := range s.Calls {
			s.Calls[i].Kind = nil
			s.Calls[i].Skills = []string{}
		}
		if s.Turn != nil {
			s.Turn.Skills = []string{}
		}
		for _, tr := range s.Traces {
			tr.Skills = []string{}
		}
		if kind == "claude" && s.CostItems == nil {
			seedLegacyCostItems(s)
		}
		return CopyState(s), true, nil
	}
	return nil, false, nil
}

// MarshalState encodes SessionState as compact JSON without HTML escaping.
func MarshalState(s *SessionState) (json.RawMessage, error) {
	b, err := telemetry.MarshalJSONNoEscape(s)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(b), nil
}

// Helper for Go callers needing exact decimal formatting of a string.
func (s *SessionState) agentString() string {
	if s == nil || s.Agent == nil {
		return ""
	}
	return *s.Agent
}

func (s *SessionState) itemString() string {
	if s == nil || s.Item == nil {
		return ""
	}
	return *s.Item
}

func (s *SessionState) cwdString() string {
	if s == nil || s.Cwd == nil {
		return ""
	}
	return *s.Cwd
}
