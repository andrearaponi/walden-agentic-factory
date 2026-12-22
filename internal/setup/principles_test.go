package setup

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The names that the factory ships are written here and not read from the round, so that a
// text that is missing fails a test instead of dropping out of it.
var principleNames = []string{
	"architect",
	"principle-attack-the-premise",
	"principle-sequence-verifiable-units",
	"principle-separate-before-serializing-shared-state",
	"principle-subtract-before-you-add",
	"principle-make-operations-idempotent",
	"principle-laziness-protocol",
	"principle-fix-root-causes",
	"principle-test-behavior-not-implementation",
	"principle-prove-it-works",
	"principle-explain-the-number",
}

func principleText(t *testing.T, dir, name string) string {
	t.Helper()
	return reviewText(t, dir, filepath.Join("skills", name, "SKILL.md"))
}

func TestPrinciplesR3AC2(t *testing.T) {
	literals := map[string][]string{
		"architect":                                          {"no product code", "writes a finding"},
		"principle-attack-the-premise":                       {"The fix stays with its owner"},
		"principle-sequence-verifiable-units":                {"The dependencies in the plan stay"},
		"principle-separate-before-serializing-shared-state": {"The lock of an exclusive resource stays"},
		"principle-subtract-before-you-add":                  {"No approved criterion or test goes", "is still asked for", "writes a finding"},
		"principle-make-operations-idempotent":               {"each with its proof"},
		"principle-laziness-protocol":                        {"still meets every criterion"},
		"principle-fix-root-causes":                          {"writes findings"},
		"principle-test-behavior-not-implementation":         {"is not rewritten on this advice", "in a clone", "rewrites or deletes no test"},
		"principle-prove-it-works":                           {"repairs nothing and commits nothing", "writes no script"},
		"principle-explain-the-number":                       {"runs through the lock"},
	}
	if len(literals) != len(principleNames) {
		t.Fatalf("%d texts with literals, %d shipped", len(literals), len(principleNames))
	}
	dir := reviewRound(t)
	for _, name := range principleNames {
		t.Run(name, func(t *testing.T) {
			text := principleText(t, dir, name)
			section := reviewSection(t, text, "\n## In the factory\n", "")
			if strings.Contains(section, "\n## ") {
				t.Error("the section \"In the factory\" is not the last one")
			}
			reviewClauses(t, section, literals[name]...)
			// What the upstream texts asked that goes beyond the session and role of the reader.
			reviewReject(t, strings.ToLower(text), "arena", "subagent", "sub-agent", "delegate", "fan out", "/architect", "install", "commit it only when")
		})
	}
}

func TestPrinciplesR4AC1(t *testing.T) {
	dir := reviewRound(t)
	page := reviewText(t, dir, "skills/README.md")
	above, table, ok := strings.Cut(page, "\n| Skill | From | What was changed |\n")
	if !ok {
		t.Fatal("the page has no table of origin")
	}
	reviewClauses(t, above, "cursor/plugins", "41e4009", "MIT", "© 2026 Lauren Tan", "Each copy lost `disable-model-invocation` from its front matter")
	for _, name := range principleNames {
		var rows []string
		for _, line := range strings.Split(table, "\n") {
			if strings.HasPrefix(line, "| `"+name+"` |") {
				rows = append(rows, line)
			}
		}
		if len(rows) != 1 {
			t.Errorf("%s: %d rows of origin, want one", name, len(rows))
			continue
		}
		cells := strings.Split(strings.Trim(rows[0], "|"), "|")
		if len(cells) != 3 {
			t.Errorf("%s: %d cells, want three", name, len(cells))
			continue
		}
		if from := strings.TrimSpace(cells[1]); from != "`pstack/skills/"+name+"/SKILL.md`" {
			t.Errorf("%s: upstream path %q", name, from)
		}
		if strings.TrimSpace(cells[2]) == "" {
			t.Errorf("%s: the row does not say what was changed", name)
		}
	}
	shipped, err := filepath.Glob(filepath.Join(dir, "skills", "*", "SKILL.md"))
	if err != nil || len(shipped) < len(principleNames) {
		t.Fatalf("shipped texts %d, %v", len(shipped), err)
	}
	for _, path := range shipped {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "disable-model-invocation") {
			t.Errorf("%s keeps the line that the page says it lost", path)
		}
	}
}

