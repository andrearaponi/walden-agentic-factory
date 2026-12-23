package setup

// The texts that a round gets on how an item is proven. Each clause is written
// here and looked for where its reader finds it: a part of the procedure, a step
// or a bullet of a role, the line below the list of risks. A rule with a limit is
// compared with its whole line, so that a sentence next to it cannot say the
// opposite. A missing file, part, step or line fails.

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const verificationSkill = "skills/verification-design/SKILL.md"

// verificationPart gives one part of the procedure of a new round, from its title
// to the next one.
func verificationPart(t *testing.T, title string) string {
	t.Helper()
	return procedurePart(t, reviewText(t, reviewRound(t), verificationSkill), title)
}

func procedurePart(t *testing.T, text, title string) string {
	t.Helper()
	part, _, _ := strings.Cut(reviewSection(t, text, "\n## "+title+"\n", ""), "\n## ")
	return part
}

// roleLine is the one line of a part of a role of the round in dir, from its
// heading to the next one or to the end of the role, that starts so.
func roleLine(t *testing.T, dir, role, heading, start string) string {
	t.Helper()
	part, _, _ := strings.Cut(reviewSection(t, reviewText(t, dir, "roles/"+role+".md"), "\n## "+heading+"\n", ""), "\n## ")
	return oneLine(t, part, start)
}

var procedurePath = regexp.MustCompile("`([^`]*skills/verification-design/SKILL\\.md)`")

// opened follows the paths of the procedure that a line names, as its reader
// does, and gives the line with each of them written as <procedure>.
func opened(t *testing.T, dir, line string) string {
	t.Helper()
	found := procedurePath.FindAllStringSubmatch(line, -1)
	if len(found) == 0 {
		t.Fatalf("no path of the procedure in: %s", line)
	}
	want, err := os.Stat(filepath.Join(dir, verificationSkill))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range found {
		got, err := os.Stat(path[1])
		if err != nil || !os.SameFile(got, want) {
			t.Fatalf("%s does not open the procedure of the round: %v", path[1], err)
		}
	}
	return procedurePath.ReplaceAllString(line, "<procedure>")
}

