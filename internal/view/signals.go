package view

import "time"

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
