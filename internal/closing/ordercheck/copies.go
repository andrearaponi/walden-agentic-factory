package ordercheck

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	lastStepFile = "internal/round/laststep.go"
	markFile     = "internal/closing/mark.go"
)

// edit replaces one piece of one source file of a copy.
type edit struct{ file, old, new string }

// mutant is a copy of the source with one error, the part that is made for it
// with the packages that hold that part, in the order in which they run, and the differences of which the part must report one. An error that can make
// an export send too much and can cost a success has both, and which one the
// workers find first depends on their turns.
type mutant struct {
	name  string
	part  part
	want  []string
	edits []edit
}

const (
	notAllowed = "which the list does not allow"
	lostRight  = "lost its success"
	refused    = "the choice of the last success, is refused"
)

var (
	sendsMore  = []string{notAllowed}
	losesRight = []string{lostRight}
	eitherWay  = []string{notAllowed, refused}
)

// part is a part of the check and the packages below ordertest that hold it.
type part struct {
	name     string
	packages []string
}

var (
	widens  = part{"TestLaunchSafetyOrderWidens", []string{"."}}
	narrows = part{"TestLaunchSafetyOrderNarrows", []string{"."}}
	events  = part{"TestLaunchSafetyOrderEvent", []string{"eventfull", "eventmixed"}}
)

// copyFiles is the four copies about the files of the starts and closes.
var copyFiles = []mutant{
	{name: "taken before check 4", part: events, want: losesRight, edits: []edit{{lastStepFile,
		"	// 3. Check 4, on what is there now.\n",
		"	if err := removeStateFiles(s.state, StartFilePrefix, s.ownName); err != nil {\n		return err\n	}\n"}}},
	{name: "no reading after they are taken", part: events, want: eitherWay, edits: []edit{{lastStepFile,
		"	active = ReadActiveChoice(s.folder.RealDir)\n	if active.State == ChoiceUnreadable {\n		return unreadableChoice(active)\n	}\n\n	// 7.",
		"	// 7."}}},
	{name: "the temporary file of a close left alone", part: widens, want: sendsMore, edits: []edit{{lastStepFile,
		"if err := removeStateFiles(s.state, ClosedTempPrefix, \"\"); err != nil {",
		"if err := error(nil); err != nil {"}}},
	{name: "the files of the starts left alone", part: widens, want: sendsMore, edits: []edit{{markFile,
		"if !strings.HasPrefix(entry.Name(), round.StartFilePrefix) {",
		"if true || !strings.HasPrefix(entry.Name(), round.StartFilePrefix) {"}}},
}

// copyChoice is the four copies about the choice.
var copyChoice = []mutant{
	{name: "no limit", part: events, want: sendsMore, edits: []edit{{lastStepFile,
		"stored.Limit = &limit\n",
		"_ = limit\n"}}},
	{name: "a choice taken out that was only found", part: events, want: eitherWay, edits: []edit{
		{lastStepFile, "if !s.stored || s.published {", "if s.published {"},
		{lastStepFile, " || active.Parts.Tentative.File != s.ownName {", " {"},
	}},
	{name: "the content from the first reading", part: events, want: eitherWay, edits: []edit{
		{lastStepFile, "	earlier   bool\n}", "	earlier   bool\n	first     *StoredParts\n}"},
		{lastStepFile,
			"		if active := ReadActiveChoice(s.folder.RealDir); active.State == ChoiceStored && active.Parts.holds(s.Choice) {",
			"		look := ReadActiveChoice(s.folder.RealDir)\n		if s.first == nil {\n			parts := look.Parts\n			s.first = &parts\n		}\n		if look.State == ChoiceStored && look.Parts.holds(s.Choice) {"},
		{lastStepFile, "stored := active.Parts\n", "stored := *s.first\n"},
	}},
	{name: "taken out by an ordinary store", part: narrows, want: sendsMore, edits: []edit{{lastStepFile,
		"	s.hook(PointTakeOut)\n	if err := os.Rename(s.ownPath(), filepath.Join(s.state, ChoiceDir, ChoiceFile)); err != nil {\n		if !s.ownThere() {\n			return nil\n		}\n",
		"	if !s.ownThere() {\n		return nil\n	}\n	s.hook(PointTakeOut)\n	if err := storeChoice(s.state, content, s.sync); err != nil {\n"}}},
}