// The round folder is read alone: every path here is inside it.
func TestPrinciplesR4AC2(t *testing.T) {
	dir := reviewRound(t)
	for _, name := range principleNames {
		if text := principleText(t, dir, name); !strings.HasPrefix(text, "---\nname: "+name+"\n") {
			t.Errorf("%s: the front matter does not give its name", name)
		}
	}
	page := reviewText(t, dir, "skills/README.md")
	for _, name := range principleNames {
		reviewClauses(t, page, "`pstack/skills/"+name+"/SKILL.md`")
	}
	licence := strings.Join(strings.Fields(reviewText(t, dir, "skills/LICENSE-pstack")), " ")
	reviewClauses(t, licence,
		"MIT License",
		"Copyright (c) 2026 Lauren Tan",
		"Permission is hereby granted, free of charge, to any person obtaining a copy of this software",
		"The above copyright notice and this permission notice shall be included in all copies or substantial portions of the Software.",
		"THE SOFTWARE IS PROVIDED \"AS IS\", WITHOUT WARRANTY OF ANY KIND",
		"OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.")
}

var workingRoles = []string{"orchestrator", "spec", "implementer", "reviewer", "tester"}

// The line of a role up to its first entry, around the folder of the round.
const (
	principleLeadHead = "**Principles.** When one of these decisions is in front of you, read that one text before you settle it, `"
	principleLeadTail = "/skills/<name>/SKILL.md`. PLAN.md, \"Rules for every agent\", says what a principle may not change and how its effect is recorded."
	principleSentence = " A principle named without the decision and the observation is no evidence; a missing record alone is no blocker and no major."
)

// The rule of the plan and the paragraph of the page, whole: a clause that is there does not
// stop a sentence next to it from saying the opposite.
const (
	principleRule = "- **Principles.** Your role names a few short texts, each with the decision it is for. " +
		"When a decision of yours matches, read that one text before you settle it. " +
		"When none matches, you owe nothing, and you may still read one that helps. " +
		"A principle is advice: this plan, your role, the approved specification and the rules of the repository win over it. " +
		"It drops no approved test or criterion, and a question for the operator stays a question: " +
		"advice to add nothing does not forbid a dependency that needs their consent. " +
		"When you applied one, write in the text that ends your step: the principle, the decision, the option you took, " +
		"whether the principle changed it or left it and why, and the smallest observation that supports it. " +
		"No separate report. " +
		"The orchestrator, which holds no step, writes it with `bin/factory note <item> --text \"<the record>\"`, " +
		"or with `bin/factory note --text \"<the record>\"` when it is about no single item. " +
		"When you applied none, write nothing about principles."
	principlePage = "A role names its principles on one line, `**Principles.**`. " +
		"Each entry is a name and its trigger, the decision that the text is for. " +
		"When a decision of yours matches a trigger, read that one text, `<round>/skills/<name>/SKILL.md`, before you settle it. " +
		"You need not read the others."
)

// A name is one kebab-case word in code. The path of the texts has slashes and is not one.
var (
	principleName = regexp.MustCompile("`([a-z][a-z0-9]*(?:-[a-z0-9]+)*)`")
	// Entries are all that follows the lead: a trigger has no full stop and no semicolon of its
	// own, so a sentence added anywhere after the lead breaks the form.
	principleEntry = "`[a-z][a-z0-9-]*` when [^.;`]+"
	principleForm  = regexp.MustCompile("^ " + principleEntry + "(?:; " + principleEntry + ")*\\.$")
)

type principle struct{ name, trigger string }

func principleLine(t *testing.T, dir, role string) string {
	t.Helper()
	var lines []string
	for _, line := range strings.Split(reviewText(t, dir, "roles/"+role+".md"), "\n") {
		if strings.HasPrefix(line, "**Principles.**") {
			lines = append(lines, line)
		}
	}
	if len(lines) != 1 {
		t.Fatalf("%s: %d lines of principles, want one", role, len(lines))
	}
	return lines[0]
}

func principleEntries(t *testing.T, dir, role string) []principle {
	t.Helper()
	line := principleLine(t, dir, role)
	at := principleName.FindAllStringSubmatchIndex(line, -1)
	if len(at) == 0 {
		t.Fatalf("%s: no principle", role)
	}
	var entries []principle
	for i, m := range at {
		end := len(line)
		if i+1 < len(at) {
			end = at[i+1][0]
		}
		entries = append(entries, principle{name: line[m[2]:m[3]], trigger: strings.TrimRight(line[m[1]:end], "; .")})
	}
	return entries
}

func principleNamesOf(entries []principle) []string {
	var names []string
	for _, e := range entries {
		names = append(names, e.name)
	}
	slices.Sort(names)
	return names
}

