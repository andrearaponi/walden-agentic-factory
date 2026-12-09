package view

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Carried text, the text that a caller gave, reaches a view only through quote,
// inline and cell, each told the place where it is written.

// place is where a carried string is written, as the set of the reader phrases
// that a script of the round matches there.
type place uint

// The groups of reader phrases.
const (
	markClosing  place = 1 << iota // DONE, BLOCKED, PAUSED
	markFactory                    // factory paused, factory resumed
	markReady                      // ready
	markDecision                   // (as recommended), (changed), (asked
	markQuestion                   // a leading question
	markDefault                    // decided by default
	markDot                        // the separator of a signal
)

// The places where carried text is written.
const (
	noMarks        place = 0 // a cell of the Items table, a blocking question
	inBoard              = markClosing
	inStatusLog          = markFactory | markReady
	inStatusQuote        = markFactory
	inDecision           = markDecision
	inBareDecision       = markDecision | markQuestion // a decision with no item
	inNonBlocking        = markDefault
	inSignal             = markDot
)

// quote writes a text as a Markdown quotation.
func quote(text string, p place) []string {
	var out []string
	for _, line := range splitLines(text) {
		if line == "" {
			out = append(out, ">")
		} else {
			out = append(out, "> "+mark(line, p))
		}
	}
	return out
}

// inline writes a carried string inside a generated line, on that one line.
func inline(s string, p place) string {
	joined := strings.Join(splitLines(s), " ")
	if end, _ := utf8.DecodeLastRuneInString(s); isBreak(end) {
		joined += " "
	}
	return mark(joined, p)
}

// cell writes a carried string in a cell of a table.
func cell(s string, p place) string { return strings.ReplaceAll(inline(s, p), "|", "&#124;") }

// isBreak says whether Python's str.splitlines, with which the telemetry reads
// a board, ends a line at the character.
func isBreak(r rune) bool {
	switch r {
	case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
		return true
	}
	return false
}

// splitLines splits a text as str.splitlines does: "\r\n" is one break, and a
// break at the end gives no empty line after it.
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var out []string
	start := 0
	for i, r := range s {
		if isBreak(r) {
			out = append(out, s[start:i])
			start = i + utf8.RuneLen(r)
		}
	}
	if start < len(s) {
		out = append(out, s[start:])
	}
	return out
}

// mark writes the first character of every reader phrase of the place as a
// numeric character reference, so that no script takes carried text for a line
// or a mark of its own. An "&#" of the text is written "&#38;#" everywhere, so
// that every reference of a view is one that was written here.
func mark(s string, p place) string {
	s = strings.ReplaceAll(s, "&#", "&#38;#")
	if p == noMarks {
		return s
	}
	runes := []rune(s)
	marked := make([]bool, len(runes))
	for i, r := range runes {
		starts := !isWord(runes, i-1) // a word may start here
		switch {
		case p&markClosing != 0 && starts && (exactly(runes, i, "DONE") || exactly(runes, i, "BLOCKED") ||
			exactly(runes, i, "PAUSED")),
			p&markFactory != 0 && (folded(runes, i, "factory paused") || folded(runes, i, "factory resumed")),
			p&markReady != 0 && starts && folded(runes, i, "ready") && !isWord(runes, i+len("ready")),
			p&markDecision != 0 && (folded(runes, i, "(as recommended)") || folded(runes, i, "(changed)") ||
				folded(runes, i, "(asked ")),
			p&markDefault != 0 && folded(runes, i, "decided by default"),
			p&markDot != 0 && r == '·' && (i == 0 || runes[i-1] == ' ') && (i == len(runes)-1 || runes[i+1] == ' '):
			marked[i] = true
		}
	}
	if p&markQuestion != 0 { // as the first word, after anything but a letter or a digit
		for i, r := range runes {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				if folded(runes, i, "question") && !isWord(runes, i+len("question")) {
					marked[i] = true
				}
				break
			}
		}
	}
	var out strings.Builder
	for i, r := range runes {
		if marked[i] {
			out.WriteString("&#" + strconv.Itoa(int(r)) + ";")
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

// isWord says whether there is a character of a word at i.
func isWord(runes []rune, i int) bool {
	return i >= 0 && i < len(runes) && (runes[i] == '_' || unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i]))
}

// exactly says whether the phrase, which is ASCII, stands at i.
func exactly(runes []rune, i int, phrase string) bool {
	if i+len(phrase) > len(runes) {
		return false
	}
	for k, want := range phrase {
		if runes[i+k] != want {
			return false
		}
	}
	return true
}

// folded says whether the phrase, in lower case, stands at i in any case, as
// Python's re.IGNORECASE finds it: with Go's simple folding, and with the
// dotless and the dotted i taken as i.
func folded(runes []rune, i int, phrase string) bool {
	if i+len(phrase) > len(runes) {
		return false
	}
	for k, want := range phrase {
		r := runes[i+k]
		if r == 'ı' || r == 'İ' {
			r = 'i'
		}
		same := r == want
		for f := unicode.SimpleFold(want); !same && f != want; f = unicode.SimpleFold(f) {
			same = r == f
		}
		if !same {
			return false
		}
	}
	return true
}