// The lines of the procedure that hold a rule or a definition.
const (
	theWriter        = "You are the **writer** here when you write the specification of an item, and when you implement an item that has none. For such an item a *criterion* is what the item asks for or an approved specification promises. What this text asks you to state then goes on the board: in the proposal when PLAN.md, \"Risks\", asks for one, and otherwise in the text that ends your step. \"Thin outcomes\" is for the task plan of a specification."
	thinDefinition   = "A **thin outcome** is small and complete: it goes from the entry that a user or a caller has, through the real parts of the product, to the effect that they can observe, with as little behaviour as that needs."
	endEachTask      = "- **End each task in a thin outcome with its own proof.** \"One report with one column downloads through the real route; all the columns; an unknown report gives 404\" does. \"Storage query, CSV writer, route, tests\" does not: nothing can be downloaded before the third task, and nothing is proven before the fourth. The proof crosses the real path in the cheapest way that does so. A change that fits in one task stays one task."
	endsInNone       = "- **A task that ends in none** names in the plan the reason, what it leaves checkable, and the task that first observes it from outside. Thin outcomes are preferred, and they are no obligation. \"A thin outcome would need a route that exists only for that; the old reports still read back; task 3 observes it\" is enough. \"The layers are clearer\" and \"preparation\" are not. A refactor that keeps the behaviour names the existing proofs that must still pass, and that is enough. In an item with two repositories a task ends at the interface of its own, and the plan names where the two are first observed together."
	onlyProves       = "- **A task that only proves,** such as one that needs a browser or a container, passes when each outcome that it observes had a proof of its own in an earlier task, or when the task that built the outcome names it as the first that observes it. When several outcomes wait for one such task, the first of them is observed before the others are built: one layout, the browser test, the other three layouts, the browser test on them."
	crossFirst       = "- **Cross before you widen.** When parts have not worked together before, the outcome that crosses them comes before the outcomes that widen it: the download of one column before the other columns and the 404. No item starts before one that it needs."
	clientDefinition = "A **standard client** is one that the item does not write and that others use for the same interface: a browser, `curl`, the HTTP client or the CSV reader of a standard library, the official client of a database or, for a command line, a shell or a test that starts the built program."
	lookFirst        = "- **Look before you build.** When a proof has to drive or observe the product, consider first the test tools and helpers of the repository, its verify skill when it has one, and the standard clients of the interface. A new part of a proof owes the look and the comparison of PLAN.md, \"Reuse before building\", whether it is a harness or not: a hand-written client, or a parser of the output, owes them too. That record names these three places, and there is no second record."
	observeInterface = "- **Observe a changed interface through a standard client,** in at least one proof, when the item adds or changes an interface that such a client can use. A wrong content type passes with the product's own client, which ignores it, and fails with a standard HTTP client. Reading a file back with the code that wrote it is not enough. For an option of a command, one proof starts the built program and reads its output and its exit status. A proof of this kind that exists counts when it covers the change. A change behind the interface owes nothing here, and neither does an interface with no standard client."
	noClient         = "- **When no standard client can be had where the proofs run,** name what stays unseen and the independent example that the proof uses instead, such as the exchange in the documentation of the protocol. \"It is not installed\" is not enough: where the plan allows it, install it first, pinned and inside the folder that the plan names. A client that the repository would have to depend on follows \"Reuse before building\". When you recommend it, or a source proposes it and the operator has not decided, it is a question, and it is neither adopted nor excluded meanwhile. Otherwise the reason of your comparison is enough, and nobody is asked."
	harnessOpening   = "A **harness** is what is built so that a proof can run, is neither the product nor the assertion, and decides by a rule of its own something that the proof relies on."
	harnessAssertion = "What only reads, picks out or compares what the product did in a run or what its files say, or works out what it should have done, belongs to the assertion. For the rest, one question tells: is the thing spelled out in the code of the test, or does what was built work it out while the proof runs?"
	spelledOut       = "- *Spelled out:* a reader can point at it before the proof runs. The answer to this request, a value, the moment when a call ends, the order of the steps, the point where the product is held and let go, the number of runs, the result that each run must have. That is no rule, whatever it concerns."
	workedOut        = "- *Worked out:* a rule finds it for cases that the test does not list, often from what the product has just done. How another system asks, answers or writes its data, which timers are due, whether a failed proof runs again, what the results of several proofs amount to together."
	harnessAdditions = "These are examples, and the question decides: the name of its kind, its size and its file do not. Using a harness that exists is none. What is added to one is judged by the same question, as if it stood alone: a new rule of the imitated system is a new harness, and one more answer or one more stop that the test spells out is not."
	harnessRisk      = "Every new harness is a new system of verification, one of PLAN.md, \"Risks\", and so is a new verify skill. State it like any other risk. For an item with no specification it is read before anyone builds it. An item that builds no new harness, and whose sources require and propose none, owes no word about harnesses."
	stateTheHarness  = "- **State what it is for,** in the phase that first needs it, next to the comparison of \"Reuse before building\": the criteria that it serves, the failures of the product that it is meant to show, what it leaves unseen, what has to be built and kept up to date, and how long its proofs run. At least one of these failures is one that no cheaper proof sees. \"For better coverage\" names no failure. A cost that nobody measured is an estimate or unknown, and never zero."
	cheaperProof     = "- **Take the cheaper proof when it shows every one of these failures** and no source of the item requires or proposes the harness: the real storage in a temporary folder, and not a stand-in for the whole database. A harness that a source requires stays: name the cheaper proof and the failures, and only the operator leaves the harness out. When a source proposes it and the operator has not decided, leaving it out is a question to the operator, with the cheaper proof as the recommended option. Until the answer, the text neither rests on the harness nor drops it. When the operator allows it, you may leave it out with your reason."
	smallestHarness  = "- **Compare the smallest harness that still shows these failures,** as the solution of our own. Five signs say where a smaller one is likely: it is more code than the change that it proves; it imitates more of an outside system than the criteria need; it needs a test suite of its own, its seeded faults not counted; it serves one criterion; its proofs run longer than all the other proofs of the item. Name each sign that applies, with the observation that answers it. A sign decides nothing and is no limit: 400 lines for a change of 40 pass when they alone show a lost write. The absence of signs is no approval."
	brokenProduct    = "- **Plan a proof that it reports a broken product as broken:** one seeded fault for each kind of failure, and the same harness on the correct product. A stand-in that answers 404 by itself passes on a product that never does. A script that applies the faults and names the failure that each must cause is no second harness."
	dropAProof       = "- **When you drop, join or make smaller a proof or a harness** that exists, or that stood in a text brought to review, name for each criterion that it covered and that still holds the proof that still fails when that criterion is broken: \"the 404 is held by the route test, which fails when the route answers 200\". \"Covered elsewhere\" is not enough. Of what the item retires, name what was retired."
	costAlone        = "- **Cost alone leaves nothing unproven.** To leave a criterion, a constraint or a case of one without a proof only because of its cost, ask the operator, with the cost and what you recommend. A case is a failure path, an order of events, a platform, a supported agent CLI, a limit on access or on private data. It stays in the plan until the answer. Where the plan takes choices by default, the only default of this question is to keep the case, and the question says so. A criterion that no proof can reach is no saving: the testability review reports it."
	approvedProof    = "- **An approved proof that runs stays as it is** when cost is the only reason to change it, unless a source of the item or an answer of the operator asks for a cheaper one. You can name the cheaper one in your hand-off. When a source asks, that change is the item, through the usual revision, and a limit that the plan sets on such changes still holds. A proof that cannot run or proves the wrong thing goes back to the spec writer, as always."
)

