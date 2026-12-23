package status

import (
	"fmt"
	"io"
	"math"
)

// FormatText writes a human-readable status report matching the sections and
// Attention ordering of Data.
func FormatText(w io.Writer, res *Result) error {
	if res == nil || res.Data == nil {
		return nil
	}
	d := res.Data
	if _, err := fmt.Fprintf(w, "== Agents (%s)\n", d.At); err != nil {
		return err
	}
	for _, ag := range d.Agents {
		note := ""
		if ag.TakenByPane != "" {
			note = fmt.Sprintf("  <- the name is used by another agent in terminal %s", ag.TakenByPane)
		} else if ag.Cause != "" {
			note = "  <- " + ag.Cause
		} else {
			switch ag.Status {
			case "blocked":
				note = "  <- check the terminal for a question or approval"
			case "error":
				note = "  <- inspect the terminal for the error"
			case "idle", "done":
				note = "  (free)"
			}
		}
		if _, err := fmt.Fprintf(w, "  %-26s %-13s %s%s\n", ag.Name, ag.Role, ag.Status, note); err != nil {
			return err
		}
	}
	if !d.Herdr {
		if _, err := fmt.Fprintln(w, "  (Herdr is not reachable from here: check the selected session and factory agents list)"); err != nil {
			return err
		}
	}

	openCount := 0
	for _, it := range d.Items {
		if it.Open {
			openCount++
		}
	}
	if _, err := fmt.Fprintf(w, "== Items (%d, %d open)\n", len(d.Items), openCount); err != nil {
		return err
	}
	for _, it := range d.Items {
		if _, err := fmt.Fprintf(w, "  %-8s %-30s %s\n", cutRunes(it.Item, 8), cutRunes(it.Feature, 30), cutRunes(it.Phase, 96)); err != nil {
			return err
		}
	}

	if len(d.Health) > 0 {
		if _, err := fmt.Fprintln(w, "== Health"); err != nil {
			return err
		}
		for _, entry := range d.Health {
			for _, l := range entry {
				if _, err := fmt.Fprintln(w, l.Cut()); err != nil {
					return err
				}
			}
		}
	}

	if _, err := fmt.Fprintf(w, "== Waiting on the operator: %d blocking, %d non-blocking\n",
		len(d.Waiting.Blocking), len(d.Waiting.NonBlocking)); err != nil {
		return err
	}
	for _, q := range d.Waiting.Blocking {
		if _, err := fmt.Fprintf(w, "  %s\n", cutRunes(formatQuestionLine(q), 150)); err != nil {
			return err
		}
	}

	if res.Pending != nil {
		if err := formatPendingAssistant(w, res.Pending); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintln(w, "== Exclusive resources (shared by every factory on this machine)"); err != nil {
		return err
	}
	if len(d.Resources) == 0 {
		none := "  none in use"
		if d.ResourcesUnknown {
			none = "  unknown: the lock folder cannot be listed"
		}
		if _, err := fmt.Fprintln(w, none); err != nil {
			return err
		}
	} else {
		for _, r := range d.Resources {
			if r.State == "dirty" {
				mark := ""
				if r.Mark != nil {
					mark = *r.Mark
				}
				shownMark := cutRunes(mark, 130)
				if shownMark == "" {
					shownMark = "(its mark cannot be read)"
				}
				if _, err := fmt.Fprintf(w, "  %s: DIRTY: %s\n", r.Name, shownMark); err != nil {
					return err
				}
			} else {
				if _, err := fmt.Fprintf(w, "  %s: held by %s: %s\n", r.Name, r.By, cutRunes(r.Owner, 110)); err != nil {
					return err
				}
			}
		}
	}
	if _, err := fmt.Fprintf(w, "  disk of the factory folder: %.0f GB free\n", math.Round(d.DiskFreeGB)); err != nil {
		return err
	}

	if _, err := fmt.Fprintln(w, "== Last events"); err != nil {
		return err
	}
	for _, ev := range d.Events {
		line := ev.Text
		if ev.At != nil && *ev.At != "" {
			line = *ev.At + " — " + line
		}
		if _, err := fmt.Fprintf(w, "  %s\n", cutRunes(line, 170)); err != nil {
			return err
		}
	}

	if res.Serve != "" {
		if _, err := fmt.Fprintln(w, res.Serve); err != nil {
			return err
		}
	}

	if res.Telemetry != "" {
		if _, err := fmt.Fprintln(w, res.Telemetry); err != nil {
			return err
		}
	}

	if len(d.Attention) > 0 {
		if _, err := fmt.Fprintln(w, "== Attention"); err != nil {
			return err
		}
		for _, msg := range d.Attention {
			if _, err := fmt.Fprintf(w, "  ! %s\n", msg); err != nil {
				return err
			}
		}
	}
	return nil
}

func formatQuestionLine(q Question) string {
	prefix := ""
	if q.Number != nil && *q.Number != "" {
		prefix = *q.Number
	}
	meta := ""
	if q.Asked != nil && *q.Asked != "" {
		meta = *q.Asked
		if q.Item != nil && *q.Item != "" {
			meta += ", " + *q.Item
		}
	}
	if prefix != "" && meta != "" {
		return fmt.Sprintf("%s (%s) — %s", prefix, meta, q.Text)
	}
	if prefix != "" {
		return fmt.Sprintf("%s — %s", prefix, q.Text)
	}
	return q.Text
}

func cutRunes(s string, width int) string {
	runes := []rune(s)
	if len(runes) <= width || width <= 0 {
		return s
	}
	return string(runes[:width-1]) + "…"
}
