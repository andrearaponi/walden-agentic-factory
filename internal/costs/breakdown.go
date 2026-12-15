package costs

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/lifecycle"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
)

// FileStatus describes the read-only availability of a round context file.
type FileStatus string

const (
	FileOK         FileStatus = "ok"
	FileAbsent     FileStatus = "absent"
	FileEmpty      FileStatus = "empty"
	FileUnreadable FileStatus = "unreadable"
)

// ContextStatus holds the read-only status of the optional round context files
// used for item, phase, and role attribution.
type ContextStatus struct {
	Events FileStatus // board/events.jsonl
	Team   FileStatus // team.tsv
}

// Coverage partitions included sessions into costed vs unknown sessions,
// splitting unknown sessions into open without cost-state and started before --since.
type Coverage struct {
	TotalSessions        int
	CostedSessions       int
	UnknownSessions      int
	OpenWithoutCostState int
	StartedBeforeSince   int
}

// AttributedInput holds the read-only attributed sessions, context status, and
// coverage loaded for a target folder, shared by factory costs --by and downstream reports.
type AttributedInput struct {
	AbsTarget       string
	RealTarget      string
	Sessions        []sessions.AttributedSession
	SearchedFolders []string
	Context         ContextStatus
	Coverage        Coverage
	Since           bool
}

// Dimension names one opt-in breakdown dimension for factory costs --by.
type Dimension string

const (
	DimItem  Dimension = "item"
	DimPhase Dimension = "phase"
	DimRole  Dimension = "role"
	DimModel Dimension = "model"
)

// BucketKind distinguishes real dimension values from unattributed and mixed buckets.
type BucketKind int

const (
	BucketNamed        BucketKind = iota // real item, phase, role, or model
	BucketUnattributed                   // (round), (none), (unassigned), or (unknown)
	BucketMixed                          // (mixed)
)

// BreakdownRow holds aggregated usage and cost totals for one breakdown bucket or Total.
type BreakdownRow struct {
	Label           string
	Kind            BucketKind
	Responses       int
	Tools           int
	Output          int64
	CacheWrite      int64
	CacheRead       int64
	Input           int64
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

// BreakdownTable holds the sorted rows and Total row for one breakdown dimension.
type BreakdownTable struct {
	Dimension Dimension
	Rows      []BreakdownRow
	Total     BreakdownRow
}

// BreakdownReport holds all requested breakdown tables plus coverage and context notes.
type BreakdownReport struct {
	Dimensions      []Dimension
	Tables          []BreakdownTable
	Coverage        Coverage
	Context         ContextStatus
	SearchedFolders []string
}

// ParseDimensions parses a comma-separated --by value of item, phase, role, model, or all,
// expanding all in-place and deduplicating repeated dimensions in first-seen order.
func ParseDimensions(raw string) ([]Dimension, error) {
	if raw == "" {
		return nil, fmt.Errorf("--by takes a comma-separated list of item, phase, role, model, or all, not %q", raw)
	}
	parts := strings.Split(raw, ",")
	seen := make(map[Dimension]bool, 4)
	out := make([]Dimension, 0, 4)
	add := func(d Dimension) {
		if !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	for _, seg := range parts {
		tok := strings.Trim(seg, " ")
		switch tok {
		case "item":
			add(DimItem)
		case "phase":
			add(DimPhase)
		case "role":
			add(DimRole)
		case "model":
			add(DimModel)
		case "all":
			add(DimItem)
			add(DimPhase)
			add(DimRole)
			add(DimModel)
		default:
			return nil, fmt.Errorf("--by takes a comma-separated list of item, phase, role, model, or all, not %q", raw)
		}
	}
	return out, nil
}

func inspectContextFile(path string, requireUTF8 bool) FileStatus {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			return FileAbsent
		}
		return FileUnreadable
	}
	if requireUTF8 && !utf8.Valid(data) {
		return FileUnreadable
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return FileEmpty
	}
	return FileOK
}

// ComputeCoverage computes the exact, mutually exclusive coverage counts across sess.
func ComputeCoverage(sess []sessions.AttributedSession) Coverage {
	cov := Coverage{TotalSessions: len(sess)}
	for _, s := range sess {
		if s.Cost != nil {
			cov.CostedSessions++
			continue
		}
		cov.UnknownSessions++
		if !s.HasCostState {
			cov.OpenWithoutCostState++
		} else {
			cov.StartedBeforeSince++
		}
	}
	return cov
}

