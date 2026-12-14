package costs

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// RoundingEntry is one non-zero signed rounding difference on a single row or column.
type RoundingEntry struct {
	Label string
	Diff  string
}

type decimalKind int

const (
	decimalUSD decimalKind = iota + 1
	decimalK
	decimalM
)

func (k decimalKind) formatSpec() (decimals int, scale int64, suffix string) {
	switch k {
	case decimalK:
		return 1, 10, "K"
	case decimalM:
		return 2, 100, "M"
	default:
		return 2, 100, ""
	}
}

func allASCIIDigits(s string) bool {
	if len(s) == 0 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func parseDisplayValue(raw string) (scaled int64, kind decimalKind, ok bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "?" {
		return 0, 0, false
	}

	num := trimmed
	switch {
	case strings.HasSuffix(trimmed, " +"):
		num = strings.TrimSpace(strings.TrimSuffix(trimmed, " +"))
		kind = decimalUSD
	case strings.HasSuffix(trimmed, "K"):
		num = strings.TrimSuffix(trimmed, "K")
		kind = decimalK
	case strings.HasSuffix(trimmed, "M"):
		num = strings.TrimSuffix(trimmed, "M")
		kind = decimalM
	default:
		kind = decimalUSD
	}

	neg := false
	if strings.HasPrefix(num, "-") {
		neg = true
		num = num[1:]
	}

	decimals, scale, _ := kind.formatSpec()
	wholeStr, fracStr, hasDot := strings.Cut(num, ".")
	if !hasDot || len(wholeStr) == 0 || len(fracStr) != decimals {
		return 0, 0, false
	}
	if !allASCIIDigits(wholeStr) || !allASCIIDigits(fracStr) {
		return 0, 0, false
	}

	whole, err := strconv.ParseInt(wholeStr, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	frac, err := strconv.ParseInt(fracStr, 10, 64)
	if err != nil {
		return 0, 0, false
	}
	if whole > (math.MaxInt64-frac)/scale {
		return 0, 0, false
	}

	val := whole*scale + frac
	if neg {
		val = -val
	}
	return val, kind, true
}

func formatSignedDecimal(delta int64, kind decimalKind) string {
	decimals, scale, suffix := kind.formatSpec()
	sign := "+"
	abs := delta
	if delta < 0 {
		sign = "-"
		abs = -delta
	}
	whole := abs / scale
	frac := abs % scale
	if decimals == 1 {
		return fmt.Sprintf("%s%d.%d%s", sign, whole, frac, suffix)
	}
	return fmt.Sprintf("%s%d.%02d%s", sign, whole, frac, suffix)
}

// SignedRoundingDiff returns the exact signed decimal difference
// (displayed total - sum of displayed known components) in the same displayed
// unit and precision for rendered USD ("%.2f", "%.2f +", "?", "") and token
// ("%.1fK", "%.2fM") display strings.
//
// Returns ("", false) when total is "?", "", or malformed; when components has
// zero parseable known values (empty slice or all "?"/""); when any component
// is malformed or uses a different displayed unit than total; or when the exact
// integer difference is zero.
func SignedRoundingDiff(total string, components []string) (string, bool) {
	totalVal, totalKind, totalOK := parseDisplayValue(total)
	if !totalOK {
		return "", false
	}

	var sum int64
	knownCount := 0
	for _, comp := range components {
		trimmed := strings.TrimSpace(comp)
		if trimmed == "" || trimmed == "?" {
			continue
		}
		v, k, ok := parseDisplayValue(trimmed)
		if !ok || k != totalKind {
			return "", false
		}
		sum += v
		knownCount++
	}

	if knownCount == 0 {
		return "", false
	}

	delta := totalVal - sum
	if delta == 0 {
		return "", false
	}
	return formatSignedDecimal(delta, totalKind), true
}

// TableRoundingDiffs computes all non-zero signed rounding differences for one
// rendered table across optional horizontal rows and optional vertical columns.
// Out-of-bounds indices are skipped safely without panicking.
func TableRoundingDiffs(
	headers []string,
	rows [][]string,
	totalRow []string,
	rowCheckColIndices []int,
	rowTotalColIndex int,
	colCheckIndices []int,
) (rowDiffs []RoundingEntry, colDiffs []RoundingEntry) {
	if len(rowCheckColIndices) > 0 && rowTotalColIndex >= 0 {
		checkRow := func(row []string) {
			if len(row) == 0 || rowTotalColIndex >= len(row) {
				return
			}
			comps := make([]string, 0, len(rowCheckColIndices))
			for _, idx := range rowCheckColIndices {
				if idx >= 0 && idx < len(row) {
					comps = append(comps, row[idx])
				}
			}
			if diff, ok := SignedRoundingDiff(row[rowTotalColIndex], comps); ok {
				rowDiffs = append(rowDiffs, RoundingEntry{
					Label: strings.TrimSpace(row[0]),
					Diff:  diff,
				})
			}
		}
		for _, row := range rows {
			checkRow(row)
		}
		if len(totalRow) > 0 {
			checkRow(totalRow)
		}
	}

	if len(colCheckIndices) > 0 && len(totalRow) > 0 {
		for _, colIdx := range colCheckIndices {
			if colIdx < 0 || colIdx >= len(totalRow) || colIdx >= len(headers) {
				continue
			}
			comps := make([]string, 0, len(rows))
			for _, row := range rows {
				if colIdx < len(row) {
					comps = append(comps, row[colIdx])
				}
			}
			if diff, ok := SignedRoundingDiff(totalRow[colIdx], comps); ok {
				colDiffs = append(colDiffs, RoundingEntry{
					Label: strings.TrimSpace(headers[colIdx]),
					Diff:  diff,
				})
			}
		}
	}

	return rowDiffs, colDiffs
}

func filterRoundingEntries(entries []RoundingEntry) []RoundingEntry {
	out := make([]RoundingEntry, 0, len(entries))
	for _, e := range entries {
		label := strings.TrimSpace(e.Label)
		diff := strings.TrimSpace(e.Diff)
		if label == "" || diff == "" {
			continue
		}
		out = append(out, RoundingEntry{Label: label, Diff: diff})
	}
	return out
}

func formatRoundingAxis(singular, plural string, entries []RoundingEntry) string {
	if len(entries) == 0 {
		return ""
	}
	parts := make([]string, len(entries))
	for i, e := range entries {
		parts[i] = e.Label + " " + e.Diff
	}
	prefix := plural
	if len(entries) == 1 {
		prefix = singular
	}
	return prefix + " " + strings.Join(parts, ", ")
}

// FormatRoundingNote formats one outside-the-table rounding-difference sentence
// for tableHeading (for example "## By phase", "## By category", or "## By item").
// Returns "" when both rowDiffs and colDiffs have zero non-empty entries.
// Never starts with "Note:".
func FormatRoundingNote(tableHeading string, rowDiffs, colDiffs []RoundingEntry) string {
	rows := filterRoundingEntries(rowDiffs)
	cols := filterRoundingEntries(colDiffs)
	if len(rows) == 0 && len(cols) == 0 {
		return ""
	}
	axes := make([]string, 0, 2)
	if s := formatRoundingAxis("row", "rows", rows); s != "" {
		axes = append(axes, s)
	}
	if s := formatRoundingAxis("column", "columns", cols); s != "" {
		axes = append(axes, s)
	}
	return fmt.Sprintf(
		"Rounding difference in %s (displayed total minus sum of displayed known values): %s.",
		strings.TrimSpace(tableHeading),
		strings.Join(axes, "; "),
	)
}
