package costs_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/costs"
)

func TestCosts_R6_AC12_RoundingHelpersAndDualAxisNote(t *testing.T) {
	t.Parallel()

	// 1. Exact USD and token differences, partial "+", and negative-value sign preservation.
	diffCases := []struct {
		name  string
		total string
		comps []string
		want  string
		ok    bool
	}{
		{"usd_positive", "0.03", []string{"0.01", "0.01"}, "+0.01", true},
		{"usd_negative", "0.03", []string{"0.02", "0.02"}, "-0.01", true},
		{"usd_ge_one_positive", "2.05", []string{"0.50", "0.50"}, "+1.05", true},
		{"usd_ge_one_negative", "0.50", []string{"1.00", "0.55"}, "-1.05", true},
		{"usd_partial_and_unknown", "0.03 +", []string{"0.01 +", "0.01", "?"}, "+0.01", true},
		{"token_k_positive", "999.9K", []string{"499.9K", "499.9K"}, "+0.1K", true},
		{"token_k_ge_one_positive", "3.5K", []string{"1.1K", "1.2K"}, "+1.2K", true},
		{"token_k_negative", "0.3K", []string{"0.2K", "0.2K"}, "-0.1K", true},
		{"token_m_positive", "1.00M", []string{"0.33M", "0.33M", "0.33M"}, "+0.01M", true},
		{"token_m_negative", "1.00M", []string{"0.34M", "0.34M", "0.33M"}, "-0.01M", true},
		{"negative_usd_sign_preserved", "-0.03", []string{"-0.01", "-0.01"}, "-0.01", true},
		{"negative_zero_cancellation", "0.00", []string{"-0.01", "0.01"}, "", false},
		{"zero_exact_usd", "0.30", []string{"0.25", "0.05"}, "", false},
		{"zero_all_zero", "0.00", []string{"0.00", "0.00"}, "", false},
		{"zero_partial_with_unknown", "0.30 +", []string{"0.30 +", "?"}, "", false},
		{"zero_token_k", "1000.0K", []string{"499.9K", "500.1K"}, "", false},
		{"absent_unknown_total", "?", []string{"0.01", "0.01"}, "", false},
		{"absent_empty_total", "", []string{"0.01", "0.01"}, "", false},
		{"absent_empty_components", "1.00", nil, "", false},
		{"absent_all_unknown_components", "0.01", []string{"?"}, "", false},
		{"absent_all_empty_components", "0.01", []string{"", " "}, "", false},
		{"malformed_three_decimals_paired", "1.00", []string{"0.50", "0.015"}, "", false},
		{"malformed_word_paired", "1.00", []string{"0.50", "bad"}, "", false},
		{"malformed_inner_plus_paired", "1.00", []string{"0.50", "1.+2"}, "", false},
		{"malformed_leading_plus_paired", "1.00", []string{"0.50", "+0.01"}, "", false},
		{"malformed_total", "1.005", []string{"0.50", "0.50"}, "", false},
		{"unit_mismatch_k_vs_m", "0.01M", []string{"0.1K"}, "", false},
		{"unit_mismatch_usd_vs_k", "0.03", []string{"0.01", "0.1K"}, "", false},
	}

	for _, tc := range diffCases {
		got, ok := costs.SignedRoundingDiff(tc.total, tc.comps)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("%s: SignedRoundingDiff(%q, %v) = (%q, %v), want (%q, %v)",
				tc.name, tc.total, tc.comps, got, ok, tc.want, tc.ok)
		}
	}

	// 2. Out-of-bounds safety on TableRoundingDiffs (must never panic).
	oobRows, oobCols := costs.TableRoundingDiffs(
		[]string{"Item", "Known cost (est.)"},
		[][]string{{"X"}},
		[]string{"Total", "0.03"},
		[]int{-1, 0, 5},
		99,
		[]int{-2, 1, 7},
	)
	if len(oobRows) != 0 || len(oobCols) != 0 {
		t.Fatalf("out-of-bounds TableRoundingDiffs = (%v, %v), want empty", oobRows, oobCols)
	}
	oobRows2, oobCols2 := costs.TableRoundingDiffs(
		[]string{"Item"},
		[][]string{{"X", "0.01", "0.03"}},
		[]string{"Total", "0.02", "0.03"},
		[]int{-1, 1, 5},
		2,
		[]int{1},
	)
	wantOOBRows2 := []costs.RoundingEntry{
		{Label: "X", Diff: "+0.02"},
		{Label: "Total", Diff: "+0.01"},
	}
	if !reflect.DeepEqual(oobRows2, wantOOBRows2) || len(oobCols2) != 0 {
		t.Fatalf("in-range total / short headers TableRoundingDiffs = (%+v, %+v), want (%+v, empty)", oobRows2, oobCols2, wantOOBRows2)
	}

	// 3. Full dual-axis TableRoundingDiffs -> FormatRoundingNote round-trip.
	// Data row "Round" and totalRow "Total" both have +0.01 horizontal diffs;
	// columns "Round" (-0.01) and "Known cost (est.)" (+0.01) have vertical diffs.
	headers := []string{"Item", "First pass", "Round", "Known cost (est.)"}
	rows := [][]string{
		{"X", "0.01", "0.01", "?"},
		{"Round", "0.02", "0.02", "0.05"},
	}
	totalRow := []string{"Total", "0.03 +", "0.02 +", "0.06 +"}

	rowDiffs, colDiffs := costs.TableRoundingDiffs(headers, rows, totalRow, []int{1, 2}, 3, []int{1, 2, 3})
	wantRows := []costs.RoundingEntry{
		{Label: "Round", Diff: "+0.01"},
		{Label: "Total", Diff: "+0.01"},
	}
	wantCols := []costs.RoundingEntry{
		{Label: "Round", Diff: "-0.01"},
		{Label: "Known cost (est.)", Diff: "+0.01"},
	}
	if !reflect.DeepEqual(rowDiffs, wantRows) {
		t.Fatalf("dual-axis rowDiffs = %+v, want %+v", rowDiffs, wantRows)
	}
	if !reflect.DeepEqual(colDiffs, wantCols) {
		t.Fatalf("dual-axis colDiffs = %+v, want %+v", colDiffs, wantCols)
	}

	note := costs.FormatRoundingNote("## By item", rowDiffs, colDiffs)
	wantNote := "Rounding difference in ## By item (displayed total minus sum of displayed known values): rows Round +0.01, Total +0.01; columns Round -0.01, Known cost (est.) +0.01."
	if note != wantNote {
		t.Fatalf("FormatRoundingNote dual-axis =\n%q\nwant:\n%q", note, wantNote)
	}
	if strings.HasPrefix(note, "Note:") {
		t.Fatalf("rounding note must not start with Note:: %q", note)
	}

	// 4. Single-axis formatting and empty-entry filtering.
	if got := costs.FormatRoundingNote("## By phase", nil, nil); got != "" {
		t.Fatalf("empty FormatRoundingNote = %q, want empty", got)
	}
	if got := costs.FormatRoundingNote("## By phase", []costs.RoundingEntry{{Label: " ", Diff: "+0.01"}}, []costs.RoundingEntry{{Label: "Output", Diff: ""}}); got != "" {
		t.Fatalf("blank-entry FormatRoundingNote = %q, want empty", got)
	}
	singleCol := costs.FormatRoundingNote("## By phase", nil, []costs.RoundingEntry{{Label: "Known cost (est.)", Diff: "+0.01"}})
	wantSingleCol := "Rounding difference in ## By phase (displayed total minus sum of displayed known values): column Known cost (est.) +0.01."
	if singleCol != wantSingleCol {
		t.Fatalf("single-column FormatRoundingNote = %q, want %q", singleCol, wantSingleCol)
	}
	singleRow := costs.FormatRoundingNote("## By item", []costs.RoundingEntry{{Label: "X", Diff: "-0.01"}}, nil)
	wantSingleRow := "Rounding difference in ## By item (displayed total minus sum of displayed known values): row X -0.01."
	if singleRow != wantSingleRow {
		t.Fatalf("single-row FormatRoundingNote = %q, want %q", singleRow, wantSingleRow)
	}
}
