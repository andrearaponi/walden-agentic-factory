package setup

// The texts that a round gets, and the guide of the assistant, on the choices of
// the operator. Each clause is written here and looked for where its reader
// finds it: a part of the plan, a bullet of a role, a section of a guide. A
// missing file, part or bullet fails.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// choicesPart gives the part "Choices" of a plan, from its heading to the next
// section.
func choicesPart(t *testing.T, dir string) string {
	t.Helper()
	plan := reviewText(t, dir, "PLAN.md")
	return reviewSection(t, plan, "\n### Choices\n", "\n## ")
}

// rule gives the one line of the part "Choices" that starts so.
func rule(t *testing.T, part, start string) string {
	t.Helper()
	return oneLine(t, part, start)
}

// oneLine gives the only line of a text that starts so.
func oneLine(t *testing.T, text, start string) string {
	t.Helper()
	var found []string
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, start) {
			found = append(found, line)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%d lines start with %q, want one", len(found), start)
	}
	return found[0]
}

const (
	choiceHead = "| Choice | State | Items | The operator's words | Source | Who gets it, and how |"
	needHead   = "| Item | Need, or unknown source | Evidence |"
)

// wantRule compares a rule of the plan whole: a sentence that is there does not
// stop another next to it from saying the opposite.
func wantRule(t *testing.T, start, want string) {
	t.Helper()
	if got := rule(t, choicesPart(t, reviewRound(t)), start); got != want {
		t.Errorf("rule %q:\ngot:  %s\nwant: %s", start, got, want)
	}
}

func TestChoicesR4AC2Plan(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "#!/bin/sh\n")
	init := func(t *testing.T, o Options) {
		t.Helper()
		var out bytes.Buffer
		o.Skill, o.Executable, o.Stdout, o.Stderr = skill, exe, &out, &out
		if err := Run(o); err != nil {
			t.Fatalf("init: %v\n%s", err, &out)
		}
	}
	base := t.TempDir()
	round := filepath.Join(base, "round")
	init(t, Options{Mode: ModeRound, Dir: round, Name: "first", Prefix: "a"})

	part := choicesPart(t, round)
	row := oneLine(t, part, "| <technology and version, or skill> |")
	reviewClauses(t, part, choiceHead, "Write \"none\" in a table with no row.",
		"What a repository already uses is a fact")
	cells := strings.Split(strings.Trim(row, "|"), "|")
	if len(cells) != 6 {
		t.Fatalf("%d cells in the first table, want six: %s", len(cells), row)
	}
	reviewClauses(t, cells[1], "<required, allowed, declined or open>")
	reviewClauses(t, cells[5], "for a skill: each agent, with the name it sees or the path of the file",
		"for a way around a mark, the mark and the yes to that way")

	// A filled plan goes into a product, and the product into a new round.
	plan := reviewText(t, round, "PLAN.md")
	need := oneLine(t, part, "| <id> |")
	filled := strings.Replace(plan, row, `| ZZ-SDK 9 | declined | Q7 | "not now, the release is near" | ticket 12 |  |`, 1)
	filled = strings.Replace(filled, need, "| Q7 | ZZ-need | ZZ-form |", 1)
	if err := os.WriteFile(filepath.Join(round, "PLAN.md"), []byte(filled), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := choicesPart(t, round); !strings.Contains(got, "| ZZ-SDK 9 |") || !strings.Contains(got, "| Q7 | ZZ-need |") {
		t.Fatalf("the filled round does not have its rows:\n%s", got)
	}

	product := filepath.Join(base, "product")
	init(t, Options{Mode: ModeNewProduct, Product: product, From: round})
	next := filepath.Join(base, "next")
	init(t, Options{Mode: ModeRound, Dir: next, Name: "next", Prefix: "b", Product: product})
	for label, dir := range map[string]string{"product": filepath.Join(product, "factory"), "new round": next} {
		text := reviewText(t, dir, "PLAN.md")
		if strings.Contains(text, "ZZ-") {
			t.Errorf("%s keeps a row of the old round", label)
		}
		queue := reviewSection(t, text, "\n## Queue\n", "\n## ")
		if strings.Count(text, "\n### Choices\n") != 1 || !strings.Contains(queue, "\n### Choices\n") {
			t.Errorf("%s: no part Choices inside Queue", label)
			continue
		}
		part := choicesPart(t, dir)
		reviewClauses(t, part, choiceHead, needHead, "| <technology and version, or skill> |", "| <id> |")
	}
}

