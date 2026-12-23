package setup

// The texts that a round gets, and the guides of the repository, on what was asked,
// what exists already and who reads a risky text. Each clause is written here and
// looked for where its reader finds it: a part of the plan, a row of its table, a
// bullet or a step of a role, a section of a guide. A missing file, part, row or
// bullet fails.

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// intentPart gives one part of the section "Intent, reuse and risks" of a plan.
func intentPart(t *testing.T, plan, title string) string {
	t.Helper()
	section := reviewSection(t, plan, "\n## Intent, reuse and risks\n", "\n## ")
	if title == "Risks" {
		return reviewSection(t, section, "\n### Risks\n", "")
	}
	return reviewSection(t, section, "\n### "+title+"\n", "\n### ")
}

// intentPlan is the part of that name in the plan of a new round.
func intentPlan(t *testing.T, title string) string {
	t.Helper()
	return intentPart(t, reviewText(t, reviewRound(t), "PLAN.md"), title)
}

// wantLine compares the one line that starts so with its whole text: a sentence that
// is there does not stop another next to it from saying the opposite.
func wantLine(t *testing.T, text, start, want string) {
	t.Helper()
	if got := oneLine(t, text, start); got != want {
		t.Errorf("line %q:\ngot:  %s\nwant: %s", start, got, want)
	}
}

func TestIntentR1AC2(t *testing.T) {
	plan := reviewText(t, reviewRound(t), "PLAN.md")
	wantLine(t, intentPart(t, plan, "Compare with the source"), "- **The state and the scope stay.**",
		"- **The state and the scope stay.** What a source asks the product to do is required. "+
			"What it permits is allowed, and is written neither as \"shall\" nor as \"shall not\". "+
			"What the operator refused is declined, for the items and the reason given. "+
			"What somebody proposes is open until the operator decides. \"Not in this release\" is not \"never\". "+
			"For a technology or a skill, only \"Choices\" and the board give the state.")
	// The part that the bullet points at is there.
	reviewClauses(t, plan, "\n### Choices\n")
}

func TestIntentR1AC4(t *testing.T) {
	plan := reviewText(t, reviewRound(t), "PLAN.md")
	part := intentPart(t, plan, "Compare with the source")
	reviewClauses(t, part, "Before the text goes to approval, correct or ask what this table does not leave to you:")
	wantLine(t, part, "| Statement |", "| Statement | Who may change it or leave it out |")

	rows := 0
	for _, line := range strings.Split(part, "\n") {
		if strings.HasPrefix(line, "|") {
			rows++
		}
	}
	if rows != 8 {
		t.Errorf("the table has %d lines, want a head, a rule and six rows", rows)
	}
	wantLine(t, part, "| what the issue", "| what the issue, a document linked to it or the row of the Queue requires, "+
		"what the operator declined, and every other decision of the operator, also one that an approved specification records | only the operator |")
	wantLine(t, part, "| a proposal that is still open |", "| a proposal that is still open | only the operator. "+
		"An open technology or skill, and any choice that \"Decisions reserved to the operator\" lists, waits for the answer. "+
		"When this plan lets agents take the other choices by default, one of those goes on with the recommended option: "+
		"name it in the text that ends your step, and the orchestrator asks it as a non-blocking question with its `default`. "+
		"The proposal stays open: the text writes it neither as required nor as excluded |")
	wantLine(t, part, "| what is allowed |", "| what is allowed | the agent that settles the approach uses it or leaves it out, with its reason; "+
		"for a skill, each agent that gets it. Only the operator turns it into an obligation or a ban, or changes its scope |")
	wantLine(t, part, "| a rule of a repository,", "| a rule of a repository, a rule or a boundary of this plan | only the operator. "+
		"The name of a file or a command in a rules file that the work makes out of date is no rule: correct it with the item, and list it |")
	wantLine(t, part, "| the rest of an approved specification,", "| the rest of an approved specification, the one of the item included | "+
		"an agent, through the usual revision or a declared impact on that specification: when a source asks for it or cannot be met without it, "+
		"when the work shows that the text is wrong or incomplete, such as a proof that cannot run or a criterion that the design cannot meet, "+
		"or when the operator answers. List a change that no source asks for with what you observed: a reviewer reads it, and the operator is not asked. "+
		"What this plan reserves, such as a product choice that no source settles, still goes to the operator, "+
		"and so does what a limit that the operator wrote in this plan forbids, whatever else is taken by default |")
	wantLine(t, part, "| a choice that a specification marks", "| a choice that a specification marks as its writer's own | "+
		"an agent, through the usual revision, with its reason. A mark whose choice comes from a source or from the operator is no such choice |")

	// A limit on proofs belongs to the plan of one round, not to this rule.
	section := reviewSection(t, plan, "\n## Intent, reuse and risks\n", "\n## ")
	reviewReject(t, section, "earlier feature")
	reserved := reviewSection(t, plan, "\n## Decisions reserved to the operator\n", "\n## ")
	reviewReject(t, reserved, "proof")
}

