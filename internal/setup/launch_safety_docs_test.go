package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The statements of R5.AC1, as the acceptance check lists them. They are written
// here without backticks: the documents are compared without them.
var answerStatements = []string{
	// Where the choice is recorded, which processes take it, and how to change
	// it during a round.
	"The choice is recorded in the plan's Telemetry line and in factory.env, and a start stores the choice it ran with in state/telemetry-choice/.",
	"The service, the commands of the workers, telemetry export, telemetry daemon and close take it.",
	"To change it during a round, stop the workers and the service, then edit the plan's line and the lines of factory.env, then start again.",
	// The yes and its lines.
	"The collector and full capture need their lines in factory.env, whatever the destination.",
	"The plan's Telemetry line must have its yes, in the one form that the factory recognises:",
	"- **Telemetry:** on, <collector>, <capture mode>",
	"Any other text means off.",
	"The line counts only under ## Goal, whose heading is not translated.",
	"A collector on this machine needs the same yes.",
	"The untouched line of the plan template, and lines taken from another round, are not an answer.",
	"A yes is for one round: init writes none in a new round, whatever template or product it comes from.",
}

// The statements of R5.AC2.
var recordStatements = []string{
	"Record every answer, off included, in the plan's Telemetry line and with uncommented lines of factory.env.",
	`For off, the plan's answer is off and the line is OTEL_EXPORTER_OTLP_ENDPOINT="".`,
	"For a collector, the plan's answer is on, <collector>, <capture mode>,",
	`and the lines are OTEL_EXPORTER_OTLP_ENDPOINT="<collector>" and FACTORY_OTEL_CAPTURE="<capture mode>", the capture mode metadata or full.`,
	"Write the answers off and on in this form in every language.",
}

// What only the running guide says.
var guideStatements = []string{
	"bin/factory telemetry status gives the settings of the shell where it runs.",
	"Before you tell the operator that telemetry is off, check the active choice with bin/factory agents up --dry-run",
	"Before the OK, compare the plan's answer, the plan: line of that preview, with its choice.",
	"bin/factory telemetry export, also with --final, and bin/factory telemetry daemon typed by hand need the same yes and lines.",
	"They never send more than the choice under which the round runs.",
	"close runs its final export exactly when that command would be allowed, and closing the round does not change what either may send.",
	"The choice of the last successful start is the most that is sent after close.",
	"Within that choice a yes and its lines still count after close: when only they are missing, writing them is enough",
	"They never let a command send more than that choice.",
	"This is done only when the operator asks to open the round again.",
	"These steps are not a recovery, and the rule never to restart a closed round stays.",
	"No export and no close opens a round, and a round closed by a round.closed event cannot be opened in this way.",
	"1. Stop the workers and the service that are left, where the command can do that in a closed round:",
	"2. Remove state/closed.",
	"3. Stop what could not be stopped before.",
	"4. Write the yes in the plan and its lines in factory.env, start again with the wider choice, and wait until that start has succeeded:",
	"Then run bin/factory close again.",
	"bin/factory telemetry sample only writes in the round.",
	"A setting in the environment wins over its line in factory.env when settings are read, even an empty one.",
	"This gives no permission to send",
	"In the environment of a worker's command, OTEL_SDK_DISABLED=true, an empty endpoint or metadata still narrows what that command does.",
	"Credentials left in a shell reach the service and the send commands started from it, and no worker's command.",
	"An export turned on late also sends the earlier history of the round.",
}

// What the documents said when an endpoint alone was enough.
var goneStatements = []string{
	"Set OTEL_EXPORTER_OTLP_ENDPOINT to the address of an OTLP/HTTP collector",
	"is off until OTEL_EXPORTER_OTLP_ENDPOINT is set",
	"Telemetry is off until OTEL_EXPORTER_OTLP_ENDPOINT",
	"Off while OTEL_EXPORTER_OTLP_ENDPOINT is empty.",
	"write its address to turn telemetry on",
	"turns telemetry on for every command started from it",
}