// Two lines of the implementer role that hold a limit.
const (
	stopBeforeHarness = "4. **When the specification is wrong or incomplete,** stop: a proof that cannot run, a contract gap, a criterion the design cannot meet, a risk of PLAN.md, \"Risks\", that it does not name. A harness that it does not name is such a risk, and so is an addition that <procedure>, \"What a harness is\", counts as a new one: stop before you build that part. More lines, one more fixed answer or a barrier stop nobody. Run `bin/factory blocked <item> --reason \"<one line>\" --file <what you found>`, which writes `BLOCKED <item> <reason>`, and end your turn. The spec agent revises it. Never edit approved documents yourself, and never bend the code to make a wrong proof pass."
	maintenanceWriter = "They have no specification and no Walden step. The same checks, commit and board rules apply. You are the writer that <procedure> speaks of: read it when a proof has to drive or observe the product or needs something that does not exist yet, and before you drop, join or make smaller a proof or a harness that exists. The record that closes the step then names what its \"Keep the coverage\" asks for."
)

// The table that sorts by what a helper does: its headings, the rule below them
// and its three rows.
const harnessTable = `| A harness | None |
| --- | --- |
| a function of a test file that starts the product and imitates its clock and its services | a function that builds, copies, starts or calls the product with tools that exist and hands back what came out |
| a stand-in that keeps what it received and answers from it | a test server that gives the answers that the test lists, also when it records or counts the calls |
| a runner that repeats a failed proof, or adds up the results of several | a barrier that stops the product at a point that the test names, the script of a scenario, a table of cases |`

func TestVerificationR1AC1(t *testing.T) {
	part := verificationPart(t, "Thin outcomes")
	wantLine(t, part, "A **thin outcome** is", thinDefinition)
	wantLine(t, part, "- **End each task", endEachTask)

	dir := reviewRound(t)
	reviewClauses(t, opened(t, dir, roleLine(t, dir, "spec", "Per item", "6. **Tasks,**")),
		"End each task in a thin outcome with its own proof, or name why not, as <procedure> says.")
}

func TestVerificationR1AC2(t *testing.T) {
	part := verificationPart(t, "Thin outcomes")
	wantLine(t, part, "- **A task that ends in none**", endsInNone)
	wantLine(t, part, "- **A task that only proves,**", onlyProves)
}

func TestVerificationR1AC3(t *testing.T) {
	wantLine(t, verificationPart(t, "Thin outcomes"), "- **Cross before you widen.**", crossFirst)
}

func TestVerificationR2AC1Text(t *testing.T) {
	dir := reviewRound(t)
	text := reviewText(t, dir, verificationSkill)
	wantLine(t, text, "You are the **writer**", theWriter)
	wantLine(t, procedurePart(t, text, "Clients and tools"), "- **Look before you build.**", lookFirst)
	reviewClauses(t, opened(t, dir, roleLine(t, dir, "spec", "Per item", "5. **Design.**")),
		"Plan the proofs as <procedure> says: standard clients and tools that exist first, and a new harness only with what that text asks for.")

	// The procedure cites two parts of the plan by title.
	plan := reviewText(t, dir, "PLAN.md")
	for _, title := range []string{"Reuse before building", "Risks"} {
		reviewClauses(t, text, `PLAN.md, "`+title+`"`)
		reviewClauses(t, plan, "\n### "+title+"\n")
	}
}

