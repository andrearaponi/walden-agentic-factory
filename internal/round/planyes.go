package round

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// TelemetryLabel starts the Telemetry line of a plan.
	TelemetryLabel = "- **Telemetry:**"
	// YesForm is the one text that the factory reads as a yes.
	YesForm = TelemetryLabel + " on, <collector>, <capture mode>"
)

var reYes = regexp.MustCompile(`^- \*\*Telemetry:\*\* on, (\S+), (metadata|full)\.?[ \r]*$`)

// ReadsAsYes reports whether a line has the text of a yes, whether or not the
// line counts, and returns the collector and the capture mode that it names.
// init and the rule use this one function.
func ReadsAsYes(line string) (collector, capture string, ok bool) {
	m := reYes.FindStringSubmatch(line)
	if m == nil || hasPrivatePart(m[1]) {
		return "", "", false
	}
	return CollectorOf(m[1]), m[2], true
}

// PlanAnswer is what the Telemetry line of a plan says. Everything that is not
// a yes is off; Cause then says why.
type PlanAnswer struct {
	Yes bool
	// SaysOff is true when the line that counts answers with the word off.
	SaysOff   bool
	Collector string
	Capture   string
	Cause     string
}

// ReadPlanAnswer reads the answer of the plan of a factory folder.
func ReadPlanAnswer(factoryDir string) PlanAnswer {
	path := filepath.Join(factoryDir, "PLAN.md")
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return PlanAnswer{Cause: "PLAN.md cannot be read"}
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return PlanAnswer{Cause: "PLAN.md cannot be read"}
	}
	return PlanAnswerOf(string(text))
}

// PlanAnswerOf reads the answer of a plan. The Telemetry line counts when it is
// the only one in the whole plan and stands under ## Goal, outside an HTML
// comment and a fenced code block.
func PlanAnswerOf(text string) PlanAnswer {
	var (
		inGoal, inComment bool
		fence             fenceMark
		lines             int
		counted           string
	)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSuffix(line, "\r")
		isLabel := strings.HasPrefix(line, TelemetryLabel)
		if isLabel {
			lines++
		}
		if fence.char != 0 {
			if fence.closedBy(line) {
				fence = fenceMark{}
			}
			continue
		}
		if !inComment {
			if opened, ok := openingFence(line); ok {
				fence = opened
				continue
			}
			switch {
			case strings.HasPrefix(line, "## "):
				inGoal = strings.TrimSpace(line[3:]) == "Goal"
			case strings.HasPrefix(line, "# "):
				inGoal = false
			case isLabel && inGoal:
				counted = line
			}
		}
		inComment = commentOpenAfter(line, inComment)
	}

	switch {
	case lines == 0:
		return PlanAnswer{Cause: "PLAN.md has no Telemetry line"}
	case lines > 1:
		return PlanAnswer{Cause: "PLAN.md has more than one Telemetry line"}
	case counted == "":
		return PlanAnswer{Cause: "the Telemetry line of PLAN.md is not under ## Goal, or is in a comment or a code block"}
	}
	collector, capture, ok := ReadsAsYes(counted)
	if !ok {
		off := strings.TrimRight(counted, " \r") == TelemetryLabel+" off"
		return PlanAnswer{SaysOff: off, Cause: "the Telemetry line of PLAN.md is not a yes"}
	}
	return PlanAnswer{Yes: true, Collector: collector, Capture: capture}
}

type fenceMark struct {
	char   byte
	length int
}

// openingFence reports whether a line opens a fenced code block.
func openingFence(line string) (fenceMark, bool) {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 || rest == "" || (rest[0] != '`' && rest[0] != '~') {
		return fenceMark{}, false
	}
	n := len(rest) - len(strings.TrimLeft(rest, rest[:1]))
	if n < 3 || (rest[0] == '`' && strings.Contains(rest[n:], "`")) {
		return fenceMark{}, false
	}
	return fenceMark{char: rest[0], length: n}, true
}

func (f fenceMark) closedBy(line string) bool {
	rest := strings.TrimLeft(line, " ")
	if len(line)-len(rest) > 3 {
		return false
	}
	after := strings.TrimLeft(rest, string(f.char))
	return len(rest)-len(after) >= f.length && strings.Trim(after, " \t") == ""
}

// commentOpenAfter follows the HTML comments of one line.
func commentOpenAfter(line string, open bool) bool {
	for {
		mark := "<!--"
		if open {
			mark = "-->"
		}
		i := strings.Index(line, mark)
		if i < 0 {
			return open
		}
		line = line[i+len(mark):]
		open = !open
	}
}
