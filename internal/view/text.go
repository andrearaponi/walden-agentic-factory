package view

import "strings"

// Carried text, the text that a caller gave, reaches a view only through quote,
// inline and cell, each told the place where it is written.

// place is where a carried string is written, as the set of the reader phrases
// that a script of the round matches there.
type place uint

const noMarks place = 0

// quote writes a text as a Markdown quotation.
func quote(text string, p place) []string {
	if text == "" {
		return nil
	}
	var out []string
	for _, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		out = append(out, strings.TrimSuffix("> "+line, " "))
	}
	return out
}

// inline writes a carried string inside a generated line.
func inline(s string, p place) string { return strings.ReplaceAll(s, "\n", " ") }

// cell writes a carried string in a cell of a table.
func cell(s string, p place) string { return inline(s, p) }