func TestVerificationR2AC2(t *testing.T) {
	part := verificationPart(t, "Clients and tools")
	wantLine(t, part, "A **standard client** is", clientDefinition)
	wantLine(t, part, "- **Observe a changed interface", observeInterface)
}

func TestVerificationR2AC3(t *testing.T) {
	wantLine(t, verificationPart(t, "Clients and tools"), "- **When no standard client", noClient)
}

func TestVerificationR3AC1(t *testing.T) {
	wantLine(t, verificationPart(t, "Before you build a harness"), "- **State what it is for,**", stateTheHarness)
}

func TestVerificationR3AC2(t *testing.T) {
	wantLine(t, verificationPart(t, "Before you build a harness"), "- **Take the cheaper proof", cheaperProof)
}

func TestVerificationR3AC3(t *testing.T) {
	wantLine(t, verificationPart(t, "Before you build a harness"), "- **Compare the smallest harness", smallestHarness)
}

func TestVerificationR3AC4(t *testing.T) {
	wantLine(t, verificationPart(t, "Before you build a harness"), "- **Plan a proof that it reports", brokenProduct)
}

func TestVerificationR3AC5Text(t *testing.T) {
	reviewClauses(t, verificationPart(t, "What a harness is"),
		"An item that builds no new harness, and whose sources require and propose none, owes no word about harnesses.")
}

func TestVerificationR4AC1Text(t *testing.T) {
	wantLine(t, verificationPart(t, "Keep the coverage"), "- **When you drop, join or make smaller", dropAProof)

	dir := reviewRound(t)
	reviewClauses(t, opened(t, dir, roleLine(t, dir, "spec", "Per item", "When the reviewer's critical reading sends a phase back:")),
		`When a correction or a revision drops, joins or makes smaller a proof or a harness, read "Keep the coverage" of <procedure> first, and name in the closing text what it asks for.`)
}

func TestVerificationR4AC2(t *testing.T) {
	wantLine(t, verificationPart(t, "Keep the coverage"), "- **Cost alone leaves nothing unproven.**", costAlone)
}

func TestVerificationR4AC3(t *testing.T) {
	wantLine(t, verificationPart(t, "Keep the coverage"), "- **An approved proof that runs", approvedProof)
}

func TestVerificationR5AC4(t *testing.T) {
	dir := reviewRound(t)
	run := roleLine(t, dir, "spec", "Per item", "7. **Run every proof once")
	cost := " In the closing text say how long the proofs of the plan take together, without the wait for a lock, and which of them start the same thing, such as the same service or build. Each time is measured, estimated or unknown, and never zero for want of a measure: a run that stops early on today's code measures nothing. One line is enough when all are short, and no time refuses a plan."
	if !strings.HasSuffix(run, cost) {
		t.Errorf("the step that runs every proof does not end with the cost of the proofs: %s", run)
	}
	// The question after the approval is gone: it came too late.
	wantLine(t, reviewText(t, dir, "roles/spec.md"), "9. When the tasks are approved",
		"9. When the tasks are approved and the step `spec` is assigned to you, close it with a summary: decisions you took, questions left open. End your turn.")
}

// harnessDefinition compares the part "What a harness is" of a procedure with the
// definition, and names each piece that it does not find.
func harnessDefinition(part string) []string {
	lines := strings.Split(part, "\n")
	var missing []string
	for _, piece := range []struct{ name, line string }{
		{"the opening sentence", harnessOpening},
		{"what belongs to the assertion", harnessAssertion},
		{"spelled out", spelledOut},
		{"worked out", workedOut},
		{"the line on additions", harnessAdditions},
		{"the line on the risk", harnessRisk},
	} {
		if !slices.Contains(lines, piece.line) {
			missing = append(missing, piece.name)
		}
	}
	if !strings.Contains(part, "\n"+harnessTable+"\n") {
		missing = append(missing, "the table")
	}
	return missing
}

