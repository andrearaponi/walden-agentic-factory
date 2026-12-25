package setup

// The texts that a round gets on a defect that comes back. Each clause is
// written here and looked for where its reader finds it. A rule with a limit is
// compared with its whole line, so that a sentence next to it cannot say the
// opposite. A missing file, part, point or line fails.

import (
	"io/fs"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The lines of the part of the plan, "When a defect comes back".
const (
	aRepeat         = "- **A repeat** is a finding that stands in one of three relations to an earlier finding of the same item, whatever the phase, the severity and the state of that one. *Still open:* the correction left the defect, a part of it, or another case of the same gap that was there all along, seen before or not. *Returned:* the defect was corrected and is there again. *Made by its correction:* correcting the earlier finding put the new defect in. The same file is not enough. The same kind of mistake in another place counts when one search, list or table would have shown both. A finding that nobody has tried to correct since an earlier round is *not corrected yet*: it stays what it was, a repeat or none. The **chain** is the repeat, the finding that it names, the one which that names, and so on."
	needsADiagnosis = "- **Each repeat needs a diagnosis before the next correction of its chain,** also the first one, and also a minor. The diagnosis says which assumption the failed correction rests on, or all of them when several failed. It gives a check that would come out differently if the assumption were false, and the result of that check: \"the fix assumed that every amount is in the same currency; with one amount in another currency the total should differ from the expected one; it does\". When there is no such assumption, because a place was just missed, it says so and gives the search, list or table that shows every such place, and what it shows now. \"The fix did not work\" is no diagnosis, and neither is an explanation that already failed in the chain."
	whoMayDiagnose  = "- **Who may diagnose:** an agent that corrected nothing in the chain, unless the latest diagnosis there is a failed one of its own. A reviewer whose own proposal failed may: it says so, and gives the observation that its diagnosis rests on. The author of a correction can be asked for facts, and its explanation is no diagnosis. Whoever diagnoses changes no file of the item."
	diagnosisOrder  = "- **Whether a diagnosis has failed** is decided in this order:"
	objectionFirst  = "  1. **An objection comes first.** An owner of the correction that finds the diagnosis wrong says so with an observation, and corrects nothing on that chain. Another agent that may diagnose says whether the observation holds, or the one that gave the diagnosis when there is no other. When it holds, the diagnosis has failed, also while its check still shows the defect, and a new one is needed. When it does not hold, the diagnosis stands and the correction follows it: the word of the owner alone removes nothing."
	correctedWork   = "  2. **Then the corrected work,** when no objection held. While the check or the search still shows the defect, the correction is not finished and the diagnosis has not failed. It has not failed either when the correction brought another defect in: that one is a repeat with a diagnosis of its own. When the same defect is still open or has returned, a diagnosis that gave a search has failed once the search shows no place any more. One that gave a check of one case, which now passes, has failed unless the round shows a place where its assumption still stands."
	sameExplanation = "- **The same explanation again** is a diagnosis only while it has not failed, and only with the search, list or table that shows every place where its assumption still stands, and what it shows now."
	repeatIsOver    = "- **A repeat is over** only when a later round of a reviewer closes it and does not carry it on, or when it is left. A blocker or a major is left only on an answer of the operator that names what stays broken, and a minor as any other. These do not end it: the number of rounds, the time spent, a diagnosis, the word of the author, an answer that does not come."
)

// The paragraph of the reviewer role on a finding that goes back.
const goesBackParagraph = "**A finding that goes back to an earlier one** of the item starts its title with one of these forms, whatever its severity, and then says the defect (PLAN.md, \"When a defect comes back\"): `still open: 1.1`, `returned: 1.1` or `made by its correction: 1.1` for a repeat, and `not corrected yet: 1.1` when nobody has tried to correct it since. A minor or a nit that is still there after its correction goes in `closes` and again in `findings` too: under its old id it does not read as a repeat. With several earlier ones, name the latest in the form and the others in `detail`. The command refuses an id that the item does not have. In the `text` of a round that follows a correction say which findings are repeats, or \"no repeat\". When your round is the third failing one in a row, or a later one, say also why the findings have nothing in common, or what the corrections assumed. Give the diagnosis of each repeat in the same round, or say why you cannot. Say when your own proposal failed. When the chain has a diagnosis already, say whether it failed, with the result of its check on the corrected work and, when that passes and the assumption still stands, the place where it does. When you give a repeat a lower severity than the finding that it names, say what was observed to change."

// repeatsPart is the part of the plan of a new round.
func repeatsPart(t *testing.T, plan string) string {
	t.Helper()
	return reviewSection(t, plan, "\n### When a defect comes back\n", "\n### Dependent items\n")
}

// goesBackLine is that paragraph in a new round.
func goesBackLine(t *testing.T, dir string) string {
	t.Helper()
	return roleLine(t, dir, "reviewer", "Handing in a round", "**A finding that goes back to an earlier one**")
}

func TestRepeatsR1AC1(t *testing.T) {
	dir := reviewRound(t)
	wantLine(t, repeatsPart(t, reviewText(t, dir, "PLAN.md")), "- **A repeat**", aRepeat)
	paragraph := goesBackLine(t, dir)
	if paragraph != goesBackParagraph {
		t.Errorf("the paragraph:\ngot:  %s\nwant: %s", paragraph, goesBackParagraph)
	}
	wantLine(t, reviewText(t, dir, "roles/reviewer.md"), "`on` is `requirements`",
		"`on` is `requirements`, `design`, `tasks` or `code`; `round` is 0 for a critical reading, then 1, 2 and so on. "+
			"The `<sha>` is the full pinned `git -C <worktree> rev-parse HEAD`, with one entry of `commits` for every worktree, "+
			"including unchanged repositories. The command numbers each finding, writes the finding's row of the board's Findings table, "+
			"counts the findings and writes the closing line. The counts are those of the findings in the file: "+
			"a blocker or a major that is still there goes in `closes` and again in `findings`, or the round reads as clean.")

	// The four forms, as the role shows them, are read as the command reads them.
	var read []string
	for _, shown := range regexp.MustCompile("`([^`]*)`").FindAllStringSubmatch(paragraph, -1) {
		if !strings.Contains(shown[1], ": ") {
			continue
		}
		relation, id, ok := round.GoesBack(shown[1])
		if !ok {
			t.Errorf("%q is not read", shown[1])
		}
		read = append(read, string(relation)+" | "+id)
	}
	want := []string{"still open | 1.1", "returned | 1.1", "made by its correction | 1.1", "not corrected yet | 1.1"}
	if !slices.Equal(read, want) {
		t.Errorf("the forms of the role read as %q, want %q", read, want)
	}
}

func TestRepeatsR1AC2Reviewer(t *testing.T) {
	reviewClauses(t, goesBackLine(t, reviewRound(t)),
		"In the `text` of a round that follows a correction say which findings are repeats, or \"no repeat\".",
		"When your round is the third failing one in a row, or a later one, say also why the findings have nothing in common, "+
			"or what the corrections assumed.")
}

func TestRepeatsR3AC1(t *testing.T) {
	dir := reviewRound(t)
	reviewClauses(t, goesBackLine(t, dir),
		"Give the diagnosis of each repeat in the same round, or say why you cannot.",
		"Say when your own proposal failed.",
		"When the chain has a diagnosis already, say whether it failed, with the result of its check on the corrected work "+
			"and, when that passes and the assumption still stands, the place where it does.")
	part := repeatsPart(t, reviewText(t, dir, "PLAN.md"))
	wantLine(t, part, "- **Each repeat needs a diagnosis", needsADiagnosis)
	wantLine(t, part, "- **The same explanation again**", sameExplanation)
}

// The two points of the orchestrator, the text of the owners of a correction and
// the lines that say who leaves a finding.
const (
	comesBack     = "- **A defect that comes back** (PLAN.md, \"When a defect comes back\"): from the first repeat, a minor too and also after a clean round, hand out no correction for its chain before its diagnosis is on the board. The reviewer gives the diagnosis with the round. When it did not, when you see a repeat that the round does not name, or when a third or later failing round in a row says neither why its findings have nothing in common nor what the corrections assumed, get that first. Never cancel a repeat that the round names. A repeated blocker or major holds back the other findings of its round too, because an item has one open step. A repeated minor or nit holds back only its own correction, and not the other findings, an approval, the next step or readiness. Leave a repeated blocker or major only with `bin/factory finding leave <item> <id> --reason \"<why>\" --question <n>`, once the operator has answered that question and it names what stays broken: a default that nobody answered is no answer. While an item waits, go on with the work that does not depend on it, and hold no round for it. Log one signal for each loop."
	whoGives      = "- **Who gives the diagnosis:** the reviewer of the round gives it with the round. Ask that reviewer for what the round left out, with a step `reproduction` on the item. When it cannot, or may not diagnose the chain, assign that step to another reviewer that may, or else to an implementer that may, also one of another item. Name in `--text` the chain, its corrections and the diagnoses that failed. Then assign `fixes` to the owner of the correction. When the owner ends as blocked because it finds the diagnosis wrong, assign `reproduction` to another reviewer or implementer that may diagnose, to say whether the observation holds, and to the one that gave the diagnosis only when there is no other. Wait for an agent that is only busy. When no reviewer and no implementer may diagnose, or none of them has more to say than an explanation that failed, hand out no correction and ask the assistant how the item goes on. The question names the chain, the diagnoses that failed and the options: another approach within the approved text and the plan, or a question to the operator, the only one that can offer to move the disputed part to an item of its own. The answer takes the place of the missing diagnosis. When a diagnosis shows that an approved text is wrong, send the item back to the earliest phase that holds the wrong sentence, for a new reading and a new approval. A premise that the operator decided becomes a question to the operator."
	leaveSentence = "One that its owner and you agree to leave, unless it is a repeated blocker or major (PLAN.md, \"When a defect comes back\"): `bin/factory finding leave <item> <id> --reason \"<why>\"`."
	ownersText    = "When a finding that you correct is a repeat (PLAN.md, \"When a defect comes back\"), start from its diagnosis. Run the check or the search of the diagnosis on the corrected work, and write its result in the text that closes the step: a correction with which it still shows the defect is not finished, and you do not hand it in. When you find the diagnosis wrong, correct nothing on that chain and run `bin/factory blocked <item> --reason \"the diagnosis of <id> is wrong\" --file <your observation>`."
)

const (
	principleOfPremise = "skills/principle-attack-the-premise/SKILL.md"
	diagnosisStep      = "A diagnosis, or whether the observation of an objection holds (PLAN.md, \"When a defect comes back\"), is such a step on any item"
	finishFirst        = "When you hold an open step, close it before you start the diagnosis. Finish that step first: a diagnosis is no reason to hand it in early."
	diagnosisInOrder   = "- **Whether a diagnosis has failed** is decided in this order:"
	alsoWhileItShows   = ", also while its check still shows the defect"
	followUp           = "A follow-up rechecks every prior finding and its affected paths. Close only open IDs in `closes` (State becomes `closed @ <sha>`); carry surviving blockers or majors into fresh findings by reference so new counts include them. Corrected design or tasks return to round 0, never delta, and so do requirements that had one. "
	findingRows        = "One row per finding, nits included. A review round adds it, with its owner; a later round closes it, or `bin/factory finding leave` leaves it. The detail stays in the round."
)

// orchestratorPoint is the one line of the orchestrator role that starts so.
func orchestratorPoint(t *testing.T, dir, start string) string {
	t.Helper()
	return oneLine(t, reviewText(t, dir, "roles/orchestrator.md"), start)
}

func comesBackPoint(t *testing.T, dir string) string {
	t.Helper()
	return orchestratorPoint(t, dir, "- **A defect that comes back**")
}

func whoGivesPoint(t *testing.T, dir string) string {
	t.Helper()
	return orchestratorPoint(t, dir, "- **Who gives the diagnosis:**")
}

func TestRepeatsR1AC2Orchestrator(t *testing.T) {
	reviewClauses(t, comesBackPoint(t, reviewRound(t)),
		"hand out no correction for its chain before its diagnosis is on the board.",
		"or when a third or later failing round in a row says neither why its findings have nothing in common "+
			"nor what the corrections assumed, get that first.")
}

func TestRepeatsR3AC2(t *testing.T) {
	dir := reviewRound(t)
	if got := comesBackPoint(t, dir); got != comesBack {
		t.Errorf("the first point:\ngot:  %s\nwant: %s", got, comesBack)
	}
	if strings.Contains(reviewText(t, dir, "roles/orchestrator.md"), "**Third round:**") {
		t.Error("the point \"Third round\" is still there")
	}
}

func TestRepeatsR3AC3(t *testing.T) {
	dir := reviewRound(t)
	wantLine(t, repeatsPart(t, reviewText(t, dir, "PLAN.md")), "- **Who may diagnose:**", whoMayDiagnose)
	if got := whoGivesPoint(t, dir); got != whoGives {
		t.Errorf("the second point:\ngot:  %s\nwant: %s", got, whoGives)
	}
	reviewClauses(t, roleLine(t, dir, "reviewer", "Reproductions and measurements", "When you are free"),
		diagnosisStep+", and its record is the answer.")
	reviewClauses(t, roleLine(t, dir, "implementer", "Reproduction (reproduce-first items, and diagnoses)", diagnosisStep),
		diagnosisStep+", also one that is not yours, and its record is the answer. "+finishFirst)

	for role, trigger := range map[string]string{
		"reviewer":    "when a finding is a repeat, or when you are asked for a diagnosis",
		"implementer": "when you are asked for a diagnosis, or doubt the one that your correction starts from",
		"spec":        "when you doubt the diagnosis that your correction starts from",
	} {
		var found []string
		for _, entry := range principleEntries(t, dir, role) {
			if entry.name == "principle-attack-the-premise" {
				found = append(found, strings.TrimSpace(entry.trigger))
			}
		}
		if !slices.Equal(found, []string{trigger}) {
			t.Errorf("%s: the triggers are %q, want %q", role, found, trigger)
		}
		// The path that the lead of the line gives is the folder of the texts.
		if _, lead, ok := strings.Cut(principleLine(t, dir, role), principleLeadHead); !ok {
			t.Errorf("%s: no lead", role)
		} else if folder, _, _ := strings.Cut(lead, principleLeadTail); folder == "" {
			t.Errorf("%s: no path", role)
		} else {
			reviewClauses(t, reviewText(t, folder, principleOfPremise),
				"Here one failed correction is enough. Each defect that comes back needs the sentence and the check, "+
					"or the search when a place was just missed, as PLAN.md, \"When a defect comes back\", says.")
		}
	}
}

func TestRepeatsR3AC4(t *testing.T) {
	dir := reviewRound(t)
	reviewClauses(t, whoGivesPoint(t, dir),
		"When no reviewer and no implementer may diagnose, or none of them has more to say than an explanation that failed, "+
			"hand out no correction and ask the assistant how the item goes on.",
		"The question names the chain, the diagnoses that failed and the options: another approach within the approved text "+
			"and the plan, or a question to the operator, the only one that can offer to move the disputed part to an item of its own.")
	wantLine(t, reviewText(t, filepath.Join(repoRoot(t), "references"), "running.md"), "| A question says that nobody may diagnose",
		"| A question says that nobody may diagnose a chain of findings, or that nobody has more to say than an explanation that failed "+
			"| No reviewer and no implementer can say why the defect comes back "+
			"| Answer how the item goes on: another approach within the approved text and the plan, or a question to the operator, "+
			"the only one that can offer to move the disputed part to an item of its own. Your answer takes the place of the missing diagnosis |")
}

// orderedCase is a case of the order in which a diagnosis fails: the point that
// decides it, 0 for the definition of a repeat, and the clause that does.
type orderedCase struct {
	name   string
	point  int
	clause string
}

var orderedCases = []orderedCase{
	{"an objection that holds while the check still shows the defect", 1,
		"When it holds, the diagnosis has failed, also while its check still shows the defect, and a new one is needed."},
	{"an objection that does not hold", 1,
		"When it does not hold, the diagnosis stands and the correction follows it: the word of the owner alone removes nothing."},
	{"no objection, and the check still shows the defect", 2,
		"While the check or the search still shows the defect, the correction is not finished and the diagnosis has not failed."},
	{"no objection, the check passes and the correction brought a defect in elsewhere", 2,
		"It has not failed either when the correction brought another defect in: that one is a repeat with a diagnosis of its own."},
	{"a check of one case passes, and another place shows the assumption", 2,
		"One that gave a check of one case, which now passes, has failed unless the round shows a place where its assumption still stands."},
	{"a check of one case passes, and no place shows the assumption", 2,
		"One that gave a check of one case, which now passes, has failed unless"},
	{"the search shows no place any more, and the defect is there", 2,
		"When the same defect is still open or has returned, a diagnosis that gave a search has failed once the search shows no place any more."},
	{"a new defect in the same file that no search would have shown", 0, "The same file is not enough."},
}

// orderProblems are the ways in which a part of the plan does not decide the
// cases in the order of the requirements.
func orderProblems(part string) []string {
	var problems []string
	lines := strings.Split(part, "\n")
	at := slices.Index(lines, diagnosisInOrder)
	if at < 0 || at+2 >= len(lines) || lines[at+1] != objectionFirst || lines[at+2] != correctedWork {
		problems = append(problems, "the two points are not under their sentence, whole and in this order")
	}
	points := []string{aRepeat, "", ""}
	if at >= 0 && at+2 < len(lines) {
		points[1], points[2] = lines[at+1], lines[at+2]
	}
	for _, c := range orderedCases {
		start := []string{"- **A repeat**", "  1. ", "  2. "}[c.point]
		if c.point == 0 {
			if !strings.Contains(part, c.clause) {
				problems = append(problems, c.name+": no clause decides it")
			}
			continue
		}
		if !strings.HasPrefix(points[c.point], start) || !strings.Contains(points[c.point], c.clause) {
			problems = append(problems, c.name+": point "+start+"does not decide it")
		}
	}
	return problems
}

func TestRepeatsR3AC5(t *testing.T) {
	dir := reviewRound(t)
	part := repeatsPart(t, reviewText(t, dir, "PLAN.md"))
	for _, problem := range orderProblems(part) {
		t.Error(problem)
	}
	exchanged := strings.Replace(part, objectionFirst+"\n"+correctedWork, correctedWork+"\n"+objectionFirst, 1)
	without := strings.Replace(part, alsoWhileItShows, "", 1)
	for name, broken := range map[string]string{"the points exchanged": exchanged, "without the clause on the check": without} {
		if broken == part {
			t.Fatalf("%s: nothing changed", name)
		}
		if len(orderProblems(broken)) == 0 {
			t.Errorf("%s: not reported", name)
		}
	}
	for _, role := range []string{"spec", "implementer"} {
		reviewClauses(t, reviewText(t, dir, "roles/"+role+".md"), ownersText)
	}
}

func TestRepeatsR3AC6(t *testing.T) {
	dir := reviewRound(t)
	reviewClauses(t, whoGivesPoint(t, dir),
		"When a diagnosis shows that an approved text is wrong, send the item back to the earliest phase that holds the wrong sentence, "+
			"for a new reading and a new approval.",
		"A premise that the operator decided becomes a question to the operator.")
	reviewClauses(t, orchestratorPoint(t, dir, "- **Reproduction:**"),
		"Ordinary reproduce-first product items go to specification. "+
			"A diagnosis on a product item follows \"Who gives the diagnosis\" below, code included.")
	plan := reviewText(t, dir, "PLAN.md")
	reviewClauses(t, oneLine(t, plan, "- **reproduce-first:**"),
		"The diagnosis of a defect that comes back repurposes nothing: it is a step `reproduction` on the product item, "+
			"which then goes back to the owner of the correction, code included.")
	reviewClauses(t, oneLine(t, plan, "2. **Reproduction:**"),
		"The diagnosis of a defect that comes back goes to an agent that may give it (\"When a defect comes back\"), "+
			"and the item then goes back to the owner of the correction, code included.")
}

// leaveProblems are the lines of the shipped texts that say who leaves a finding
// and are not one of the three that are written here.
func leaveProblems(texts map[string]string) []string {
	allowed := []string{comesBack, followUp + leaveSentence, findingRows}
	var problems []string
	found := map[string]bool{}
	for name, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			if !strings.Contains(line, "finding leave") && !strings.Contains(line, "agree to leave") {
				continue
			}
			if !slices.Contains(allowed, line) {
				problems = append(problems, name+": "+line)
			}
			found[line] = true
		}
	}
	for _, line := range allowed {
		if !found[line] {
			problems = append(problems, "no text has: "+line)
		}
	}
	return problems
}