func TestChoicesR4AC3(t *testing.T) {
	wantRule(t, "- **Open:**", "- **Open:** a question, neither required nor forbidden. Do not add it, and do not write that it is excluded. "+
		"When the work reaches it, it is a decision that the operator reserved.")
}

func TestChoicesR4AC4(t *testing.T) {
	wantRule(t, "- **Declined:**", "- **Declined:** for the items and the reason in the table, and no ban anywhere else.")
	part := choicesPart(t, reviewRound(t))
	reviewClauses(t, oneLine(t, part, "| <technology and version, or skill> |"), "<their words, with the reason only when they gave one>")
}

func TestChoicesR4AC7(t *testing.T) {
	wantRule(t, "- **A required skill, or", "- **A required skill, or an allowed one that you decide to use:** read it before the work it is for, not when you start. "+
		"Load it by its name when your CLI lists it, and read the file when you have a path. "+
		"When you cannot find or load it, or its way waits for the operator, install nothing and look for no other way: "+
		"say which skill and where you looked, in a note when it is allowed, in the reason of the blocked step when it is required and your work needs it.")
}

func TestChoicesR4AC8(t *testing.T) {
	wantRule(t, "- **Allowed:**", "- **Allowed:** use it or leave it out, and give the reason in the text that ends your step. "+
		"Do not ask again, and write it neither as required nor as excluded. "+
		"A technology is decided once for an item, by the spec agent in the design, or by the implementer when the item has no specification. "+
		"A skill is decided by each agent for its own work.")
	wantRule(t, "- **A dependency:**", "- **A dependency:** a yes covers the one that the question named, for the items it named. "+
		"Any other one to add or upgrade stays reserved.")
}

func TestChoicesR4AC10(t *testing.T) {
	wantRule(t, "- **Required:**", "- **Required:** the work uses it. When you cannot, end your step as blocked with the choice in the reason. "+
		"When the operator already said what to do without it, write a note and go on that way. The orchestrator, which holds no step, asks. "+
		"A required skill for an allowed technology binds only the work that uses the technology.")
	part := choicesPart(t, reviewRound(t))
	reviewClauses(t, part, "Only the operator changes a state. What an agent does with a choice never does. An assignment gives the state of today, and this table can be older.")
}

func TestChoicesR4AC11(t *testing.T) {
	wantRule(t, "- **A candidate that", "- **A candidate that neither this table nor the board has:** give its words and their place in the text that ends your step, "+
		"or that submits your round. A note alone wakes nobody. Do not treat it as confirmed or declined.")
}

func TestChoicesR4AC5(t *testing.T) {
	role := reviewText(t, reviewRound(t), "roles/orchestrator.md")
	bullet := oneLine(t, role, "- **A choice that concerns the step**")
	reviewClauses(t, bullet,
		"name it with its latest state in `--text`, for example `Choices: Acme SDK allowed; skill declared-name required`.",
		"For a confirmed skill add what the plan gives for that agent: the name that it sees, or the path of its file, "+
			"and always the path for an agent on Claude Code when the two names of the skill differ.",
		"Say so when the operator agreed to the path of a hidden one.",
		"The latest answer or decision of the operator gives the state, never what an agent did with the choice.",
		"For an allowed technology that the item has settled, name that decision too.",
		"While the way to a skill waits for the operator, say so and give no path.",
		"After a no, give what the operator said to do without it, and no path.",
		"When no choice concerns the step, say nothing about choices.")
}