// ReadAttributed discovers and attributes pi and Claude Code sessions strictly read-only,
// inspecting board/events.jsonl and team.tsv without reading or modifying state/telemetry/.
func ReadAttributed(opts Options) (*AttributedInput, error) {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	absPath, realPath, err := ResolvePaths(opts.TargetDir, lookup)
	if err != nil {
		return nil, err
	}
	discOpts := sessions.DiscoverOptions{
		LookupEnv:         lookup,
		PiSessionsDir:     ExpandTilde(opts.PiSessionsDir, lookup),
		ClaudeProjectsDir: ExpandTilde(opts.ClaudeProjectsDir, lookup),
	}

	ctxStatus := ContextStatus{
		Events: inspectContextFile(filepath.Join(absPath, "board", "events.jsonl"), false),
		Team:   inspectContextFile(filepath.Join(absPath, "team.tsv"), true),
	}

	attrRep := sessions.ReadAttributed(absPath, realPath, sessions.ReadAttributedOptions{
		Discover:         discOpts,
		Since:            opts.Since,
		IncludeSubagents: true,
		PhaseAt:          lifecycle.PhaseResolver(absPath),
	})
	if len(attrRep.Sessions) == 0 {
		return nil, &ErrNoSessions{
			Since:   opts.Since != nil,
			Folders: attrRep.SearchedFolders,
		}
	}

	return &AttributedInput{
		AbsTarget:       absPath,
		RealTarget:      realPath,
		Sessions:        attrRep.Sessions,
		SearchedFolders: append([]string(nil), attrRep.SearchedFolders...),
		Context:         ctxStatus,
		Coverage:        ComputeCoverage(attrRep.Sessions),
		Since:           opts.Since != nil,
	}, nil
}

type bucketKey struct {
	kind  BucketKind
	label string
}

func unattributedLabel(dim Dimension) string {
	switch dim {
	case DimItem:
		return "(round)"
	case DimPhase:
		return "(none)"
	case DimRole:
		return "(unassigned)"
	case DimModel:
		return "(unknown)"
	default:
		return "(unknown)"
	}
}

func dimensionHeader(dim Dimension) string {
	switch dim {
	case DimItem:
		return "Item"
	case DimPhase:
		return "Phase"
	case DimRole:
		return "Role"
	case DimModel:
		return "Model"
	default:
		return string(dim)
	}
}

func piResponseBucket(dim Dimension, s sessions.AttributedSession, r sessions.AttributedResponse) bucketKey {
	switch dim {
	case DimItem:
		if r.Item != "" {
			return bucketKey{kind: BucketNamed, label: r.Item}
		}
		return bucketKey{kind: BucketUnattributed, label: "(round)"}
	case DimPhase:
		if r.Phase != "" {
			return bucketKey{kind: BucketNamed, label: r.Phase}
		}
		return bucketKey{kind: BucketUnattributed, label: "(none)"}
	case DimRole:
		if s.Role != "" {
			return bucketKey{kind: BucketNamed, label: s.Role}
		}
		return bucketKey{kind: BucketUnattributed, label: "(unassigned)"}
	case DimModel:
		if r.Model != "" && r.Model != "-" {
			return bucketKey{kind: BucketNamed, label: r.Model}
		}
		return bucketKey{kind: BucketUnattributed, label: "(unknown)"}
	default:
		return bucketKey{kind: BucketUnattributed, label: unattributedLabel(dim)}
	}
}

func claudeSessionBucket(dim Dimension, s sessions.AttributedSession) bucketKey {
	var attr sessions.DimensionAttribution
	switch dim {
	case DimItem:
		attr = s.ItemAttr
	case DimPhase:
		attr = s.PhaseAttr
	case DimRole:
		attr = s.RoleAttr
	case DimModel:
		attr = s.ModelAttr
	}
	switch attr.Class {
	case sessions.AttributionValue:
		return bucketKey{kind: BucketNamed, label: attr.Value}
	case sessions.AttributionMixed:
		return bucketKey{kind: BucketMixed, label: "(mixed)"}
	default:
		return bucketKey{kind: BucketUnattributed, label: unattributedLabel(dim)}
	}
}