// shippedTexts are the Markdown files of a new round, the references, SKILL.md
// and README.md.
func shippedTexts(t *testing.T, dir string) map[string]string {
	t.Helper()
	texts := map[string]string{}
	for _, root := range []string{dir, filepath.Join(repoRoot(t), "references")} {
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err == nil && !entry.IsDir() && strings.HasSuffix(path, ".md") {
				texts[path] = reviewText(t, "", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"SKILL.md", "README.md"} {
		path := filepath.Join(repoRoot(t), name)
		texts[path] = reviewText(t, "", path)
	}
	return texts
}

func TestRepeatsR4AC1(t *testing.T) {
	dir := reviewRound(t)
	wantLine(t, repeatsPart(t, reviewText(t, dir, "PLAN.md")), "- **A repeat is over**", repeatIsOver)
	reviewClauses(t, goesBackLine(t, dir),
		"When you give a repeat a lower severity than the finding that it names, say what was observed to change.")
	texts := shippedTexts(t, dir)
	for _, problem := range leaveProblems(texts) {
		t.Error(problem)
	}
	reviewer := filepath.Join(dir, "roles", "reviewer.md")
	without := strings.Replace(texts[reviewer], leaveSentence, "One that its owner and you agree to leave: "+
		"`bin/factory finding leave <item> <id> --reason \"<why>\"`.", 1)
	fourth := texts[reviewer] + "\nLeave it with `bin/factory finding leave`.\n"
	for name, broken := range map[string]string{"without the exception": without, "a fourth line": fourth} {
		if broken == texts[reviewer] {
			t.Fatalf("%s: nothing changed", name)
		}
		copies := maps.Clone(texts)
		copies[reviewer] = broken
		if len(leaveProblems(copies)) == 0 {
			t.Errorf("%s: not reported", name)
		}
	}
}

func TestRepeatsR4AC2(t *testing.T) {
	reviewClauses(t, comesBackPoint(t, reviewRound(t)),
		"Leave a repeated blocker or major only with `bin/factory finding leave <item> <id> --reason \"<why>\" --question <n>`, "+
			"once the operator has answered that question and it names what stays broken: a default that nobody answered is no answer.")
}

func TestRepeatsR4AC3(t *testing.T) {
	reviewClauses(t, comesBackPoint(t, reviewRound(t)),
		"While an item waits, go on with the work that does not depend on it, and hold no round for it.")
}

// The sentences of the rule that this one replaces, each with the text that had
// it. A line break in a text must not hide one.
var oldRuleSentences = []struct{ file, sentence string }{
	{"roles/orchestrator.md", "**Third round:**"},
	{"roles/orchestrator.md", "do not hand out a third fix"},
	{"roles/orchestrator.md", "the sentence that both fixes assumed"},
	{"roles/reviewer.md", "when you are asked what two fixes both assumed"},
	{"roles/spec.md", "when you are asked what two fixes both assumed"},
	{"roles/reviewer.md", "a blocker or a major that is still open goes in `closes`"},
	{"board/_ITEM.md", "Only for reproduce-first items."},
	{"references/running.md", "Tell the orchestrator to hand out no further fix"},
	{"references/lessons.md", "The rule now counts the second fix of the same proof"},
}

// oldProblems are the texts that still have a sentence of the old rule.
func oldProblems(texts map[string]string) []string {
	var problems []string
	for name, text := range texts {
		flat := strings.Join(strings.Fields(text), " ")
		for _, old := range oldRuleSentences {
			if strings.Contains(flat, old.sentence) {
				problems = append(problems, name+": "+old.sentence)
			}
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

func TestRepeatsR5AC1(t *testing.T) {
	dir := reviewRound(t)
	references := filepath.Join(repoRoot(t), "references")
	texts := shippedTexts(t, dir)
	for _, problem := range oldProblems(texts) {
		t.Error(problem)
	}

	at := func(name string) string {
		if rest, ok := strings.CutPrefix(name, "references/"); ok {
			return filepath.Join(references, rest)
		}
		return filepath.Join(dir, name)
	}
	for _, old := range oldRuleSentences {
		file := at(old.file)
		if _, ok := texts[file]; !ok {
			t.Fatalf("%s is not among the texts", old.file)
		}
		// Put back with a line break in the middle, where it has a space.
		copies := maps.Clone(texts)
		copies[file] += "\n" + strings.Replace(old.sentence, " ", "\n", 1) + "\n"
		if want := []string{file + ": " + old.sentence}; !slices.Equal(oldProblems(copies), want) {
			t.Errorf("%s put back: %q, want %q", old.sentence, oldProblems(copies), want)
		}
	}

	// What stays is there.
	reviewClauses(t, reviewText(t, dir, "roles/reviewer.md"),
		"A proof that was fixed twice is run many times before a third fix, whatever the severity of its findings")
	reviewClauses(t, comesBackPoint(t, dir), "Log one signal for each loop.")
	reviewClauses(t, reviewText(t, dir, principleOfPremise),
		"When two or more fixes that share one premise have failed the same gate, suspect the premise, not the fixes.")
	lessons := reviewText(t, references, "lessons.md")
	reviewClauses(t, lessons, "It took three fixes. The rule of the third round did not stop the third")

	// And the other texts give the new rule where the old one stood or was missing.
	reviewClauses(t, lessons, "A rule that counts nothing has since taken the place of the count of rounds. "+
		"From the first repeat of a finding, somebody who corrected nothing says why before the next correction "+
		"(the plan, \"When a defect comes back\").")
	reviewClauses(t, reviewText(t, dir, "board/_ITEM.md"),
		"For reproduce-first items, and for the diagnosis of a defect that comes back.")
	reviewClauses(t, oneLine(t, reviewText(t, dir, "skills/README.md"), "| `principle-attack-the-premise` |"),
		"one failed correction is enough here")
	running := reviewText(t, references, "running.md")
	wantLine(t, running, "| `bin/factory status` says that the last rounds",
		"| `bin/factory status` says that the last rounds of an item each found a blocker or a major "+
			"| The corrections may rest on something that nobody tested, or the findings may have nothing in common "+
			"| Tell the orchestrator to get from the reviewer, before the next correction, why the findings have nothing in common "+
			"or what the corrections assumed |")
	wantLine(t, running, "| `bin/factory status` says that open findings",
		"| `bin/factory status` says that open findings of an item go back to an earlier one "+
			"| A defect came back: its correction left it, it returned, or a correction made it "+
			"| Check that no correction of its chain is handed out before its diagnosis is on the board, "+
			"as PLAN.md, \"When a defect comes back\", says |")
}

// theRoles are the roles that have a part of the rule, each with what starts it.
var theRoles = []struct {
	role  string
	parts []string
}{
	{"orchestrator", []string{"- **A defect that comes back**", "- **Who gives the diagnosis:**"}},
	{"reviewer", []string{"**A finding that goes back to an earlier one**"}},
	{"spec", []string{"When a finding that you correct is a repeat"}},
	{"implementer", []string{"When a finding that you correct is a repeat"}},
}

// theForms are the relations that the reviewer role shows a form for.
var theForms = []string{"still open | 1.1", "returned | 1.1", "made by its correction | 1.1", "not corrected yet | 1.1"}

// ruleProblems holds the plan and the four roles together: each has its part,
// and the forms that the reviewer role shows are those that the command reads.
func ruleProblems(texts map[string]string) []string {
	var problems []string
	if !strings.Contains(texts["PLAN.md"], "\n### When a defect comes back\n") {
		problems = append(problems, "PLAN.md: no part on a defect that comes back")
	}
	for _, one := range theRoles {
		name := "roles/" + one.role + ".md"
		lost := false
		for _, part := range one.parts {
			lost = lost || !strings.Contains(texts[name], part)
		}
		if lost {
			problems = append(problems, name+": no part on a defect that comes back")
			continue
		}
		if one.role != "reviewer" {
			continue
		}
		_, paragraph, _ := strings.Cut(texts[name], one.parts[0])
		paragraph, _, _ = strings.Cut(paragraph, "\n")
		var read []string
		for _, shown := range regexp.MustCompile("`([^`]*)`").FindAllStringSubmatch(paragraph, -1) {
			if !strings.Contains(shown[1], ": ") {
				continue
			}
			relation, id, _ := round.GoesBack(shown[1])
			read = append(read, string(relation)+" | "+id)
		}
		if !slices.Equal(read, theForms) {
			problems = append(problems, name+": the forms read as "+strings.Join(read, ", "))
		}
	}
	return problems
}

func TestRepeatsR5AC2(t *testing.T) {
	dir := reviewRound(t)
	texts := map[string]string{"PLAN.md": reviewText(t, dir, "PLAN.md")}
	for _, one := range theRoles {
		texts["roles/"+one.role+".md"] = reviewText(t, dir, "roles/"+one.role+".md")
	}
	if problems := ruleProblems(texts); len(problems) != 0 {
		t.Errorf("the texts as they are: %q", problems)
	}

	broken := func(what, name, old, new string) {
		t.Helper()
		copies := maps.Clone(texts)
		copies[name] = strings.ReplaceAll(copies[name], old, new)
		if copies[name] == texts[name] {
			t.Fatalf("%s: nothing changed", what)
		}
		problems := ruleProblems(copies)
		if len(problems) != 1 || !strings.HasPrefix(problems[0], name+": ") {
			t.Errorf("%s: %q, want one problem of %s", what, problems, name)
		}
	}
	for old, new := range map[string]string{
		"`still open: 1.1`":             "`open still: 1.1`",
		"`returned: 1.1`":               "`reopened: 1.1`",
		"`made by its correction: 1.1`": "`made by the correction: 1.1`",
		"`not corrected yet: 1.1`":      "`pending: 1.1`",
	} {
		broken("the form "+old+" changed", "roles/reviewer.md", old, new)
	}
	for _, one := range theRoles {
		name := "roles/" + one.role + ".md"
		broken("the part of the "+one.role+" role taken out", name, one.parts[0], "")
	}
}

func TestRepeatsR5AC3(t *testing.T) {
	lessons := reviewText(t, filepath.Join(repoRoot(t), "references"), "lessons.md")
	section := reviewSection(t, lessons, "\n## 12. Adopted, not yet judged by a round\n", "")
	row := oneLine(t, section, "| A repeat of a finding is shown")
	cells := strings.Split(strings.Trim(row, "| "), " | ")
	if len(cells) != 4 {
		t.Fatalf("the row has %d cells", len(cells))
	}
	if cells[1] != "not from pstack: a decision of 2026-12-22" {
		t.Errorf("the source of the row is %q", cells[1])
	}
	reviewClauses(t, cells[0],
		"it ends only when a reviewer closes it or it is left, a blocker or a major only on an answer of the operator")
	reviewClauses(t, cells[3],
		"the repeats by relation", "who diagnosed each", "whether that agent had proposed the failed correction",
		"whether the next round closed it",
		"when it did not, whether the diagnosis had failed or the correction had left a part",
		"the titles that hold the id of an earlier finding and none of the forms",
		"`factory rework` shows the diagnosis of another agent as first pass, so these steps are counted apart")
	reviewClauses(t, section, "Nor does the row on a defect that comes back.",
		"One row does not come from pstack: its second column says so.")
	for _, claim := range []string{"improves", "saves", "faster", "cheaper"} {
		if strings.Contains(row, claim) {
			t.Errorf("the row claims a gain: %q", claim)
		}
	}
}
