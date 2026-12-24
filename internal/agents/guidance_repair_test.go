package agents

import (
	"os"
	"testing"
)

// unentered takes away the right to enter a folder and keeps that to list it,
// and skips where that does nothing. inside is a path below the folder.
func unentered(t *testing.T, dir, inside string) {
	t.Helper()
	if err := os.Chmod(dir, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := os.ReadDir(dir); err != nil {
		t.Fatalf("the folder is not listed: %v", err)
	}
	if _, err := os.Stat(inside); err == nil {
		t.Skip("this user enters every folder")
	}
}

// A copy of a skill that pi finds in a folder that is listed and cannot be
// entered is not read, so neither agents skill nor the preview says that there
// is no mark.
func TestPiUnenteredCopy(t *testing.T) {
	// fixture has the readable skill x, which is asked about, and the settings
	// of pi with these entries.
	fixture := func(t *testing.T, entries ...string) *skillFixture {
		f := newSkillFixture(t)
		f.good(t, "checkout/x", "x")
		f.piSettings(t, entries...)
		return f
	}
	link := func(t *testing.T, f *skillFixture, target, name string) {
		t.Helper()
		if err := os.MkdirAll(f.path(".pi/agent/skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(f.path(target), f.path(name)); err != nil {
			t.Fatal(err)
		}
	}

	// entered and shut give the answer about one copy before and after the
	// right to enter the folder at dir is taken away.
	enteredAndShut := func(t *testing.T, f *skillFixture, dir, inside, found string) {
		t.Helper()
		f.pi(t, "entered", "checkout/x", "x", "~/"+found)
		unentered(t, f.path(dir), f.path(inside))
		f.pi(t, "not entered", "checkout/x", "x", whyNoName)
	}
	for _, c := range []struct {
		label, copy, shut, found string
	}{
		{"the folder of the copy", ".pi/agent/skills/y", ".pi/agent/skills/y", ".pi/agent/skills/y"},
		{"the folder of the skills", ".pi/agent/skills/y", ".pi/agent/skills", ".pi/agent/skills/y"},
		{"the folder of the agents", ".agents/skills/y", ".agents/skills/y", ".agents/skills/y"},
		{"a link into a shut folder", "shut/y", "shut", ".pi/agent/skills/y"},
	} {
		for _, entry := range []string{"-skills/y", "-skills/y/SKILL.md"} {
			t.Run(c.label+" "+entry, func(t *testing.T) {
				f := fixture(t, entry)
				f.good(t, c.copy, "x")
				if c.copy != c.found {
					link(t, f, c.copy, c.found)
				}
				enteredAndShut(t, f, c.shut, c.copy+"/SKILL.md", c.found+"/SKILL.md")
			})
		}
	}

	t.Run("a SKILL.md that is a link into a shut folder", func(t *testing.T) {
		f := fixture(t, "-skills/y")
		f.good(t, "shut", "x")
		if err := os.MkdirAll(f.path(".pi/agent/skills/y"), 0o755); err != nil {
			t.Fatal(err)
		}
		link(t, f, "shut/SKILL.md", ".pi/agent/skills/y/SKILL.md")
		enteredAndShut(t, f, "shut", "shut/SKILL.md", ".pi/agent/skills/y/SKILL.md")
	})

	t.Run("a lone file", func(t *testing.T) {
		f := fixture(t, "-skills/y.md")
		f.put(t, ".pi/agent/skills/y.md", "---\nname: x\ndescription: does a thing\n---\n")
		enteredAndShut(t, f, ".pi/agent/skills", ".pi/agent/skills/y.md", ".pi/agent/skills/y.md")
	})

	// What a shut folder holds two levels down is not listed at all.
	for _, entry := range []string{
		"-skills/group/y", "-skills/group/y/SKILL.md", "-~/.pi/agent/skills/group/y", "!skills/group/y*",
	} {
		t.Run("a copy in a group folder "+entry, func(t *testing.T) {
			f := fixture(t, entry)
			f.good(t, ".pi/agent/skills/group/y", "x")
			enteredAndShut(t, f, ".pi/agent/skills", ".pi/agent/skills/group/y/SKILL.md", ".pi/agent/skills/group/y/SKILL.md")
		})
	}

	t.Run("an exclusion beside the group folder", func(t *testing.T) {
		f := fixture(t, "-skills/groups/y")
		f.good(t, ".pi/agent/skills/group/y", "x")
		unentered(t, f.path(".pi/agent/skills"), f.path(".pi/agent/skills/group/y/SKILL.md"))
		f.pi(t, "unmarked", "checkout/x", "x", "no mark")
	})

	t.Run("a package with a filter", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, "checkout/x", "x")
		f.good(t, "src/acme/skills/y", "x")
		f.put(t, ".pi/agent/settings.json", `{"packages":[{"source":"~/src/acme","skills":["!y"]}]}`)
		f.pi(t, "entered", "checkout/x", "x", whyInPackage)
		unentered(t, f.path("src/acme/skills/y"), f.path("src/acme/skills/y/SKILL.md"))
		f.pi(t, "not entered", "checkout/x", "x", whyInPackage)
	})

	t.Run("a readable copy that is off beside it", func(t *testing.T) {
		f := fixture(t, "-skills/z")
		f.good(t, ".pi/agent/skills/y", "other")
		f.good(t, ".pi/agent/skills/z", "x")
		unentered(t, f.path(".pi/agent/skills/y"), f.path(".pi/agent/skills/y/SKILL.md"))
		f.pi(t, "disabled", "checkout/x", "x", "~/.pi/agent/skills/z/SKILL.md")
	})

	t.Run("nothing is turned off", func(t *testing.T) {
		f := fixture(t)
		f.good(t, ".pi/agent/skills/y", "x")
		unentered(t, f.path(".pi/agent/skills/y"), f.path(".pi/agent/skills/y/SKILL.md"))
		f.pi(t, "unmarked", "checkout/x", "x", "no mark")
	})

	t.Run("a link to nothing", func(t *testing.T) {
		f := fixture(t, "-skills/y")
		link(t, f, "gone", ".pi/agent/skills/y")
		f.pi(t, "unmarked", "checkout/x", "x", "no mark")
	})
}
