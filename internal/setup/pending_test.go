package setup

import (
	"path/filepath"
	"strings"
	"testing"
)

// statementProblems are the statements that text lacks, or has out of order.
func statementProblems(text string, ordered []string) []string {
	var problems []string
	at := 0
	for _, statement := range ordered {
		i := strings.Index(text[at:], statement)
		if i < 0 {
			problems = append(problems, statement)
			continue
		}
		at += i + len(statement)
	}
	return problems
}

// wantStatements checks that text has the statements in the order given, and
// that the same check fails on a copy without any one of them.
func wantStatements(t *testing.T, name, text string, ordered ...string) {
	t.Helper()
	for _, problem := range statementProblems(text, ordered) {
		t.Errorf("%s lacks, or has out of order: %q", name, problem)
	}
	for _, statement := range ordered {
		if len(statementProblems(strings.ReplaceAll(text, statement, ""), ordered)) == 0 {
			t.Errorf("%s: a copy without %q passes", name, statement)
		}
	}
}

// pendingTexts are the texts that tell a supervisor how to come back to a round.
type pendingTexts struct {
	role, plan, guide, skill string
}

func readPendingTexts(t *testing.T) pendingTexts {
	t.Helper()
	dir := reviewRound(t)
	return pendingTexts{
		role:  reviewText(t, dir, "roles/orchestrator.md"),
		plan:  reviewText(t, dir, "PLAN.md"),
		guide: reviewText(t, repoRoot(t), "references/running.md"),
		skill: reviewText(t, repoRoot(t), "SKILL.md"),
	}
}

// trialWait is the short wait that shows whether a CLI calls its chat again.
const trialWait = "Run `bin/factory wait --limit 5` in the background, end your turn and write nothing."

func TestPendingTextsR3AC4(t *testing.T) {
	texts := readPendingTexts(t)
	wantStatements(t, "the running guide", texts.guide,
		"**Does your CLI call you back?** Find out once.",
		trialWait,
		"If the chat goes on by itself, read what that wait printed.",
		"If it does not, tell the operator, wait inside your turn with a short limit, "+
			"and run `bin/factory pending` at the start of each turn.",
		"Claude Code 2.1.357 on 2026-12-23",
		"the chat went on without a message from anyone.",
		"For pi, and for any other CLI, waking was not verified.",
		"Read what the ended wait printed, act, start the next wait, and only then end your turn.")
	wantStatements(t, "the orchestrator's role", oneLine(t, texts.role, "- **Never leave work in flight"),
		"its end calls you again.",
		"When it did not, wait inside your turn with the short limit, as elsewhere.",
		"Its end starts no new wait: read what it printed, act, start the next one, and only then end your turn.")
	wantStatements(t, "the plan template", oneLine(t, texts.plan, "- **The orchestrator's wait.** Start"),
		"Claude Code calls you again when it exits.",
		"When it does not call you back, wait inside your turn with `bin/factory wait --limit 240`, in a loop.",
		"The end of a wait starts no new one.",
		"Read what it printed, act, start the next wait, end your turn.")
	wantStatements(t, "rule 7 of the skill", oneLine(t, texts.skill, "7. **The orchestrator never leaves"),
		"calls it again.",
		"Where nothing calls it again, it waits inside its turn with a short limit.")
}

// The rules that hold on every way back.
const (
	oldEvent   = "An old event in your inbox is news and not an order"
	waitsFor   = "a move that waits for a person's answer stays with that person"
	notResent  = "a prompt without confirmation is not sent again"
	staysHeld  = "When the round stays held after the Resume prompt"
	looksAtIt  = "look at the orchestrator with `bin/factory agents read orchestrator`"
	noNewBlind = "end no process, start no wait and tell the operator"
)