func TestIntentR1AC5(t *testing.T) {
	wantLine(t, intentPlan(t, "Compare with the source"), "- **A source that you could not read,",
		"- **A source that you could not read, or two that disagree** with no later answer of the operator, is an open question. "+
			"Name the first as not compared. What a source of the item asks to change in an approved specification is the item itself "+
			"and no disagreement, unless that text records a decision of the operator.")
}

func TestIntentR3AC2(t *testing.T) {
	part := intentPlan(t, "Reuse before building")
	wantLine(t, part, "- **Compare**", "- **Compare** at least one way to reuse with the smallest solution of our own, against the criteria of the item: "+
		"what each covers, what it leaves to build, what it costs to keep, and the observation behind it. "+
		"Every open or allowed technology of the item is one of the options. When nothing was found, one line that points to the record is enough.")
}

func TestIntentR3AC3(t *testing.T) {
	wantLine(t, intentPlan(t, "Reuse before building"), "- **To build what exists already,**",
		"- **To build what exists already,** give the reason that the comparison found, with its observation: "+
			"a criterion or a sourced constraint that the existing solution fails, or a cost larger than what it saves. "+
			"\"It is simple enough to write\" and \"it needs the operator's consent\" are no reasons. "+
			"A failure that nobody observed or read in the documentation is written as not confirmed. Reuse is preferred, and it is no obligation.")
}

func TestIntentR3AC4(t *testing.T) {
	wantLine(t, intentPlan(t, "Reuse before building"), "- **Ask**",
		"- **Ask** when the option that you recommend needs a decision that this plan reserves, or leaves out a technology that is still open: "+
			"the options next to each other, what each costs, and the one you recommend. "+
			"Until the answer, neither adopt it nor exclude it, and do not take your own solution only because it needs no answer. "+
			"What the operator already answered for that item is not asked again.")
}

func TestIntentR4AC7(t *testing.T) {
	wantLine(t, intentPlan(t, "Risks"), "**How a reading that is due ends.**",
		"**How a reading that is due ends.** Only with a round 0 of a reviewer that finds no blocker and no major. "+
			"Taking the risky sentence out, explaining why the risk is small, or an answer of the operator does not end it. "+
			"Nobody else reads in the reviewer's place: the text waits, and the other items go on.")
}

// intentRole is a role of a new round.
func intentRole(t *testing.T, name string) string {
	t.Helper()
	return reviewText(t, reviewRound(t), "roles/"+name+".md")
}

// intentStep is the one line of a part of a role, from its heading to the next
// one or to the end of the role, that starts so.
func intentStep(t *testing.T, role, heading, start string) string {
	t.Helper()
	part, _, _ := strings.Cut(reviewSection(t, intentRole(t, role), "\n## "+heading+"\n", ""), "\n## ")
	return oneLine(t, part, start)
}

