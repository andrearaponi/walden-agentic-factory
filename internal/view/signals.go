package view

import (
	"bytes"
	"fmt"
	"strings"
	"time"
)

// signals lists the lines of the Signals block of RETRO.md.
func (j *journal) signals(zone *time.Location) []string {
	var out []string
	for _, e := range j.entries {
		if e.Type == "signal" {
			out = append(out, "- "+localTime(e.At, zone)+" · "+e.Actor+" · "+
				inline(e.text("fact"), inSignal)+" · "+inline(e.text("source"), inSignal))
		}
	}
	return out
}

// The lines around the Signals block of RETRO.md. The rest of the file is a
// document that people write.
const (
	beginSignals = "<!-- factory: signals, generated from board/events.jsonl; add one with factory signal -->"
	endSignals   = "<!-- factory: end of signals -->"
)

// splice returns RETRO.md with the Signals block of these lines, and every byte
// outside the block as it was. A file with no block gets one at the end of its
// Signals section, and a file with no such section gets the section.
func splice(content []byte, signals []string) ([]byte, error) {
	block := beginSignals + "\n"
	for _, line := range signals {
		block += line + "\n"
	}
	block += endSignals + "\n"

	rows := bytes.SplitAfter(content, []byte("\n"))
	var begins, ends []int // the offsets of the lines of the markers
	var afterEnd int
	section, last := -1, 0 // the Signals section, and the offset after its last line that is not empty
	inside := false
	offset := 0
	for _, row := range rows {
		line := strings.TrimRight(string(row), " \t\r\n")
		switch line {
		case beginSignals:
			begins = append(begins, offset)
		case endSignals:
			ends = append(ends, offset)
			afterEnd = offset + len(row)
		}
		switch {
		case section < 0 && strings.HasPrefix(line, "## ") && strings.EqualFold(strings.TrimSpace(line[3:]), "signals"):
			section, inside = offset, true
		case strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## "):
			inside = false
		}
		offset += len(row)
		if inside && line != "" {
			last = offset
		}
	}

	wrong := func(marker, how string) error {
		return fmt.Errorf("the line %q %s: the file is left as it is", marker, how)
	}
	switch {
	case len(begins) > 1:
		return nil, wrong(beginSignals, "is there twice")
	case len(ends) > 1:
		return nil, wrong(endSignals, "is there twice")
	case len(begins) == 1 && len(ends) == 0:
		return nil, wrong(endSignals, "is missing")
	case len(ends) == 1 && (len(begins) == 0 || begins[0] > ends[0]):
		return nil, wrong(beginSignals, "is missing before "+endSignals)
	}

	var out []byte
	switch {
	case len(begins) == 1:
		if !bytes.HasSuffix(content[:afterEnd], []byte("\n")) {
			block = strings.TrimSuffix(block, "\n")
		}
		out = append(append(append(out, content[:begins[0]]...), block...), content[afterEnd:]...)
	case section >= 0:
		out = append(out, content[:last]...)
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		out = append(append(out, block...), content[last:]...)
	default:
		out = append(out, content...)
		if len(out) > 0 {
			if !bytes.HasSuffix(out, []byte("\n")) {
				out = append(out, '\n')
			}
			out = append(out, '\n')
		}
		out = append(out, "## Signals\n\n"+block...)
	}
	return out, nil
}