func TestVerificationR6AC1Text(t *testing.T) {
	part := verificationPart(t, "What a harness is")
	if missing := harnessDefinition(part); len(missing) != 0 {
		t.Fatalf("the definition of a harness lost: %s\n%s", strings.Join(missing, ", "), part)
	}
	// The same comparison sees a definition with one piece turned or taken out.
	for _, broken := range []struct{ name, old, new, reported string }{
		{"the headings swapped", "| A harness | None |", "| None | A harness |", "the table"},
		{"no line on the risk", harnessRisk + "\n", "", "the line on the risk"},
	} {
		changed := strings.Replace(part, broken.old, broken.new, 1)
		if changed == part {
			t.Fatalf("%s: the text did not change", broken.name)
		}
		if got := harnessDefinition(changed); !slices.Equal(got, []string{broken.reported}) {
			t.Errorf("%s: reported %q, want only %q", broken.name, got, broken.reported)
		}
	}
}

// proofsBullet is the bullet "the proofs" of the critical reading of the reviewer,
// with the path of the procedure that it names opened.
func proofsBullet(t *testing.T) string {
	t.Helper()
	dir := reviewRound(t)
	return opened(t, dir, roleLine(t, dir, "reviewer", "Critical reading of a specification (round 0, before its approval and before any code)", "   - **the proofs:**"))
}

func TestVerificationR2AC1Roles(t *testing.T) {
	dir := reviewRound(t)
	line := roleLine(t, dir, "implementer", "Maintenance items", "They have no specification")
	if got, want := opened(t, dir, line), maintenanceWriter; got != want {
		t.Errorf("the writer of a maintenance item:\ngot:  %s\nwant: %s", got, want)
	}
}

func TestVerificationR3AC5Roles(t *testing.T) {
	reviewClauses(t, proofsBullet(t),
		"An item with no new harness in its text or its sources owes no word about one, and that is no finding.")
}

func TestVerificationR4AC1Roles(t *testing.T) {
	dir := reviewRound(t)
	reviewClauses(t, opened(t, dir, roleLine(t, dir, "implementer", "Per item", "2. **For each task:**")),
		`Before you drop, join or make smaller a test or a harness, or look for a cheaper proof, read "Keep the coverage" of <procedure>, and name what it asks for in the record that closes the step.`)
	reviewClauses(t, opened(t, dir, roleLine(t, dir, "implementer", "Maintenance items", "They have no specification")),
		`and before you drop, join or make smaller a proof or a harness that exists. The record that closes the step then names what its "Keep the coverage" asks for.`)
}

func TestVerificationR5AC1(t *testing.T) {
	reviewClauses(t, proofsBullet(t),
		"Read a design, a task plan and the proposal for a maintenance item against <procedure>, in both directions: "+
			"a harness or a proof that the text adds or changes without need and, in the whole text, a criterion that lost its proof.",
		"The approved proofs that a revision keeps are not reported for their cost.")
}

func TestVerificationR5AC2(t *testing.T) {
	reviewClauses(t, proofsBullet(t),
		"Report one as not needed only with the cheaper proof and the failures that it shows as well.",
		"A harness that a source requires, or proposes with no answer yet, is not reported as not needed: "+
			"what you report there is a text that does not name the cheaper proof, or does not ask the question that it owes.")
}

func TestVerificationR5AC3(t *testing.T) {
	dir := reviewRound(t)
	stop := roleLine(t, dir, "implementer", "Per item", "4. **When the specification")
	if got, want := opened(t, dir, stop), stopBeforeHarness; got != want {
		t.Errorf("the stop:\ngot:  %s\nwant: %s", got, want)
	}
	reviewClauses(t, roleLine(t, dir, "implementer", "Per item", "7. Close the step:"),
		`When a harness that you built shows one of the five signs of "Before you build a harness" that its comparison did not name, the record says which.`)

	// The point stands in what the factory added, and in no borrowed step.
	const gap = "- **A harness gap can be a new harness.**"
	skill := reviewText(t, dir, "skills/maintain-verification-skill/SKILL.md")
	point := oneLine(t, procedurePart(t, skill, "In the factory"), gap)
	want := gap + " Step 5 fixes a gap. When the fix is a new harness, as <procedure>, \"What a harness is\", defines it, " +
		"and no proposal that a reviewer read names it, the implementer ends the step as blocked before it builds that part, as its role says."
	if got := opened(t, dir, point); got != want {
		t.Errorf("the point on a harness gap:\ngot:  %s\nwant: %s", got, want)
	}
	if n := strings.Count(skill, gap); n != 1 {
		t.Errorf("%d points on a harness gap in the skill, want the one of the factory", n)
	}
	reviewClauses(t, oneLine(t, reviewText(t, dir, "skills/README.md"), "| `maintain-verification-skill` |"),
		"A harness gap that needs a new harness stops the step first.")
}