func TestIntentR1AC1(t *testing.T) {
	part := intentPlan(t, "Compare with the source")
	wantLine(t, part, "The **sources** of an item",
		"The **sources** of an item are its issue or document, what these link to, its row of \"Queue\", its rows of \"Choices\", "+
			"and the operator's answers and decisions about it. A later answer or decision of the operator prevails over an earlier source. "+
			"For a revision, the approved text that it changes is one too. The rules files of its repositories, the rules and boundaries of this plan "+
			"and the approved specifications that it touches are sources that hold without being repeated: a text that says nothing about one has lost nothing.")
	wantLine(t, part, "- **From the source to the text.**", "- **From the source to the text.** Each statement has its place: "+
		"a criterion, a constraint, an exclusion, an open question or, for a permission, a line that keeps the words of the source. "+
		"Go back to the sources at every phase, because an earlier phase can have lost something already. What an earlier phase holds need not be repeated.")
	wantLine(t, part, "- **From the text to the source.**", "- **From the text to the source.** Each criterion, constraint and exclusion "+
		"has a sentence behind it, or is marked as the writer's own. A revision compares what it adds, changes and removes.")

	before := reviewSection(t, intentRole(t, "spec"), "\n## Per item\n", "\n1. **Read.**")
	wantLine(t, before, "**Before you open the review of any phase,**", "**Before you open the review of any phase,** "+
		"compare it with the sources of the item in both directions, as PLAN.md, \"Compare with the source\", says. "+
		"Correct or ask what the table there does not leave to you, and list the other differences in the text that closes the step.")
}

func TestIntentR1AC3(t *testing.T) {
	line := oneLine(t, intentPlan(t, "Compare with the source"), "In the text that ends your step,")
	reviewClauses(t, line,
		"list each statement that was lost, changed, or added with no source: the words of the source, the place in the text and the reason.",
		"With none, one line says so and names what you compared: `Differences: none; compared with the issue, its row of the Queue and the rules file`.",
		"No separate report, and no list of what matches.")
	before := reviewSection(t, intentRole(t, "spec"), "\n## Per item\n", "\n1. **Read.**")
	reviewClauses(t, before, "list the other differences in the text that closes the step")
}

func TestIntentR1AC6(t *testing.T) {
	critical := "Critical reading of a specification (round 0, before its approval and before any code)"
	wantLine(t, reviewSection(t, intentRole(t, "reviewer"), "\n## "+critical+"\n", "\n## "), "1. Read the item's board,",
		"1. Read the item's board, its source, and the documents of the specification that are written. "+
			"Compare the text with the sources yourself, in both directions, as PLAN.md, \"Compare with the source\", says, "+
			"and not from the writer's list: a finding quotes the sentence that was lost, hardened or added. "+
			"When the hand-off names a risk, or you find one, that the requirements had no reading for, read them for it in the same round.")
}

func TestIntentR1AC8(t *testing.T) {
	wantLine(t, reviewSection(t, intentRole(t, "implementer"), "\n## Maintenance items\n", "\n## "), "At the end compare",
		"At the end compare the result with the source, as PLAN.md, \"Compare with the source\", says: "+
			"your record names what was asked and not done, and what was done and not asked, or says that there is no difference. "+
			"A result that changes a promised behaviour is a feature or a revision: end as blocked.")
	reviewClauses(t, intentStep(t, "reviewer", "Code review", "2. Independently review"),
		"For a maintenance item check the differences that its holder lists against its source.")
}

func TestIntentR2AC1(t *testing.T) {
	reviewClauses(t, intentStep(t, "spec", "Per item", "4. **Requirements.**"),
		"Name the source of each constraint and exclusion, or mark it as your own choice with `<!-- assumed: <choice> -->`.")
	reviewClauses(t, oneLine(t, intentPlan(t, "Compare with the source"), "| a choice that a specification marks"),
		"A mark whose choice comes from a source or from the operator is no such choice")
}

func TestIntentR2AC2(t *testing.T) {
	reviewClauses(t, intentStep(t, "spec", "Per item", "4. **Requirements.**"),
		"Where no source requires a technology, a structure or a tool, state the result that is needed and leave the means to the design.")
}

func TestIntentR3AC1(t *testing.T) {
	wantLine(t, intentPlan(t, "Reuse before building"), "- **Look**", "- **Look** in the repositories of the item, "+
		"in the standard library and the platform, in the dependencies in use, at what a source proposes, and at what is publicly available. "+
		"Record for each: found, not found, or not checked and why. A name that is not public stays out of any search outside the machine.")
	reviewClauses(t, intentStep(t, "spec", "Per item", "5. **Design.**"),
		"For a new part, look for what exists and compare it under \"Options Considered\", as PLAN.md, \"Reuse before building\", says.")
	reviewClauses(t, reviewSection(t, intentRole(t, "implementer"), "\n## Maintenance items\n", "\n## "),
		"When it needs a new part, first look for what exists and write the comparison with "+
			"`bin/factory note <item> --section implementation --file <comparison>`, as \"Reuse before building\" says.")
}