func planRule(t *testing.T, dir string) string {
	t.Helper()
	section := reviewSection(t, reviewText(t, dir, "PLAN.md"), "\n## Rules for every agent\n", "\n## ")
	var rules []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "- **Principles.**") {
			rules = append(rules, line)
		}
	}
	if len(rules) != 1 {
		t.Fatalf("%d rules on principles in the plan, want one", len(rules))
	}
	return rules[0]
}

func TestPrinciplesR1AC1(t *testing.T) {
	dir := reviewRound(t)
	for _, role := range workingRoles {
		entries := principleEntries(t, dir, role)
		for _, e := range entries {
			words := strings.Fields(e.trigger)
			if len(words) < 4 || words[0] != "when" {
				t.Errorf("%s: %s has no trigger: %q", role, e.name, e.trigger)
			}
			if !slices.Contains(principleNames, e.name) {
				t.Errorf("%s: %s is not shipped", role, e.name)
			}
		}
		if (role == "spec" || role == "reviewer") && !slices.Contains(principleNamesOf(entries), "architect") {
			t.Errorf("%s: architect is not an entry", role)
		}
	}
	reviewReject(t, reviewText(t, dir, "roles/monitor.md"), "**Principles.**")
}

func TestPrinciplesR1AC2(t *testing.T) {
	dir := reviewRound(t)
	code := regexp.MustCompile("`([^`]*)`")
	root, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range workingRoles {
		line := principleLine(t, dir, role)
		reviewClauses(t, line, "read that one text before you settle it")
		var paths []string
		for _, m := range code.FindAllStringSubmatch(line, -1) {
			if strings.Contains(m[1], "SKILL.md") || strings.Contains(m[1], "/skills/") {
				paths = append(paths, m[1])
			}
		}
		if len(paths) != 1 {
			t.Fatalf("%s: %d paths of texts, want one: %q", role, len(paths), paths)
		}
		folder, ok := strings.CutSuffix(paths[0], "/skills/<name>/SKILL.md")
		if !ok || strings.ContainsAny(folder, "<>{}") {
			t.Fatalf("%s: the path %q is not one text of the round", role, paths[0])
		}
		if got, err := os.Stat(folder); err != nil || !os.SameFile(got, root) {
			t.Fatalf("%s: the path %q is not inside the round", role, paths[0])
		}
		for _, e := range principleEntries(t, dir, role) {
			raw, err := os.ReadFile(strings.Replace(paths[0], "<name>", e.name, 1))
			if err != nil || len(raw) == 0 {
				t.Errorf("%s: %s cannot be read: %v", role, e.name, err)
				continue
			}
			if !strings.HasPrefix(string(raw), "---\nname: "+e.name+"\n") {
				t.Errorf("%s: the text of %s has another name", role, e.name)
			}
		}
	}
}

// Nothing outside the role lines and the plan rule tells an agent about principles, and neither
// of those orders the whole set or forbids reading a text that no trigger matches.
func TestPrinciplesR1AC3(t *testing.T) {
	dir := reviewRound(t)
	root, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	rule := planRule(t, dir)
	if rule != principleRule {
		t.Errorf("the rule of the plan is not the one of the design: %q", rule)
	}
	var page []string
	for _, line := range strings.Split(reviewText(t, dir, "skills/README.md"), "\n") {
		if strings.HasPrefix(line, "A role names its principles") {
			page = append(page, strings.ReplaceAll(line, dir, "<round>"))
		}
	}
	if len(page) != 1 || page[0] != principlePage {
		t.Errorf("the page does not say how a role names a principle: %q", page)
	}
	allowed := map[string]string{"PLAN.md": rule}
	for _, role := range workingRoles {
		line := principleLine(t, dir, role)
		allowed[filepath.Join("roles", role+".md")] = line
		rest, ok := strings.CutPrefix(line, principleLeadHead)
		if !ok {
			t.Errorf("%s: the line does not start with the lead: %q", role, line)
			continue
		}
		folder, rest, ok := strings.Cut(rest, principleLeadTail)
		if got, err := os.Stat(folder); !ok || err != nil || !os.SameFile(got, root) {
			t.Errorf("%s: the lead is not the one of the design: %q", role, line)
			continue
		}
		if role == "reviewer" {
			rest, ok = strings.CutPrefix(rest, principleSentence)
			if !ok {
				t.Errorf("%s: the sentence on evidence does not follow the lead", role)
				continue
			}
		}
		if !principleForm.MatchString(rest) {
			t.Errorf("%s: more than the entries follows the lead: %q", role, rest)
		}
	}
	named := regexp.MustCompile(`(?i)principle|\b(` + strings.Join(principleNames, "|") + `)\b`)
	found := 0
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if d.IsDir() && rel == "skills" {
			return fs.SkipDir
		}
		if d.IsDir() || filepath.Ext(path) != ".md" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			// The folder of the round carries the name of this test.
			if !named.MatchString(strings.ReplaceAll(line, dir, "<round>")) {
				continue
			}
			if line != allowed[rel] {
				t.Errorf("%s: speaks of a principle: %q", rel, line)
				continue
			}
			found++
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found != len(workingRoles)+1 {
		t.Errorf("%d lines on principles, want the five of the roles and the rule of the plan", found)
	}
}