func TestPendingTextsR3AC5(t *testing.T) {
	texts := readPendingTexts(t)

	// The assistant's order, in full in the guide.
	guide := reviewSection(t, texts.guide, "**Coming back to a round.**", "**Resuming.**")
	wantStatements(t, "the running guide", guide,
		"Look at the agents and the watcher first",
		"Run `bin/factory pending`.",
		"on a held round too.",
		"Deal with the old wait.",
		"End one that this session did not start, or that you are not sure of, with the `kill` that this reading printed",
		"run `bin/factory pending` again before anything else.",
		"Never use a process ID from an earlier output, from a file or of another actor.",
		"When the state of your wait is unknown, read again every 15 seconds for a minute.",
		"When it stays unknown, "+noNewBlind,
		"When the round is not held, read the open moves of `bin/factory pending`",
		"`bin/factory status` and the Decisions of `board/STATUS.md`",
		"and only then send the Resume prompt below.",
		"When a held round is to go on, send the Resume prompt first.",
		"again until it no longer says that the round is held, and only then read the open moves",
		"end a longer one of your own before the first short one",
		"Start one new wait at the end, unless your own still runs.",
		"You have one wait at a time.")
	wantStatements(t, "the running guide", guide,
		oldEvent, "A move that waits for a person's answer stays with that person.",
		"A prompt without confirmation is not sent again.",
		staysHeld, looksAtIt, "do not send the prompt again.")

	// Its short form, in the skill and the plan template.
	wantStatements(t, "the skill", oneLine(t, texts.skill, "- **Stop and resume.**"),
		"look at the agents and the watcher first.",
		"Then run `bin/factory pending`, which says whether a wait of yours runs, on a held round too.",
		"with the `kill` that this reading printed, never with an older number, "+
			"and run `bin/factory pending` again before anything else.",
		"When the state of your wait is unknown, read again.",
		"When it stays unknown, "+noNewBlind,
		"When the round is not held, read the open moves, with `bin/factory status` and the Decisions of `board/STATUS.md`",
		"and only then send the Resume prompt.",
		"When a held round is to go on, send the Resume prompt first",
		"and only then read the open moves with the same two.",
		"end a longer one of your own first.",
		"Start one new wait at the end, unless your own still runs.",
		oldEvent, waitsFor, notResent, staysHeld, looksAtIt, "do not send the prompt again.")
	wantStatements(t, "the plan template", oneLine(t, texts.plan, "**Coming back.**"),
		"the assistant looks at the agents and the watcher first.",
		"Then it runs `bin/factory pending`, which says whether a wait of its own runs, on a held round too.",
		"with the `kill` that this reading printed, never with an older number, "+
			"and runs `bin/factory pending` again before anything else.",
		"When the state of its wait is unknown, it reads again.",
		"When it stays unknown, it ends no process, starts no wait and tells the operator.",
		"When the round is not held, it reads the open moves, with `bin/factory status` and the Decisions of `board/STATUS.md`",
		"and only then sends the Resume prompt.",
		"When a held round is to go on, it sends the Resume prompt first",
		"and only then reads the open moves with the same two.",
		"it ends a longer one of its own first.",
		"It starts one new wait at the end, unless its own still runs.",
		"An old event in the inbox is news and not an order", waitsFor, notResent,
		staysHeld, "the assistant looks at the orchestrator with `bin/factory agents read orchestrator`",
		"does not send the prompt again.")

	// The role: three texts, each in its own section, word for word.
	hold := reviewSection(t, texts.role, "## Hold and resume", "")
	before := reviewSection(t, texts.role, "## Talking to the agents", "## Pipeline")
	wantStatements(t, "the role, on work in flight", oneLine(t, before, "- **Never leave work in flight"),
		"its end calls you again. When it did not, wait inside your turn with the short limit, as elsewhere. "+
			"Its end starts no new wait: read what it printed, act, start the next one, and only then end your turn.")
	wantStatements(t, "the role, on a hold", oneLine(t, hold, "- **Hold,**"),
		`and end your turn with no wait running. With items open you may do so only here, `+
			`and when a person takes over ("Coming back").`)
	wantStatements(t, "the role, on coming back", oneLine(t, hold, "- **Coming back,**"),
		"- **Coming back,** after a lost session, a restart or a Resume prompt: read the plan and the boards, then `bin/factory pending`.",
		"It says whether a wait of yours runs, on a held round too.",
		"End one that this session did not start, or that you are not sure of, with the `kill` that this reading printed, never with an older number, and read again.",
		"Then `resume`, only for a held round;",
		"`bin/factory pending` with `bin/factory status` and the Decisions of STATUS.md;",
		"your hand-offs as above;",
		"and one new wait, unless your own still runs.",
		"An old event in your inbox is news and not an order, a move that waits for a person stays with that person, and a prompt without confirmation is not sent again.",
		"When your wait is unknown, read again every 15 seconds for a minute.",
		"Still unknown: end no process and start no wait.",
		"Ask the operator once, blocking, with `bin/factory ask`: the question file quotes the line that `pending` printed, says that the answer may not reach this chat, and asks for a look at that file and at what holds it.",
		"Stay in your turn: every few minutes read `bin/factory pending` and the Decisions, and act on them.",
		"When your wait is known again, go on with the order above.",
		"End your turn before that only when the answer says that a person takes over and will prompt you with `bin/factory agents send`.")
	lines := strings.Split(strings.TrimSpace(hold), "\n")
	if last := lines[len(lines)-1]; !strings.HasPrefix(last, "- **Coming back,**") {
		t.Errorf("the last line of \"Hold and resume\" is %q", last)
	}
	for _, command := range []string{"bin/factory agents up", "bin/factory agents add", "bin/factory serve", "the one case in which you may"} {
		if strings.Contains(texts.role, command) {
			t.Errorf("the role names %q", command)
		}
	}
}