func TestIntentR3AC5(t *testing.T) {
	wantLine(t, intentPlan(t, "Reuse before building"), "This is for a **new part**:", "This is for a **new part**: "+
		"something that the product or its checks do not have yet and that an existing solution could stand in for, "+
		"such as a protocol, a format, a client, a parser, a tool or a harness. "+
		"A new module, command or test file that holds only the product's own behaviour is none. An item without a new part owes nothing here.")
	reviewClauses(t, oneLine(t, intentRole(t, "reviewer"), "   - **the premise:**"),
		"For a new part, does the comparison of PLAN.md, \"Reuse before building\", stand on what was observed?",
		"An item without one owes none, and that is no finding")
}

// riskEntries are the entries of the list of risks, without their last mark.
var riskEntries = []string{
	"a new dependency or framework, or a new major version of one in use: from the moment a source proposes it, and also after it is allowed or required",
	"a protocol, a format or a client built by hand",
	"a choice between architectures that would change most of the design",
	"a change of an approved specification, or of an interface that others use",
	"authentication or sensitive data",
	"a new system of verification",
	"a scope that differs from the source",
	"a constraint with no source",
	"an uncertainty, such as a cause that is not confirmed, a source that was not read, or an open choice on which the text rests",
}

// riskCopies counts, for each entry, the list items of the texts that start with
// it. An entry that a sentence uses is no copy of the list.
func riskCopies(texts map[string]string) map[string]int {
	found := map[string]int{}
	for _, text := range texts {
		for _, line := range strings.Split(text, "\n") {
			item, ok := strings.CutPrefix(strings.TrimSpace(line), "- ")
			if !ok {
				continue
			}
			for _, entry := range riskEntries {
				if strings.HasPrefix(item, entry) {
					found[entry]++
				}
			}
		}
	}
	return found
}

func TestIntentR4AC1(t *testing.T) {
	texts := intentFiles(t, reviewRound(t))
	spec := "roles/spec.md"
	if texts["PLAN.md"] == "" || texts[spec] == "" {
		t.Fatal("the round has no plan or no spec role")
	}

	part := intentPart(t, texts["PLAN.md"], "Risks")
	reviewClauses(t, part, "A reviewer reads the requirements of an item before their approval (round 0) "+
		"when one of these applies, or when the writer or the orchestrator is in doubt:")
	var listed []string
	for _, line := range strings.Split(part, "\n") {
		if item, ok := strings.CutPrefix(line, "- "); ok {
			listed = append(listed, strings.TrimRight(item, ".;"))
		}
	}
	if strings.Join(listed, "\n") != strings.Join(riskEntries, "\n") {
		t.Errorf("the list of the plan:\ngot:\n%s\nwant:\n%s", strings.Join(listed, "\n"), strings.Join(riskEntries, "\n"))
	}
	for _, entry := range riskEntries {
		if n := riskCopies(texts)[entry]; n != 1 {
			t.Errorf("%d copies of %q in the round, want one", n, entry)
		}
		// The count sees one more copy of each entry, and no sentence that uses it.
		more := maps.Clone(texts)
		more[spec] += "\n- " + entry + ";\n"
		if n := riskCopies(more)[entry]; n != 2 {
			t.Errorf("%q copied into a role: %d copies counted, want 2", entry, n)
		}
		more[spec] = texts[spec] + "\nA sentence may say that " + entry + " is read first.\n"
		if n := riskCopies(more)[entry]; n != 1 {
			t.Errorf("%q used in a sentence: %d copies counted, want 1", entry, n)
		}
	}
	for _, name := range []string{"spec", "orchestrator", "reviewer", "implementer"} {
		if !strings.Contains(texts["roles/"+name+".md"], "PLAN.md, \"Risks\"") {
			t.Errorf("%s has no way to the list", name)
		}
	}
	for _, name := range []string{"tester", "monitor"} {
		if strings.Contains(texts["roles/"+name+".md"], "\"Risks\"") {
			t.Errorf("%s, which neither writes nor builds, is sent to the list", name)
		}
	}
}