// CopiesFiles and CopiesChoice hold the check to failing on each copy of the
// source with one of these errors. Each copy is built, runs the part that is made
// for it until its first difference, and is removed before the next one.
func CopiesFiles(t *testing.T) { t.Helper(); runCopies(t, copyFiles) }

func CopiesChoice(t *testing.T) { t.Helper(); runCopies(t, copyChoice) }

func runCopies(t *testing.T, mutants []mutant) {
	t.Helper()
	root, err := filepath.Abs(".")
	if err != nil {
		t.Fatal(err)
	}
	// The test of a package runs in its folder.
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		if filepath.Dir(root) == root {
			t.Fatal("no go.mod above the package")
		}
		root = filepath.Dir(root)
	}
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			copied := t.TempDir()
			// The test removes the copy itself too: one copy at a time.
			defer os.RemoveAll(copied)
			copySource(t, root, copied)
			for _, e := range m.edits {
				path := filepath.Join(copied, e.file)
				content, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if n := strings.Count(string(content), e.old); n != 1 {
					t.Fatalf("%s has the piece %q %d times", e.file, e.old, n)
				}
				if err := os.WriteFile(path, []byte(strings.Replace(string(content), e.old, e.new, 1)), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range m.part.packages {
				output, err := runPart(t, copied, name, m.part.name)
				if err == nil {
					continue
				}
				found := firstDifference(string(output))
				if !slices.ContainsFunc(m.want, func(want string) bool { return strings.Contains(found, want) }) {
					t.Fatalf("the copy failed without a difference of %q: %q\n%s", m.want, found, tail(output))
				}
				t.Logf("%s in %s reports: %s", m.part.name, name, found)
				return
			}
			t.Fatalf("the check passed on the copy, in every package of %s", m.part.name)
		})
	}
}

// runPart builds one package of the check from a copy and runs one part of it.
func runPart(t *testing.T, copied, name, part string) ([]byte, error) {
	t.Helper()
	folder := filepath.Join("internal", "closing", "ordertest", name)
	binary := filepath.Join(copied, "order.test")
	build := exec.Command("go", "test", "-c", "-o", binary, "./"+filepath.ToSlash(folder))
	build.Dir = copied
	build.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOPROXY=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the copy does not build: %v\n%s", err, output)
	}
	check := exec.Command(binary, "-test.v", "-test.run", "^"+part+"$", "-test.timeout", "400s")
	check.Dir = filepath.Join(copied, folder)
	return check.CombinedOutput()
}

// copySource copies what builds the order check.
func copySource(t *testing.T, root, to string) {
	t.Helper()
	// skill.go and SKILL.md are the package of the module's own folder.
	for _, name := range []string{"go.mod", "skill.go", "SKILL.md", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, name), func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if entry.IsDir() {
				if entry.Name() == "testdata" {
					return fs.SkipDir
				}
				return os.MkdirAll(filepath.Join(to, rel), 0o755)
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			return os.WriteFile(filepath.Join(to, rel), content, 0o644)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

// firstDifference returns the line of the output that names a difference, with
// the scene that shows it.
func firstDifference(output string) string {
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		for _, difference := range []string{notAllowed, lostRight, refused, "both ended without a success", "was not recorded", "could not take its choice out"} {
			if strings.Contains(line, difference) {
				found := strings.TrimSpace(line)
				if i+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i+1]), "in ") {
					found += " " + strings.TrimSpace(lines[i+1])
				}
				return found
			}
		}
	}
	return ""
}

func tail(output []byte) string {
	if len(output) > 3000 {
		output = output[len(output)-3000:]
	}
	return string(output)
}