const choiceSentence = "When your assignment names a choice of the operator, a technology or a skill, PLAN.md, \"Choices\", says how you follow it: read a required skill before the work it is for."

func TestChoicesR4AC6(t *testing.T) {
	dir := reviewRound(t)
	for _, name := range []string{"spec", "implementer", "reviewer", "tester"} {
		role := reviewText(t, dir, "roles/"+name+".md")
		if n := strings.Count(role, choiceSentence); n != 1 {
			t.Errorf("%s: the sentence is there %d times, want once", name, n)
		}
	}
	if monitor := reviewText(t, dir, "roles/monitor.md"); strings.Contains(monitor, "Choices") {
		t.Error("the monitor, which gets no work, is told of choices")
	}
	reading := rule(t, choicesPart(t, dir), "- **A required skill, or")
	reviewClauses(t, reading, "read it before the work it is for, not when you start",
		"Load it by its name when your CLI lists it, and read the file when you have a path.")
	plan := reviewText(t, dir, "PLAN.md")
	claude := reviewSection(t, plan, "\n### On Claude Code\n", "\n### On pi\n")
	reviewClauses(t, oneLine(t, claude, "- **Skills.**"), "Load the one that your role or this plan names with the Skill tool before you use it.",
		"One that \"Choices\" gives by its path is read as a file.")
}

func TestChoicesR4AC12Plan(t *testing.T) {
	part := choicesPart(t, reviewRound(t))
	row := oneLine(t, part, "| <id> |")
	reviewClauses(t, part, needHead)
	cells := strings.Split(strings.Trim(row, "|"), "|")
	if len(cells) != 3 {
		t.Fatalf("%d cells in the second table, want three: %s", len(cells), row)
	}
	reviewClauses(t, cells[1], "<the need; or unknown, and the document that nobody could read>")
	reviewClauses(t, cells[2], "<what in the item shows it, or where it is named>")
}

// The guide of the assistant is read where the skill keeps it.
func guideText(t *testing.T, name string) string {
	t.Helper()
	return reviewText(t, repoRoot(t), filepath.Join("references", name))
}

func guidePart(t *testing.T, name, heading, end string) string {
	t.Helper()
	return reviewSection(t, guideText(t, name), "\n"+heading+"\n", end)
}

func discovery(t *testing.T) string {
	return guidePart(t, "interview.md", "## 2. Discover before you ask more", "\n## ")
}

func questions(t *testing.T) string {
	return guidePart(t, "interview.md", "## 3. The four rounds of questions", "\n## ")
}

func writingThePlan(t *testing.T) string {
	return guidePart(t, "interview.md", "## 5. Writing the plan", "\n## ")
}

func changesOfPlan(t *testing.T) string {
	return guidePart(t, "running.md", "## 6. Changes of plan", "\n## ")
}

func skillsGuide(t *testing.T) string {
	return guidePart(t, "agent-clis.md", "## 5. Skills: how a CLI gets them", "")
}

// joining is the paragraph of "Changes of plan" for an item that joins.
func joining(t *testing.T) string {
	return oneLine(t, changesOfPlan(t), "**The choices of an item that joins.**")
}

func TestChoicesR1AC1(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "- **What each item works in.**"),
		"List the technologies in use that the item touches, each with the file that shows it",
		"and not every dependency of the repository")
	reviewClauses(t, joining(t), "Do the discovery of [interview.md](interview.md), section 2, for it too.",
		"List the technologies in use that it touches, each with the file that shows it")
}

func TestChoicesR1AC2(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "- **What a source proposes.**"),
		"A candidate is a technology that no repository of the round uses yet; an upgrade or a replacement of one in use is a candidate too.",
		"List each candidate with the words of the source and their place.",
		"The issues, the linked documents and what the operator says all count as sources.",
		"while the version in use stays a fact")
	reviewClauses(t, joining(t), "each candidate with the words of the source and their place, upgrades included")
}

func TestChoicesR1AC3(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "- **What the item demands.**"),
		"List each need with its evidence in the item", "A need with no evidence in the item is not listed.")
	reviewClauses(t, joining(t), "each need with its evidence")
}