func TestIntentR4AC2(t *testing.T) {
	reviewClauses(t, intentStep(t, "spec", "Per item", "4. **Requirements.**"),
		"In the closing text name the risks of PLAN.md, \"Risks\", that apply, or say that none does and why.")
	reviewClauses(t, oneLine(t, intentPlan(t, "Risks"), "**Stated, then checked.**"),
		"The writer names the risks that apply, or says that none does and why: "+
			"`Risks: none; no new part, no proposed dependency, no approved specification changed, all sources read`.",
		"\"Low risk\" says nothing.")
}

func TestIntentR4AC3(t *testing.T) {
	role := intentRole(t, "spec")
	wantLine(t, reviewSection(t, role, "\n## Approvals\n", "\n## "), "- **The requirements**",
		"- **The requirements** stay unapproved when you close their step, also when you found no risk: another agent confirms that first. "+
			"When a risk of PLAN.md, \"Risks\", applies or somebody is in doubt, they are approved only after a round 0 that found no blocker and no major. "+
			"When the approval is yours, the assignment of `design` says to give it first.")
	reviewClauses(t, intentStep(t, "spec", "Per item", "4. **Requirements.**"), "Open the review and approve nothing.")
	reviewReject(t, role, "approved as soon as they are in review", "approve when the approval is yours")
}

func TestIntentR4AC4(t *testing.T) {
	bullet := oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**")
	reviewClauses(t, bullet,
		"when the spec agent closes `requirements`, open them in each worktree of the item, and check the risks and the differences that it stated "+
			"against those texts, the sources of the item and the list of PLAN.md, \"Risks\": "+
			"a dependency, a format or a limit that only one of the texts names counts too, also the text of a second repository.",
		"You may add a risk and never remove one, and you do not judge whether the text is good.")
	reviewClauses(t, oneLine(t, intentPlan(t, "Risks"), "**Stated, then checked.**"),
		"The orchestrator checks that against the text of the requirements in each worktree of the item, the sources and this list: "+
			"a dependency that only the text of a second repository names counts too.",
		"It can add a risk, and removes none.")
}

func TestIntentR4AC5(t *testing.T) {
	role := intentRole(t, "orchestrator")
	reviewClauses(t, oneLine(t, role, "- Hand work with"), "`round0` (with `--on requirements`, `--on design` or `--on tasks`)")
	reviewClauses(t, oneLine(t, role, "- **Requirements:**"),
		"With a risk or a doubt, yours or the writer's, assign `round0` with `--on requirements` to a reviewer, name the risk in `--text`, "+
			"and ask for no approval before a round that found no blocker and no major.")
	plan := reviewText(t, reviewRound(t), "PLAN.md")
	reviewClauses(t, oneLine(t, plan, "4. **Reviewer: critical reading (round 0)"),
		"On the requirements in review when a risk of \"Risks\" applies or somebody is in doubt, and always on the design and on the tasks in review.")
}

func TestIntentR4AC6(t *testing.T) {
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**"),
		"With none, get the approval without a reading, as below, and assign `design`.")
	plan := reviewText(t, reviewRound(t), "PLAN.md")
	reviewClauses(t, oneLine(t, intentPart(t, plan, "Risks"), "**Stated, then checked.**"), "When both find none, no reading is due.")
	reviewClauses(t, oneLine(t, plan, "5. **Approval,**"),
		"and without one when the orchestrator has confirmed that no risk applies and nobody is in doubt")
}

func TestIntentR4AC8(t *testing.T) {
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**"),
		"While no reviewer can take a reading that is due, the requirements stay in review, nobody else reads them, "+
			"and the other items go on; ask the assistant when that lasts.")
	reviewClauses(t, oneLine(t, intentPlan(t, "Risks"), "**How a reading that is due ends.**"),
		"Nobody else reads in the reviewer's place: the text waits, and the other items go on.")
}

func TestIntentR4AC9(t *testing.T) {
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**"),
		"Requirements that were approved without a reading that was due get it before you assign the next phase.",
		"A blocker or a major in approved requirements, also one that a round on the design found, goes to `fixes`, "+
			"and the corrected text to `round0` with `--on requirements`.",
		"After a clean round on it get a new approval, then assign `design`, also when it was written already.",
		"The last round decides, also when `bin/factory approve` still answers \"approved\".")
	reviewClauses(t, oneLine(t, intentRole(t, "spec"), "When the reviewer's critical reading sends a phase back:"),
		"correct it, run `walden reconcile <feature>` when that phase was approved, validate, open its review again,")
}