// plain is a text as the statements are written: without backticks, without the
// comment marks of factory.env, and with one space between words.
func plain(text string, comment bool) string {
	lines := strings.Split(strings.ReplaceAll(text, "`", ""), "\n")
	for i, line := range lines {
		if comment {
			line = strings.TrimPrefix(strings.TrimSpace(line), "#")
		}
		lines[i] = line
	}
	return strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
}

// sectionOf is the text from the line that begins with from to the next line
// that begins with to.
func sectionOf(t *testing.T, text, from, to string) string {
	t.Helper()
	start := strings.Index("\n"+text, "\n"+from)
	if start < 0 {
		t.Fatalf("no line begins with %q", from)
	}
	rest := text[start:]
	if end := strings.Index(rest, "\n"+to); end >= 0 {
		rest = rest[:end]
	}
	return rest
}

// missing lists the statements that text does not hold.
func missing(text string, statements []string) []string {
	var out []string
	for _, statement := range statements {
		if !strings.Contains(text, statement) {
			out = append(out, statement)
		}
	}
	return out
}

func TestLaunchSafetyR5AC1(t *testing.T) {
	root := repoRoot(t)
	read := func(name string) string {
		content, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	join := func(lists ...[]string) []string {
		var out []string
		for _, list := range lists {
			out = append(out, list...)
		}
		return out
	}

	documents := []struct {
		name, from, to string
		comment        bool
		statements     []string
	}{
		{name: "references/interview.md", from: "## 5. Writing the plan", to: "## 6. ", statements: join(answerStatements, recordStatements)},
		{name: "references/running.md", from: "## 11. Telemetry", to: "## 12. ", statements: join(answerStatements, guideStatements)},
		{name: "README.md", from: "## Telemetry", to: "## ", statements: answerStatements},
		{name: "SKILL.md", from: "## Scripts", to: "## ", statements: answerStatements},
		{name: "assets/factory/PLAN.md", from: "## Goal", to: "## ", statements: join(answerStatements, recordStatements)},
		{name: "assets/factory/factory.env", from: "# Telemetry:", to: "# Headers of every request", comment: true,
			statements: join(answerStatements, recordStatements)},
	}
	for _, document := range documents {
		t.Run(document.name, func(t *testing.T) {
			text := read(document.name)
			section := plain(sectionOf(t, text, document.from, document.to), document.comment)
			for _, statement := range missing(section, document.statements) {
				t.Errorf("the section %q does not say: %s", document.from, statement)
			}
			for _, statement := range document.statements {
				without := strings.ReplaceAll(section, statement, "")
				if got := missing(without, []string{statement}); len(got) != 1 {
					t.Errorf("a copy without the statement is not refused: %s", statement)
				}
			}
			if got := missing(plain(text, document.comment), goneStatements); len(got) != len(goneStatements) {
				t.Errorf("an old statement is still there: of %d only %d are gone", len(goneStatements), len(got))
			}
		})
	}

	// The steps of the running guide stand in their order.
	guide := plain(sectionOf(t, read("references/running.md"), "## 11. Telemetry", "## 12. "), false)
	last := -1
	for _, step := range []string{"1. Stop the workers", "2. Remove state/closed.", "3. Stop what could not", "4. Write the yes", "Then run bin/factory close again."} {
		at := strings.Index(guide, step)
		if at <= last {
			t.Errorf("the step %q does not follow the one before it", step)
		}
		last = at
	}

	// The rule for whoever takes over or recovers a round stays word for word.
	for name, rule := range map[string]string{
		"references/running.md":                "On an open unheld round do not resume; never restart a closed round.",
		"assets/factory/roles/orchestrator.md": "On an open unheld round do not resume; never restart a closed round.",
		"assets/factory/PLAN.md":               "Never resume an unheld round or restart a closed one.",
	} {
		if !strings.Contains(read(name), rule) {
			t.Errorf("%s does not keep the rule never to restart a closed round", name)
		}
	}

	// The recipe of the verify skill writes the records before it sends.
	recipe := plain(read(".agents/skills/verify-factory/features/telemetry-export.md"), false)
	first := strings.Index(recipe, "Write the synthetic yes and its lines first.")
	if first < 0 || first > strings.Index(recipe, "Generate exportable spool records.") {
		t.Error("the verify recipe does not write the yes and its lines before it sends")
	}
}