// BuildBreakdown aggregates input independently across each requested dimension.
func BuildBreakdown(input *AttributedInput, dims []Dimension) *BreakdownReport {
	if input == nil {
		input = &AttributedInput{}
	}
	tables := make([]BreakdownTable, 0, len(dims))
	for _, dim := range dims {
		buckets := make(map[bucketKey]*BreakdownRow)
		getRow := func(k bucketKey) *BreakdownRow {
			row, ok := buckets[k]
			if !ok {
				row = &BreakdownRow{Label: k.label, Kind: k.kind}
				buckets[k] = row
			}
			return row
		}

		for _, s := range input.Sessions {
			if len(s.Responses) == 0 {
				continue
			}
			if s.Kind == "pi" {
				for _, r := range s.Responses {
					row := getRow(piResponseBucket(dim, s, r))
					row.Responses++
					row.Tools += r.Tools
					row.Output += r.Output
					row.CacheWrite += r.CacheWrite
					row.CacheRead += r.CacheRead
					row.Input += r.Input
					row.HasKnownCost = true
					if r.Cost != nil {
						row.Cost += *r.Cost
					}
				}
				continue
			}

			row := getRow(claudeSessionBucket(dim, s))
			row.Responses += len(s.Responses)
			for _, r := range s.Responses {
				row.Tools += r.Tools
				row.Output += r.Output
				row.CacheWrite += r.CacheWrite
				row.CacheRead += r.CacheRead
				row.Input += r.Input
			}
			if s.Cost != nil {
				row.HasKnownCost = true
				row.Cost += *s.Cost
			} else {
				row.UnknownSessions++
			}
		}

		rows := make([]BreakdownRow, 0, len(buckets))
		for _, row := range buckets {
			rows = append(rows, *row)
		}
		SortBreakdownRows(rows)

		total := BreakdownRow{Label: "Total"}
		for _, r := range rows {
			total.Responses += r.Responses
			total.Tools += r.Tools
			total.Output += r.Output
			total.CacheWrite += r.CacheWrite
			total.CacheRead += r.CacheRead
			total.Input += r.Input
			if r.HasKnownCost {
				total.HasKnownCost = true
				total.Cost += r.Cost
			}
			total.UnknownSessions += r.UnknownSessions
		}

		tables = append(tables, BreakdownTable{
			Dimension: dim,
			Rows:      rows,
			Total:     total,
		})
	}

	return &BreakdownReport{
		Dimensions:      append([]Dimension(nil), dims...),
		Tables:          tables,
		Coverage:        input.Coverage,
		Context:         input.Context,
		SearchedFolders: append([]string(nil), input.SearchedFolders...),
	}
}

func costSortKey(cost float64) float64 {
	return math.Round(normalizeZero(cost) * 1e9)
}

// SortBreakdownRows orders breakdown rows deterministically using a strict weak ordering:
// BucketNamed before BucketUnattributed before BucketMixed; within the same kind,
// known-cost rows before unknown-only rows, then descending quantized cost key,
// then descending Output, then ascending Label.
func SortBreakdownRows(rows []BreakdownRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.HasKnownCost != b.HasKnownCost {
			return a.HasKnownCost
		}
		if a.HasKnownCost {
			ka, kb := costSortKey(a.Cost), costSortKey(b.Cost)
			if ka != kb {
				return ka > kb
			}
		}
		if a.Output != b.Output {
			return a.Output > b.Output
		}
		return a.Label < b.Label
	})
}

// FormatBreakdownCost formats the Known cost (est.) cell with missing-cost markers.
func FormatBreakdownCost(hasKnownCost bool, cost float64, unknownSessions int) string {
	if !hasKnownCost {
		if unknownSessions > 0 {
			return "?"
		}
		return ""
	}
	v := normalizeZero(cost)
	if unknownSessions > 0 {
		return fmt.Sprintf("%.2f +", v)
	}
	return fmt.Sprintf("%.2f", v)
}

// FormatCoverageLine formats the single-line session coverage summary.
func FormatCoverageLine(cov Coverage) string {
	return fmt.Sprintf(
		"Coverage: %d/%d included sessions costed (%d unknown: %d open without cost-state, %d started before --since).",
		cov.CostedSessions,
		cov.TotalSessions,
		cov.UnknownSessions,
		cov.OpenWithoutCostState,
		cov.StartedBeforeSince,
	)
}

// FormatMissingCostNote formats the missing-cost explanation paragraph when unknownSessions > 0,
// or returns "" when every included session has a known cost.
func FormatMissingCostNote(unknownSessions int) string {
	if unknownSessions <= 0 {
		return ""
	}
	return fmt.Sprintf(
		"+ %d session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.",
		unknownSessions,
	)
}

// FormatTokenFooter selects the token unit ("millions" for totalOutput >= 1_000_000,
// else "thousands"), returns the matching formatter, and returns the trailing footer sentence.
func FormatTokenFooter(totalOutput int64) (unit string, formatTokens func(int64) string, footer string) {
	if totalOutput >= 1_000_000 {
		unit = "millions"
		formatTokens = func(n int64) string {
			return fmt.Sprintf("%.2fM", float64(n)/1e6)
		}
	} else {
		unit = "thousands"
		formatTokens = func(n int64) string {
			return fmt.Sprintf("%.1fK", float64(n)/1e3)
		}
	}
	footer = fmt.Sprintf(
		"Tokens in %s. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.",
		unit,
	)
	return unit, formatTokens, footer
}

