package rework

import (
	"bytes"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
)

// Options configures a read-only rework report lookup, reusing costs.Options.
type Options = costs.Options

// CostCell holds the known cost and unknown-session count for one (item, category) cell.
type CostCell struct {
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

// CategoryRow holds aggregated usage and cost totals for one rework category or Total.
type CategoryRow struct {
	Category        Category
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

// ItemRow holds one item's per-category cost breakdown, total output (for tie-breaking
// identical to factory costs --by item), unknown session count, and row total cost.
type ItemRow struct {
	Label           string
	Kind            costs.BucketKind
	Output          int64
	Categories      map[Category]CostCell
	HasKnownCost    bool
	Cost            float64
	UnknownSessions int
}

// Report holds the two-way reconciled rework tables, coverage, context status,
// and deduplicated searched session folders.
type Report struct {
	Categories      []CategoryRow
	CategoryTotal   CategoryRow
	Items           []ItemRow
	ItemTotal       ItemRow
	Coverage        costs.Coverage
	Context         costs.ContextStatus
	SearchedFolders []string
}

var (
	fixedWorkflowCategories = []Category{
		CatFirstPass,
		CatFixesRound0,
		CatFixesCodeReview,
		CatFollowUpReview,
	}
	optionalSpecialCategories = []Category{
		CatRound,
		CatUnclassified,
		CatMixed,
	}
	allItemColumns = []Category{
		CatFirstPass,
		CatFixesRound0,
		CatFixesCodeReview,
		CatFollowUpReview,
		CatRound,
		CatUnclassified,
		CatMixed,
	}
)

type itemKey struct {
	kind  costs.BucketKind
	label string
}

// Read discovers and attributes sessions via costs.ReadAttributed and folds
// board/events.jsonl from seq 1 strictly read-only, without touching telemetry cursors.
func Read(opts Options) (*Report, error) {
	input, err := costs.ReadAttributed(opts)
	if err != nil {
		return nil, err
	}
	history := ReadHistory(input.AbsTarget)
	return Build(input, history), nil
}

// Build aggregates attributed sessions and step-interval history into two-way
// reconciled category and item tables.
func Build(input *costs.AttributedInput, history *History) *Report {
	if input == nil {
		input = &costs.AttributedInput{}
	}

	catRows := make(map[Category]*CategoryRow, len(allItemColumns))
	for _, cat := range allItemColumns {
		catRows[cat] = &CategoryRow{Category: cat}
	}
	catTotal := CategoryRow{Category: Category("Total")}

	itemRows := make(map[itemKey]*ItemRow)
	getItem := func(k itemKey) *ItemRow {
		row, ok := itemRows[k]
		if !ok {
			row = &ItemRow{
				Label:      k.label,
				Kind:       k.kind,
				Categories: make(map[Category]CostCell),
			}
			itemRows[k] = row
		}
		return row
	}
	itemTotal := ItemRow{
		Label:      "Total",
		Categories: make(map[Category]CostCell),
	}

	accumulate := func(
		cat Category,
		ik itemKey,
		responses, tools int,
		output, cacheWrite, cacheRead, inputTok int64,
		hasKnownCost bool,
		cost float64,
		unknownSessions int,
	) {
		cr := catRows[cat]
		if cr == nil {
			cr = &CategoryRow{Category: cat}
			catRows[cat] = cr
		}
		cr.Responses += responses
		cr.Tools += tools
		cr.Output += output
		cr.CacheWrite += cacheWrite
		cr.CacheRead += cacheRead
		cr.Input += inputTok
		if hasKnownCost {
			cr.HasKnownCost = true
			cr.Cost += cost
		}
		cr.UnknownSessions += unknownSessions

		catTotal.Responses += responses
		catTotal.Tools += tools
		catTotal.Output += output
		catTotal.CacheWrite += cacheWrite
		catTotal.CacheRead += cacheRead
		catTotal.Input += inputTok
		if hasKnownCost {
			catTotal.HasKnownCost = true
			catTotal.Cost += cost
		}
		catTotal.UnknownSessions += unknownSessions

		ir := getItem(ik)
		ir.Output += output
		if hasKnownCost {
			ir.HasKnownCost = true
			ir.Cost += cost
		}
		ir.UnknownSessions += unknownSessions
		cell := ir.Categories[cat]
		if hasKnownCost {
			cell.HasKnownCost = true
			cell.Cost += cost
		}
		cell.UnknownSessions += unknownSessions
		ir.Categories[cat] = cell

		itemTotal.Output += output
		if hasKnownCost {
			itemTotal.HasKnownCost = true
			itemTotal.Cost += cost
		}
		itemTotal.UnknownSessions += unknownSessions
		totCell := itemTotal.Categories[cat]
		if hasKnownCost {
			totCell.HasKnownCost = true
			totCell.Cost += cost
		}
		totCell.UnknownSessions += unknownSessions
		itemTotal.Categories[cat] = totCell
	}

	for _, s := range input.Sessions {
		if len(s.Responses) == 0 {
			continue
		}
		if s.Kind == "pi" {
			for _, r := range s.Responses {
				ik := itemKey{kind: costs.BucketUnattributed, label: "(round)"}
				if r.Item != "" {
					ik = itemKey{kind: costs.BucketNamed, label: r.Item}
				}
				cat := history.Classify(r.Item, s.Agent, r.Timestamp)
				cost := 0.0
				if r.Cost != nil {
					cost = *r.Cost
				}
				accumulate(cat, ik, 1, r.Tools, r.Output, r.CacheWrite, r.CacheRead, r.Input, true, cost, 0)
			}
			continue
		}

		// Claude Code (and any session-total CLI): keep item bucket from s.ItemAttr
		// and classify rework category from main-file (!Subagent) counted responses.
		ik := claudeItemKey(s.ItemAttr)
		cat := claudeSessionCategory(s, history)

		var tools int
		var output, cacheWrite, cacheRead, inputTok int64
		for _, r := range s.Responses {
			tools += r.Tools
			output += r.Output
			cacheWrite += r.CacheWrite
			cacheRead += r.CacheRead
			inputTok += r.Input
		}

		hasKnown := s.Cost != nil
		cost := 0.0
		unknown := 0
		if hasKnown {
			cost = *s.Cost
		} else {
			unknown = 1
		}
		accumulate(cat, ik, len(s.Responses), tools, output, cacheWrite, cacheRead, inputTok, hasKnown, cost, unknown)
	}

	categories := make([]CategoryRow, 0, len(allItemColumns))
	for _, cat := range fixedWorkflowCategories {
		categories = append(categories, *catRows[cat])
	}
	for _, cat := range optionalSpecialCategories {
		row := *catRows[cat]
		if row.Responses > 0 || row.UnknownSessions > 0 || row.HasKnownCost {
			categories = append(categories, row)
		}
	}

	projected := make([]costs.BreakdownRow, 0, len(itemRows))
	for _, ir := range itemRows {
		projected = append(projected, costs.BreakdownRow{
			Label:           ir.Label,
			Kind:            ir.Kind,
			Output:          ir.Output,
			HasKnownCost:    ir.HasKnownCost,
			Cost:            ir.Cost,
			UnknownSessions: ir.UnknownSessions,
		})
	}
	costs.SortBreakdownRows(projected)

	items := make([]ItemRow, 0, len(projected))
	for _, br := range projected {
		ir := itemRows[itemKey{kind: br.Kind, label: br.Label}]
		items = append(items, *ir)
	}

	return &Report{
		Categories:      categories,
		CategoryTotal:   catTotal,
		Items:           items,
		ItemTotal:       itemTotal,
		Coverage:        input.Coverage,
		Context:         input.Context,
		SearchedFolders: append([]string(nil), input.SearchedFolders...),
	}
}

func claudeItemKey(attr sessions.DimensionAttribution) itemKey {
	switch attr.Class {
	case sessions.AttributionValue:
		return itemKey{kind: costs.BucketNamed, label: attr.Value}
	case sessions.AttributionMixed:
		return itemKey{kind: costs.BucketMixed, label: "(mixed)"}
	default:
		return itemKey{kind: costs.BucketUnattributed, label: "(round)"}
	}
}

func claudeSessionCategory(s sessions.AttributedSession, history *History) Category {
	var (
		hasOne bool
		single Category
	)
	for _, r := range s.Responses {
		if r.Subagent {
			continue
		}
		cat := history.Classify(r.Item, s.Agent, r.Timestamp)
		if !hasOne {
			hasOne = true
			single = cat
			continue
		}
		if cat != single {
			return CatMixed
		}
	}
	if !hasOne {
		return CatRound
	}
	return single
}

func formatCellCost(cell CostCell) string {
	if cell.UnknownSessions == 0 && !cell.HasKnownCost {
		return costs.FormatBreakdownCost(true, 0, 0)
	}
	return costs.FormatBreakdownCost(cell.HasKnownCost, cell.Cost, cell.UnknownSessions)
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func formatTableLine(cells []string) string {
	return collapseSpaces("| " + strings.Join(cells, " | ") + " |")
}

func categoryRowCells(row CategoryRow, formatTokens func(int64) string) []string {
	return []string{
		string(row.Category),
		strconv.Itoa(row.Responses),
		strconv.Itoa(row.Tools),
		formatTokens(row.Output),
		formatTokens(row.CacheWrite),
		formatTokens(row.CacheRead),
		formatTokens(row.Input),
		strconv.Itoa(row.UnknownSessions),
		formatCellCost(CostCell{
			HasKnownCost:    row.HasKnownCost,
			Cost:            row.Cost,
			UnknownSessions: row.UnknownSessions,
		}),
	}
}

func itemRowCells(row ItemRow) []string {
	cells := make([]string, 0, 10)
	cells = append(cells, row.Label)
	for _, cat := range allItemColumns {
		cells = append(cells, formatCellCost(row.Categories[cat]))
	}
	cells = append(cells,
		strconv.Itoa(row.UnknownSessions),
		formatCellCost(CostCell{
			HasKnownCost:    row.HasKnownCost,
			Cost:            row.Cost,
			UnknownSessions: row.UnknownSessions,
		}),
	)
	return cells
}

// Format renders rep as two self-reconciling Markdown tables (## By category
// and ## By item), followed by Coverage, any absent-context note for
// board/events.jsonl, the optional missing-cost paragraph, and the token footer.
func Format(w io.Writer, rep *Report) error {
	if rep == nil {
		rep = &Report{}
	}

	_, formatTokens, footer := costs.FormatTokenFooter(rep.CategoryTotal.Output)

	var buf bytes.Buffer

	// ## By category
	buf.WriteString("## By category\n\n")
	catHead := []string{
		"Category", "Responses", "Tool calls", "Output", "Cache written",
		"Cache read", "Input", "Unknown sessions", "Known cost (est.)",
	}
	catSep := []string{"---", "---", "---", "---", "---", "---", "---", "---", "---"}
	buf.WriteString(formatTableLine(catHead))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine(catSep))
	buf.WriteByte('\n')
	catRenderedRows := make([][]string, 0, len(rep.Categories))
	for _, row := range rep.Categories {
		cells := categoryRowCells(row, formatTokens)
		catRenderedRows = append(catRenderedRows, cells)
		buf.WriteString(formatTableLine(cells))
		buf.WriteByte('\n')
	}
	catTot := rep.CategoryTotal
	catTot.Category = Category("Total")
	catTotalCells := categoryRowCells(catTot, formatTokens)
	buf.WriteString(formatTableLine(catTotalCells))
	buf.WriteByte('\n')
	_, catColDiffs := costs.TableRoundingDiffs(catHead, catRenderedRows, catTotalCells, nil, -1, []int{3, 4, 5, 6, 8})
	if note := costs.FormatRoundingNote("## By category", nil, catColDiffs); note != "" {
		buf.WriteByte('\n')
		buf.WriteString(note)
		buf.WriteByte('\n')
	}

	// ## By item
	buf.WriteString("\n## By item\n\n")
	itemHead := []string{
		"Item", "First pass", "Fixes (round 0)", "Fixes (code review)",
		"Follow-up review", "Round", "Unclassified", "Mixed",
		"Unknown sessions", "Known cost (est.)",
	}
	itemSep := []string{"---", "---", "---", "---", "---", "---", "---", "---", "---", "---"}
	buf.WriteString(formatTableLine(itemHead))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine(itemSep))
	buf.WriteByte('\n')
	itemRenderedRows := make([][]string, 0, len(rep.Items))
	for _, row := range rep.Items {
		cells := itemRowCells(row)
		itemRenderedRows = append(itemRenderedRows, cells)
		buf.WriteString(formatTableLine(cells))
		buf.WriteByte('\n')
	}
	itemTot := rep.ItemTotal
	itemTot.Label = "Total"
	itemTotalCells := itemRowCells(itemTot)
	buf.WriteString(formatTableLine(itemTotalCells))
	buf.WriteByte('\n')
	itemRowDiffs, itemColDiffs := costs.TableRoundingDiffs(
		itemHead,
		itemRenderedRows,
		itemTotalCells,
		[]int{1, 2, 3, 4, 5, 6, 7},
		9,
		[]int{1, 2, 3, 4, 5, 6, 7, 9},
	)
	if note := costs.FormatRoundingNote("## By item", itemRowDiffs, itemColDiffs); note != "" {
		buf.WriteByte('\n')
		buf.WriteString(note)
		buf.WriteByte('\n')
	}

	// Coverage
	buf.WriteByte('\n')
	buf.WriteString(costs.FormatCoverageLine(rep.Coverage))
	buf.WriteByte('\n')

	// Optional absent/empty/unreadable board/events.jsonl note (never for team.tsv)
	if rep.Context.Events != "" && rep.Context.Events != costs.FileOK {
		fmt.Fprintf(&buf, "\nNote: board/events.jsonl is %s; item and rework step attribution are unavailable (shown under (round)).\n", rep.Context.Events)
	}

	// Optional missing-cost explanation
	if missing := costs.FormatMissingCostNote(rep.Coverage.UnknownSessions); missing != "" {
		buf.WriteByte('\n')
		buf.WriteString(missing)
		buf.WriteByte('\n')
	}

	// Token-unit and list-price footer
	buf.WriteByte('\n')
	buf.WriteString(footer)
	buf.WriteByte('\n')

	_, err := w.Write(buf.Bytes())
	return err
}