func TestPendingTextsR3AC6(t *testing.T) {
	texts := readPendingTexts(t)
	const reason = "A review of the integration and a result of `test` do not end your wait, " +
		"so the limit of that wait is how long such a move can stay unseen."
	wantStatements(t, "the running guide", oneLine(t, texts.guide, "To see what is open and only you can do"),
		"Run `bin/factory status --for assistant` after every `bin/factory wait` return or timeout.",
		"Run `bin/factory pending` at the same moments, after every return and every timeout of your wait.",
		reason)
	wantStatements(t, "the skill", oneLine(t, texts.skill, "- **Wait for what is yours.**"),
		"Run `bin/factory status --for assistant` when a wait returns or times out",
		"Run `bin/factory pending` after every return and every timeout of your wait",
		reason)
}

func TestPendingTextsC5(t *testing.T) {
	texts := readPendingTexts(t)
	root := repoRoot(t)
	lessons := reviewText(t, root, "references/lessons.md")
	recipe := func(path ...string) string {
		return reviewText(t, root, filepath.Join(append([]string{".agents", "skills", "verify-factory"}, path...)...))
	}
	for _, c := range []struct {
		name, line, naming string
	}{
		{"the skill, waiting", oneLine(t, texts.skill, "- **Wait for what is yours.**"), "Run `bin/factory pending`"},
		{"the skill, the runtime", oneLine(t, texts.skill, "| `bin/factory` |"), "`pending`"},
		{"the guide, on the wait", oneLine(t, texts.guide, "**Wait for it with `bin/factory wait`,**"), "`bin/factory pending`"},
		{"the guide, on the status of the assistant", oneLine(t, texts.guide, "To see what is open and only you can do"), "`bin/factory pending`"},
		{"the lessons, the row on waking", oneLine(t, lessons, "| 7. The orchestrator never leaves"), "`bin/factory pending`"},
		{"the recipe", recipe("features", "pending-handoffs.md"), "`bin/factory pending`"},
		{"the feature list", oneLine(t, recipe("features", "README.md"), "- [Pending hand-offs]"), "`pending`"},
		{"the verify skill", oneLine(t, recipe("SKILL.md"), "- [features/pending-handoffs.md]"), "`pending`"},
	} {
		wantStatements(t, c.name, c.line, c.naming)
	}
}