func TestIntentR4AC10(t *testing.T) {
	plan := reviewText(t, reviewRound(t), "PLAN.md")
	wantLine(t, intentPart(t, plan, "Risks"), "**A risk that appears later**",
		"**A risk that appears later** is stated by whoever finds it, in the text that ends its step. "+
			"The reviewer of the design then reads the requirements for it too. In an implementation it stops the step as blocked, before that part is built. "+
			"A revision that starts at its design or at its tasks is read in the same way: requirements that it does not change need no step and no new approval.")
	reviewClauses(t, oneLine(t, plan, "- **revision:**"), "Start at its earliest affected phase")

	reviewClauses(t, intentStep(t, "spec", "Per item", "5. **Design.**"), "Name in the closing text a risk that the requirements did not state.")
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**"), "also one that a round on the design found")
	reviewClauses(t, intentStep(t, "reviewer", "Critical reading of a specification (round 0, before its approval and before any code)", "1. Read the item's board,"),
		"When the hand-off names a risk, or you find one, that the requirements had no reading for, read them for it in the same round.")
	reviewClauses(t, intentStep(t, "implementer", "Per item", "4. **When the specification is wrong or incomplete,**"),
		"a risk of PLAN.md, \"Risks\", that it does not name")
}

func TestIntentR4AC11(t *testing.T) {
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Maintenance items:**"),
		"Look for a risk of PLAN.md, \"Risks\", before you assign one.",
		"With none, assign `implementation`, then `review`.",
		"With one, in doubt, or when the implementer finds one later, assign `preparation` to the implementer, "+
			"to write what is asked, the risk and the comparison and to build nothing; then `round0` with `--on requirements` to a reviewer.",
		"A blocker or a major goes back to the implementer as `fixes`, and to the reviewer again.",
		"Assign `implementation` after a round that found none.")
	wantLine(t, reviewSection(t, intentRole(t, "implementer"), "\n## Maintenance items\n", "\n## "), "When the orchestrator assigns `preparation`,",
		"When the orchestrator assigns `preparation`, a risk of PLAN.md, \"Risks\", applies. "+
			"Write what is asked, the risk and the comparison of \"Reuse before building\", "+
			"close with `bin/factory done <item> --step preparation --file <comparison>`, and build nothing: a reviewer reads it first, "+
			"and `implementation` is a step of its own. When you find such a risk later, end the step as blocked before you build that part. "+
			"Without one, implement and test directly. When it needs a new part, first look for what exists and write the comparison with "+
			"`bin/factory note <item> --section implementation --file <comparison>`, as \"Reuse before building\" says.")
	reviewClauses(t, intentRole(t, "reviewer"),
		"For a maintenance item with a risk you read, `on` `requirements`, what the implementer wrote on the board before it builds.")
	reviewClauses(t, oneLine(t, intentPlan(t, "Risks"), "A maintenance item is read in the same case,"),
		"before anyone builds: the implementer writes what is asked, the risk and the comparison, and the reviewer reads that.")

	// A verify skill is such an item.
	dir := reviewRound(t)
	wantLine(t, reviewText(t, dir, "skills/create-verification-skill/SKILL.md"), "- **Read before it is built.**",
		"- **Read before it is built.** It is a new system of verification, one of PLAN.md, \"Risks\". "+
			"Close `preparation` with what is asked, the tools that exist and your comparison, as your role says. "+
			"Steps 2 to 5 start with `implementation`.")
	reviewClauses(t, oneLine(t, reviewText(t, dir, "skills/README.md"), "| `create-verification-skill` |"),
		"A reviewer reads the proposal before the skill is generated.")
}

// intentFiles reads the Markdown files under a folder, keyed by their path in it.
func intentFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	texts := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		texts[filepath.ToSlash(name)] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(texts) == 0 {
		t.Fatal("no Markdown file in", dir)
	}
	return texts
}