func TestPrinciplesR2AC1(t *testing.T) {
	reviewClauses(t, planRule(t, reviewRound(t)),
		"When you applied one, write in the text that ends your step: the principle, the decision, the option you took, whether the principle changed it or left it and why, and the smallest observation that supports it.",
		"No separate report.")
}

func TestPrinciplesR2AC2(t *testing.T) {
	reviewClauses(t, planRule(t, reviewRound(t)),
		"When none matches, you owe nothing",
		"When you applied none, write nothing about principles.")
}

func TestPrinciplesR2AC3(t *testing.T) {
	dir := reviewRound(t)
	const evidence = "A principle named without the decision and the observation is no evidence; a missing record alone is no blocker and no major."
	reviewClauses(t, principleLine(t, dir, "reviewer"), evidence)
	for _, role := range workingRoles {
		if role != "reviewer" {
			reviewReject(t, principleLine(t, dir, role), "no evidence", "no blocker")
		}
	}
}

func TestPrinciplesR2AC4(t *testing.T) {
	reviewClauses(t, planRule(t, reviewRound(t)),
		"The orchestrator, which holds no step, writes it with `bin/factory note <item> --text \"<the record>\"`, or with `bin/factory note --text \"<the record>\"` when it is about no single item.")
}

func TestPrinciplesR3AC1(t *testing.T) {
	reviewClauses(t, planRule(t, reviewRound(t)),
		"A principle is advice: this plan, your role, the approved specification and the rules of the repository win over it.",
		"It drops no approved test or criterion",
		"a question for the operator stays a question: advice to add nothing does not forbid a dependency that needs their consent.")
}

func TestPrinciplesR5AC1(t *testing.T) {
	lessons := reviewText(t, repoRoot(t), "references/lessons.md")
	section := reviewSection(t, lessons, "\n## 12. Adopted, not yet judged by a round\n", "")
	section, _, _ = strings.Cut(section, "\n## ")
	reviewClauses(t, section, "2026-12-22")
	var rows []string
	for _, line := range strings.Split(section, "\n") {
		if strings.HasPrefix(line, "| Principles by role ") {
			rows = append(rows, line)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("%d rows for the principles, want one", len(rows))
	}
	cells := strings.Split(strings.Trim(rows[0], "|"), "|")
	if len(cells) != 4 {
		t.Fatalf("%d cells, want four: %q", len(cells), rows[0])
	}
	if evidence := strings.TrimSpace(cells[2]); evidence != "none" {
		t.Errorf("evidence of ours %q, want none", evidence)
	}
	reviewClauses(t, cells[3], "the recorded decisions that a principle changed", "those it left as they were", "the triggers that nothing met")
	reviewReject(t, strings.ToLower(rows[0]), "improves", "saves", "faster", "cheaper")
}

func TestPrinciplesR5AC2(t *testing.T) {
	guide := reviewSection(t, reviewText(t, repoRoot(t), "SKILL.md"), "\n## Borrowed skills\n", "\n## ")
	reviewClauses(t, guide, "](assets/factory/skills/README.md", "Principles by role")
	dir := reviewRound(t)
	section := reviewSection(t, reviewText(t, dir, "skills/README.md"), "\n## Principles by role\n", "")
	section, _, _ = strings.Cut(section, "\n## ")
	rows := map[string][]string{}
	for _, line := range strings.Split(section, "\n") {
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if !strings.HasPrefix(line, "|") || len(cells) != 2 {
			continue
		}
		role := strings.TrimSpace(cells[0])
		if !slices.Contains(workingRoles, role) {
			continue
		}
		if _, twice := rows[role]; twice {
			t.Errorf("%s: two rows", role)
		}
		var names []string
		for _, m := range principleName.FindAllStringSubmatch(cells[1], -1) {
			names = append(names, m[1])
		}
		slices.Sort(names)
		rows[role] = names
	}
	for _, role := range workingRoles {
		if want := principleNamesOf(principleEntries(t, dir, role)); !slices.Equal(rows[role], want) {
			t.Errorf("%s: the list has %v, the role %v", role, rows[role], want)
		}
	}
}