func breakdownRowCells(row BreakdownRow, formatTokens func(int64) string) []string {
	return []string{
		row.Label,
		strconv.Itoa(row.Responses),
		strconv.Itoa(row.Tools),
		formatTokens(row.Output),
		formatTokens(row.CacheWrite),
		formatTokens(row.CacheRead),
		formatTokens(row.Input),
		strconv.Itoa(row.UnknownSessions),
		FormatBreakdownCost(row.HasKnownCost, row.Cost, row.UnknownSessions),
	}
}

// FormatBreakdown renders rep as one ## By <dimension> 9-column Markdown table per
// requested dimension, followed by Coverage, conditional factual context Note(s),
// the optional missing-cost explanation, and the token-unit footer.
func FormatBreakdown(w io.Writer, rep *BreakdownReport) error {
	if rep == nil {
		rep = &BreakdownReport{}
	}

	var totalOutput int64
	if len(rep.Tables) > 0 {
		totalOutput = rep.Tables[0].Total.Output
	}
	_, formatTokens, footer := FormatTokenFooter(totalOutput)

	needEvents := false
	needTeam := false
	if len(rep.Dimensions) > 0 {
		for _, d := range rep.Dimensions {
			if d == DimItem || d == DimPhase {
				needEvents = true
			}
			if d == DimRole {
				needTeam = true
			}
		}
	} else {
		for _, tbl := range rep.Tables {
			if tbl.Dimension == DimItem || tbl.Dimension == DimPhase {
				needEvents = true
			}
			if tbl.Dimension == DimRole {
				needTeam = true
			}
		}
	}

	sep := []string{"---", "---", "---", "---", "---", "---", "---", "---", "---"}

	var buf bytes.Buffer
	for i, tbl := range rep.Tables {
		if i > 0 {
			buf.WriteByte('\n')
		}
		fmt.Fprintf(&buf, "## By %s\n\n", tbl.Dimension)
		head := []string{
			dimensionHeader(tbl.Dimension),
			"Responses", "Tool calls", "Output", "Cache written",
			"Cache read", "Input", "Unknown sessions", "Known cost (est.)",
		}
		buf.WriteString(formatTableLine(head))
		buf.WriteByte('\n')
		buf.WriteString(formatTableLine(sep))
		buf.WriteByte('\n')
		renderedRows := make([][]string, 0, len(tbl.Rows))
		for _, row := range tbl.Rows {
			cells := breakdownRowCells(row, formatTokens)
			renderedRows = append(renderedRows, cells)
			buf.WriteString(formatTableLine(cells))
			buf.WriteByte('\n')
		}
		totalRow := tbl.Total
		totalRow.Label = "Total"
		totalCells := breakdownRowCells(totalRow, formatTokens)
		buf.WriteString(formatTableLine(totalCells))
		buf.WriteByte('\n')
		_, colDiffs := TableRoundingDiffs(head, renderedRows, totalCells, nil, -1, []int{3, 4, 5, 6, 8})
		if note := FormatRoundingNote("## By "+string(tbl.Dimension), nil, colDiffs); note != "" {
			buf.WriteByte('\n')
			buf.WriteString(note)
			buf.WriteByte('\n')
		}
	}

	if buf.Len() > 0 {
		buf.WriteByte('\n')
	}
	buf.WriteString(FormatCoverageLine(rep.Coverage))
	buf.WriteByte('\n')

	if needEvents && rep.Context.Events != "" && rep.Context.Events != FileOK {
		fmt.Fprintf(&buf, "\nNote: board/events.jsonl is %s; item and phase attribution are unavailable (shown under (round) and (none)).\n", rep.Context.Events)
	}
	if needTeam && rep.Context.Team != "" && rep.Context.Team != FileOK {
		fmt.Fprintf(&buf, "\nNote: team.tsv is %s; role attribution is unavailable (shown under (unassigned)).\n", rep.Context.Team)
	}

	if missing := FormatMissingCostNote(rep.Coverage.UnknownSessions); missing != "" {
		buf.WriteByte('\n')
		buf.WriteString(missing)
		buf.WriteByte('\n')
	}

	buf.WriteByte('\n')
	buf.WriteString(footer)
	buf.WriteByte('\n')

	_, err := w.Write(buf.Bytes())
	return err
}