func TestChoicesR1AC4(t *testing.T) {
	line := oneLine(t, discovery(t), "- **What you could not read.**")
	reviewClauses(t, line, "list what it would have shown as unknown, with its name, and never as \"no candidates\".",
		"Ask the operator about it, with question 6: can they open it, or say what it proposes?",
		"Without an answer it goes in the plan as unknown.")
	reviewClauses(t, joining(t), "and as unknown what a source or a manifest that cannot be read would have shown, never as \"no candidates\"",
		"The message asks about each unknown source: can the operator open it, or say what it proposes?")
}

func TestChoicesR2AC1(t *testing.T) {
	text := discovery(t)
	reviewClauses(t, oneLine(t, text, "- **Where a skill can be.**"),
		"Look for a skill for each technology and need, candidates and needs included, in three places, in this order, and stop at the first place that serves it.")
	repository := oneLine(t, text, "  1. The repository:")
	installed := oneLine(t, text, "  2. The skills that the operator has installed for the CLIs of the team")
	outside := oneLine(t, text, "  3. skills.sh:")
	if a, b, c := strings.Index(text, repository), strings.Index(text, installed), strings.Index(text, outside); !(a < b && b < c) {
		t.Errorf("the places are not in their order: %d %d %d", a, b, c)
	}
	reviewClauses(t, text, "  A need that a procedure or a principle of `skills/` already serves is still looked up in the first two places, and leads to no search outside the machine.")
}

func TestChoicesR2AC2(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "  3. skills.sh:"),
		"Keep a name that is not public, or that may not be, out of every search outside the machine",
		"search for it on the machine only, and ask the operator whether they have a skill for it.")
}

func TestChoicesR2AC3(t *testing.T) {
	const results = "the result of its search: the skill found, none found, or not searched and why."
	reviewClauses(t, oneLine(t, discovery(t), "- **The result of each search**"),
		"is one of three: a skill found, none found, or not searched and why, such as no network.")
	block := oneLine(t, questions(t), "- **Technologies, needs and skills.**")
	reviewClauses(t, block, "One line for each technology in use, candidate and need", results,
		"A procedure or a principle of `skills/` that serves an entry is shown as a fact: nobody asks the operator whether it is required, allowed or declined.",
		"Question 13 is asked on this block.")
	reviewClauses(t, joining(t), "Your message about the item has one line for each technology in use, candidate and need", results,
		"A procedure or a principle of `skills/` that serves an entry stands there as a fact.")
}

func TestChoicesR2AC4(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "- **The result of each search**"),
		"A skill that you found is no reason to adopt its technology: the technology and the skill are two choices, asked separately, and a yes to the skill does not confirm the technology.")
}

func TestChoicesR3AC1(t *testing.T) {
	part := skillsGuide(t)
	reviewClauses(t, part, "When you propose a skill for a role, say how the CLI of that role gets it: by a name in the row, by the path of its file, or, when neither is enough, after an installation.")
	for _, row := range []string{
		"| in the skills folder of Claude Code | the name of its folder | the name in its front matter. When its folder has another name, the plan and the assignment give the path of its file |",
		"| only in `~/.agents/skills` or `~/.pi/agent/skills` | the name of its folder | nothing: the plan gives the path of its file |",
		"| in a repository or elsewhere | its path, or the plan gives it | nothing: the plan gives the path of its file |",
	} {
		reviewClauses(t, part, "\n"+row+"\n")
	}
	reviewClauses(t, part, "An installation is left for a skill that is not on the machine, or that must be in the list of the agent",
		"It is a command that the operator runs or approves.")
}

func TestChoicesR3AC6(t *testing.T) {
	bullet := oneLine(t, guidePart(t, "agent-clis.md", "## 1. One CLI per row", "\n## "), "- **To move a role to the other CLI,**")
	reviewClauses(t, bullet, "Match its skills again with the table of section 5 before the agent starts",
		"the entry of a row can differ between the two CLIs and from the name that the agent sees.",
		"Preview the row with `bin/factory agents add <name> --dry-run`.")
}