func TestVerificationR5AC5(t *testing.T) {
	reviewClauses(t, proofsBullet(t),
		"On tasks, each task that the phase adds or changes ends in a thin outcome or gives what that text asks for instead: "+
			"otherwise say which is the first that can be observed, and propose an earlier one;")
}

func TestVerificationR6AC1Roles(t *testing.T) {
	dir := reviewRound(t)
	// Each role reaches the text at a step where it is used: opened fails on a path
	// that leads to another file, or to none.
	for _, at := range []struct{ role, heading, start string }{
		{"spec", "Per item", "5. **Design.**"},
		{"reviewer", "Critical reading of a specification (round 0, before its approval and before any code)", "   - **the proofs:**"},
		{"implementer", "Per item", "2. **For each task:**"},
	} {
		opened(t, dir, roleLine(t, dir, at.role, at.heading, at.start))
	}

	// The definition and the signs are written once.
	texts := intentFiles(t, dir)
	for _, once := range []string{
		"A **harness** is what is built so that a proof can run",
		"it is more code than the change that it proves",
		"it imitates more of an outside system than the criteria need",
		"it needs a test suite of its own",
		"it serves one criterion",
		"its proofs run longer than all the other proofs of the item",
	} {
		var found []string
		for name, text := range texts {
			for range strings.Count(text, once) {
				found = append(found, name)
			}
		}
		if !slices.Equal(found, []string{verificationSkill}) {
			t.Errorf("%q stands in %q, want once, in %s", once, found, verificationSkill)
		}
	}

	// What the skill that creates a verify skill already says agrees with the text.
	create := reviewText(t, dir, "skills/create-verification-skill/SKILL.md")
	reviewClauses(t, create, "Existing harnesses first", "- **Read before it is built.**")
}

func TestVerificationR6AC3(t *testing.T) {
	part := guidePart(t, "lessons.md", "## 12. Adopted, not yet judged by a round", "")
	row := oneLine(t, part, "| Tasks end in outcomes that can be observed,")
	cells := strings.Split(strings.Trim(row, "|"), "|")
	if len(cells) != 4 {
		t.Fatalf("%d cells in the row, want four: %s", len(cells), row)
	}
	reviewClauses(t, cells[0], "skills/verification-design/SKILL.md")
	reviewClauses(t, cells[1], "not from pstack: a decision of 2026-12-22")
	if got := strings.TrimSpace(cells[2]); !strings.HasPrefix(got, "none on the rules") {
		t.Errorf("evidence of ours: %q, want none on the rules", got)
	}
	reviewClauses(t, cells[3],
		"the harnesses proposed, left out and made smaller",
		"the time of the proofs of each item, from the durations that Walden records with the evidence and `walden evidence status <feature>` prints, "+
			"where a task without one and an item with no specification are unknown and not zero",
		"the defects found later in a criterion whose proof had been dropped or made smaller")
	reviewReject(t, strings.ToLower(row), "improves", "saves", "faster")
	reviewClauses(t, part, "One row does not come from pstack: its second column says so. "+
		"The row on how an item is proven, added later, does not either.")
}

func TestVerificationR6AC4(t *testing.T) {
	dir := reviewRound(t)
	risks := intentPart(t, reviewText(t, dir, "PLAN.md"), "Risks")

	// The first line of text below the entries of the list.
	var below string
	entries := 0
	for _, line := range strings.Split(risks, "\n") {
		if strings.HasPrefix(line, "- ") {
			entries++
		} else if entries > 0 && line != "" {
			below = line
			break
		}
	}
	if entries != len(riskEntries) {
		t.Errorf("%d entries above the line, want the %d of the list", entries, len(riskEntries))
	}
	want := `**What counts as a new system of verification:** a new verify skill, and every new harness as <procedure>, "What a harness is", defines it. ` +
		"A stand-in whose answers follow the rules of a service is one. A fixed answer or a barrier in a test is none."
	if got := opened(t, dir, below); got != want {
		t.Errorf("below the list:\ngot:  %s\nwant: %s", got, want)
	}
	procedurePart(t, reviewText(t, dir, verificationSkill), "What a harness is")

	orchestrator := reviewText(t, dir, "roles/orchestrator.md")
	reviewClauses(t, orchestrator, `PLAN.md, "Risks"`)
	reviewReject(t, orchestrator, "verification-design")
}