func TestIntentR1AC7(t *testing.T) {
	wantLine(t, writingThePlan(t), "- **Compare the plan with what was asked,**",
		"- **Compare the plan with what was asked,** before you ask for the OK. Show the operator, one line each, what the plan leaves out or changes, "+
			"among the statements that only the interview holds and the proposals, permissions, refusals and exclusions of the sources. "+
			"What an issue asks the product to do needs no line when the row of the Queue names that issue, and gets one when the row says something else. "+
			"What stands in \"Choices\" is carried and is not asked again. With nothing left out or changed, say so in one line.")
	screen := guidePart(t, "interview.md", "## 6. The OK", "")
	reviewClauses(t, oneLine(t, screen, "- the items, as a table,"),
		"and below it what the plan leaves out or changes of what was asked, one line each")
	reviewClauses(t, oneLine(t, changesOfPlan(t), "A new item during the round follows the same cycle."),
		"Before its first step is assigned, and when a row of the Queue changes, show the operator what the plan leaves out or changes of what was asked, "+
			"as at the interview ([interview.md](interview.md), section 5).")
	skill := reviewText(t, repoRoot(t), "SKILL.md")
	reviewClauses(t, oneLine(t, skill, "5. Write the plan"), "what the plan leaves out or changes of what was asked")
}

// oldSentences are the sentences of the rule before this one.
var oldSentences = []string{
	"approved as soon as they are in review",
	"Open the review, and approve when the approval is yours",
	"The requirements need no reading",
	"straight to an implementer, then to the reviewer",
	"Implement and test directly, with no specification and no Walden step",
	"The requirements are approved when they are in review",
	"No specification: an implementer, then the reviewer",
	"It goes to an implementer, and then to the reviewer",
}