func TestChoicesR3AC7(t *testing.T) {
	paragraph := oneLine(t, skillsGuide(t), "**Settle each reported entry before the agent starts.**")
	reviewClauses(t, paragraph,
		"An entry that gives nothing is corrected, or its skill is given by a path in the plan, and the next preview has no report for it.",
		"a preview that has become silent does not settle it, and one that still reports it after the answer does not open the question again.",
		"While the answer is missing, a required skill that the work of an agent needs holds the start of that agent.",
		"An allowed one holds no start: it is left out for that agent only, and the choice keeps its state.",
		"Until the answer its entry on pi, or its `on` on Claude Code, is out of the row",
		"A report is settled when the plan or the board has the yes to that way around that mark.",
		"When no way is left to give an agent a confirmed skill, hidden or not, ask the operator: do not take the skill out of the row or the plan by yourself.",
		"Name a settings file that is reported as not checked to the operator.")

	// The steps that propose a skill, preview the team or start an agent lead there.
	reviewClauses(t, oneLine(t, writingThePlan(t), "Then fill `team.tsv`"),
		"Settle each entry that the preview reports, and run `bin/factory agents skill <path>...` on every file that an agent gets ([agent-clis.md](agent-clis.md), section 5)",
		"a silent preview is not enough. Get the operator's explicit OK")
	reviewClauses(t, oneLine(t, questions(t), "13. **Additional skills per role.**"),
		"How each CLI gets a skill, and what can hide it from an agent, is in [agent-clis.md](agent-clis.md), section 5.")
	scaling := guidePart(t, "running.md", "## 4. Scaling the team", "\n## ")
	reviewClauses(t, oneLine(t, scaling, "Before `add` starts an agent"),
		"run `bin/factory agents skill <path>...` on every file that it gets ([agent-clis.md](agent-clis.md), section 5).")
}

func TestChoicesR3AC8(t *testing.T) {
	part := skillsGuide(t)
	whole := func(start, want string) {
		t.Helper()
		if got := oneLine(t, part, start); got != want {
			t.Errorf("paragraph %q:\ngot:  %s\nwant: %s", start, got, want)
		}
	}
	whole("**Who hid a skill.**", "**Who hid a skill.** Before an agent starts, run `bin/factory agents skill <path>...` on every file that it gets, and read the line of its CLI. "+
		"The files are those that the preview shows for its row, base skills included, those of a `--skill` in its arguments, and those that the plan or the board gives it by path. "+
		"Run it again when a row, the plan or the board gets another file, and before an assignment gives that file to an agent that already runs.")
	reviewClauses(t, oneLine(t, part, "A yes to the use of a skill"),
		"A yes to the use of a skill, from the interview or from the table of the team, is no yes to a way around a mark.",
		"Neither is an `on` in a row, also when the row comes from the product.",
		"Nor is a yes from before the mark was known.",
		"Only a yes to that way around that mark counts, and the plan or the board records it with the mark.",
		"The `off` that a start writes by itself for each installed skill that a row does not name is no mark.")
	for _, row := range []string{
		"| the author's, on both CLIs | a path in the plan. An `on` is no way: it does not undo that mark, so the question does not offer it |",
		"| the operator's, on Claude Code | an `on` in the row's own settings, or a path in the plan. An agent that already runs is started again after an `on`: only a start writes its settings |",
		"| the operator's, on pi | the entry in the row, or a path in the plan. On pi a row loads a skill that the operator turned off, so the entry itself needs the yes. An agent that already runs is started again after an entry is added: pi reads `--skill` only at the start |",
	} {
		reviewClauses(t, part, "\n"+row+"\n")
	}
	reviewClauses(t, oneLine(t, part, "The question names"),
		"The question names the file and the mark, asks what to do without the skill if the answer is no, and says that the operator can also remove the mark.",
		"It comes before any of these ways is taken.",
		"While it waits, the choice keeps its state, required or allowed, and only the way to give the skill waits.")
	whole("After a no,", "After a no, the agent gets nothing that goes around that mark, for a required skill too: no path in the plan, on the board or in an assignment, "+
		"and no entry or \"on\" in its row. The choice keeps its state. The work goes on the way that the operator gave for a no. Without one, the work that needs a required skill is blocked.")
	reviewClauses(t, part, "\nA line \"not checked\" is never \"no mark\": name it to the operator.\n")
	reviewClauses(t, oneLine(t, part, "**What only the command shows.**"),
		"Only the command shows, for example, an `off` below an `on` in the row",
		"a skill that the plan or the board gives by path",
		"on Claude Code another copy of the skill that is turned off",
		"a permission rule that denies skills",
		"a skill of a `--skill` option in the arguments of a pi row.")
	reviewClauses(t, oneLine(t, changesOfPlan(t), "**A choice during the round.**"),
		"Run `bin/factory agents skill <path>...` on the file of a skill before you record how an agent gets it")
}