func TestIntentR5AC1(t *testing.T) {
	root := repoRoot(t)
	texts := map[string]string{}
	for label, dir := range map[string]string{"round": reviewRound(t), "references": filepath.Join(root, "references")} {
		for name, text := range intentFiles(t, dir) {
			texts[label+"/"+name] = text
		}
	}
	for _, name := range []string{"SKILL.md", "README.md"} {
		texts[name] = reviewText(t, root, name)
	}
	for name, text := range texts {
		// A sentence that a line break splits is the same sentence.
		text = strings.Join(strings.Fields(text), " ")
		for _, old := range oldSentences {
			if strings.Contains(text, old) {
				t.Errorf("%s: the old rule: %q", name, old)
			}
		}
	}

	// Each text that speaks of the approval of requirements or of the start of a
	// maintenance item has the new rule there.
	reviewClauses(t, oneLine(t, intentRole(t, "spec"), "- **The requirements**"),
		"When a risk of PLAN.md, \"Risks\", applies or somebody is in doubt, they are approved only after a round 0 that found no blocker and no major.")
	reviewClauses(t, oneLine(t, intentRole(t, "orchestrator"), "- **Requirements:**"),
		"With a risk or a doubt, yours or the writer's, assign `round0` with `--on requirements` to a reviewer",
		"With none, get the approval without a reading")
	reviewClauses(t, intentRole(t, "reviewer"),
		"It hands you the requirements first when a risk of PLAN.md, \"Risks\", applies or somebody is in doubt.",
		"For a maintenance item with a risk you read, `on` `requirements`, what the implementer wrote on the board before it builds.",
		"What it hands you is not approved until you have read it.",
		"A design, a task plan or requirements that you read are approved only on the last such line, when it has no blocker and no major",
		"Corrected design or tasks return to round 0, never delta, and so do requirements that had one.")
	reviewClauses(t, reviewSection(t, intentRole(t, "implementer"), "\n## Maintenance items\n", "\n## "),
		"a reviewer reads it first", "Without one, implement and test directly.")

	plan := reviewText(t, reviewRound(t), "PLAN.md")
	reviewClauses(t, oneLine(t, plan, "- **maintenance:**"),
		"When a risk of \"Risks\" applies or somebody is in doubt, the implementer first writes what is asked, the risk and the comparison, "+
			"and a reviewer reads that before anything is built; otherwise the work starts without a reading.",
		"The result goes to the reviewer in every case.")
	reviewClauses(t, oneLine(t, plan, "4. **Reviewer: critical reading (round 0)"),
		"On the requirements in review when a risk of \"Risks\" applies or somebody is in doubt")
	reviewClauses(t, oneLine(t, plan, "5. **Approval,**"),
		"The requirements are approved after that reading when it is due, and without one when the orchestrator has confirmed that no risk applies and nobody is in doubt")
	reviewClauses(t, oneLine(t, reviewSection(t, plan, "\n## Delegated approval\n", "\n## "), "Whoever approves,"),
		"a design, a task plan and the requirements that \"Risks\" sends to a reading are approved after the reviewer's round 0",
		"Other requirements are approved without a round 0, and the spec agent never approves requirements in the step in which it wrote them.")

	reviewClauses(t, oneLine(t, questions(t), "15. **Delegated approval.**"),
		"So are requirements with one of the risks that the plan lists, or in doubt.",
		"The others are approved without a reading, once the orchestrator has found no risk either, and never in the step that wrote them.")
	reviewClauses(t, oneLine(t, discovery(t), "| A verify skill |"),
		"It is a new system of verification, so a reviewer reads the proposal of the implementer before anything is built (the plan, \"Risks\").")

	running := guideText(t, "running.md")
	reviewClauses(t, oneLine(t, running, "**An approval reads what round 0 left.**"),
		"The command approves requirements that have no round 0: it does not know whether a reading was due.",
		"Requirements with a risk of the plan's \"Risks\", or in doubt, are read first, and the others are not.",
		"The orchestrator asks you for the approval when neither it nor the writer found a risk or had a doubt, or after a round 0 that found no blocker and no major.")

	skill := texts["SKILL.md"]
	reviewClauses(t, oneLine(t, skill, "- **Approve through the command.**"),
		"Requirements with a risk, or in doubt, are read first too and the others are not")
	reviewClauses(t, oneLine(t, skill, "3. **A specification is read critically before any code,**"),
		"Requirements with a risk, or in doubt, are read before their approval too, and a maintenance item in the same case before it is built; the others are not.")
	reviewClauses(t, oneLine(t, skill, "| **Reviewer** |"), "requirements with a risk or a doubt")

	lessons := texts["references/lessons.md"]
	reviewClauses(t, lessons, "Requirements with a risk, or in doubt, are read first too and the others are not: that rule is newer, and section 12 has it.")
	reviewClauses(t, oneLine(t, lessons, "| 3. A specification is read critically before any code |"),
		"asking for the reading of requirements with a risk", "the log does not say that a risk applied")

	readme := texts["README.md"]
	reviewClauses(t, oneLine(t, readme, "| Reviewer |"),
		"reads each design and task plan, and requirements with a risk or a doubt, critically before their approval and before any code")
	reviewClauses(t, readme, "An implementer does it, and the reviewer reads the result.")
	reviewClauses(t, oneLine(t, readme, "2. **Round 0.**"),
		"It reads the requirements first when they carry a risk, such as a new dependency, or when somebody is in doubt, and not otherwise.")
	reviewClauses(t, readme,
		"When it carries a risk, such as a new test harness, or somebody is in doubt, the reviewer reads the proposal before anything is built, and not otherwise.")
	reviewClauses(t, oneLine(t, readme, "- **Who approves the specifications.**"),
		"and so are requirements that carry a risk or a doubt. Other requirements are approved without one.")
}

func TestIntentR5AC3(t *testing.T) {
	part := guidePart(t, "lessons.md", "## 12. Adopted, not yet judged by a round", "")
	row := oneLine(t, part, "| A text is compared with its source in both directions,")
	cells := strings.Split(strings.Trim(row, "|"), "|")
	if len(cells) != 4 {
		t.Fatalf("%d cells in the row, want four: %s", len(cells), row)
	}
	reviewClauses(t, cells[0], "what exists is weighed before a new part is built",
		"requirements with a risk or a doubt are read before their approval")
	reviewClauses(t, part, "One row does not come from pstack: its second column says so.")
	reviewClauses(t, cells[1], "not from pstack: a decision of 2026-12-22")
	if got := strings.TrimSpace(cells[2]); !strings.HasPrefix(got, "none.") {
		t.Errorf("evidence of ours: %q, want none", got)
	}
	reviewClauses(t, cells[3], "the readings of requirements, with the blockers and majors that each found",
		"the differences with the source that a later reading found after requirements were approved without one")
	reviewReject(t, strings.ToLower(row), "improves", "saves", "faster", "cheaper")
}