func TestChoicesR4AC1(t *testing.T) {
	reviewClauses(t, oneLine(t, discovery(t), "- **What each item works in.**"),
		"A technology in use, in its version, is a fact and not a choice: nobody asks whether a Go repository may use Go.")
	text := questions(t)
	queue := oneLine(t, text, "6. **The queue.**")
	reviewClauses(t, queue,
		"Ask first about the candidates, before the queue is agreed",
		"For each candidate, with the dependency that it adds or upgrades: is it required, allowed or declined?",
		"A yes that does not say whether it is required or allowed is asked again, not interpreted.",
		"A candidate that the operator did not answer is open: nothing is inferred from silence or from a yes to another choice.")
	if a, b := strings.Index(queue, "is it required, allowed or declined?"), strings.Index(queue, "Then show the table you built"); a < 0 || b < a {
		t.Errorf("the candidates are not asked before the queue is shown: %d %d", a, b)
	}
	reviewClauses(t, oneLine(t, text, "13. **Additional skills per role.**"),
		"For each skill ask whether it is required, allowed or declined",
		"A yes that does not say which is asked again, and a skill with no answer is open.")
	reviewClauses(t, guideText(t, "running.md"), "- **Say how you read an ambiguous answer** before you record it. The state of a choice is the exception: ask it again, and never read it into a yes.\n")
}

func TestChoicesR4AC2Guide(t *testing.T) {
	reviewClauses(t, oneLine(t, writingThePlan(t), "- **Fill \"Choices\":**"),
		"a row for each choice of the interview, with its state, the operator's words, the source and the items, and for a skill the agents that get it and how",
		"A skill that a row of the team already names and that its role does not need by itself, for example one that came with the product, is a choice of this round too: ask for its state in question 13 and give it a row.",
		"Without an answer it is open, and its entry leaves the row.")
}

func TestChoicesR4AC9(t *testing.T) {
	role := reviewText(t, reviewRound(t), "roles/orchestrator.md")
	reviewClauses(t, oneLine(t, role, "- **A candidate that an agent reports,**"),
		"and that neither PLAN.md nor the board has: ask it once, with the words and the place of its source, and with required, allowed and declined as options.")
	reviewClauses(t, oneLine(t, changesOfPlan(t), "**A choice during the round.**"),
		"A candidate that nobody has answered goes to the orchestrator, the only one that records a question.",
		"You record the operator's answer with `bin/factory answer`, and a decision that no question asked for with `bin/factory decide`",
		"the state, the operator's words, the items, and for a skill the agents and how each gets it.")
}

func TestChoicesR4AC12Guide(t *testing.T) {
	reviewClauses(t, joining(t),
		"Before the first step of the item is assigned, write its rows in \"Queue\" and in \"Choices\" of the plan, with its needs, their evidence and the sources still unknown",
		"tell the orchestrator to point at those rows")
	reviewClauses(t, oneLine(t, writingThePlan(t), "- **Fill \"Choices\":**"), "and a row for each need and each source that nobody could read.")
}
