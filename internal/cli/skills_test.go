package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// filesOf lists what is below a folder, with the content of each file.
func filesOf(t *testing.T, root string) string {
	t.Helper()
	var all []string
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		content := ""
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			content = string(raw)
		}
		all = append(all, p+" "+info.Mode().String()+" "+content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(all, "\n")
}

func TestSkillDiscoveryR3AC8Command(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	for rel, content := range map[string]string{
		".agents/skills/first/SKILL.md":  "---\nname: first\ndescription: d\n---\n",
		".agents/skills/second/SKILL.md": "---\nname: second\ndescription: d\ndisable-model-invocation: true\n---\n",
		".claude/settings.json":          `{"skillOverrides":{"first":"off"}}`,
	} {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	first := filepath.Join(home, ".agents", "skills", "first")
	second := filepath.Join(home, ".agents", "skills", "second", "SKILL.md")
	// No round stands at this folder, and no Core is there to answer.
	exe := filepath.Join(t.TempDir(), "bin", "factory")
	fake := herdrtest.NewCore("one")
	before := filesOf(t, home)

	code, stdout, stderr := runCLIAgents(exe, fake, "agents", "skill", first, second)
	want := strings.Join([]string{
		"first: ~/.agents/skills/first/SKILL.md",
		"  author: no mark",
		"  pi: no mark in ~/.pi/agent/settings.json",
		`  claude: "first" is off in ~/.claude/settings.json`,
		"second: ~/.agents/skills/second/SKILL.md",
		"  author: hidden by disable-model-invocation in the file",
		"  pi: no mark in ~/.pi/agent/settings.json",
		"  claude: no mark in ~/.claude/settings.json",
	}, "\n") + "\n"
	if code != 0 || stderr != "" || stdout != want {
		t.Errorf("two paths with marks: code=%d stderr=%q\ngot:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	missing := filepath.Join(home, "no-skill")
	code, stdout, stderr = runCLIAgents(exe, fake, "agents", "skill", first, missing)
	if code != 1 || stdout != "" || !strings.Contains(stderr, "no skill in ~/no-skill") {
		t.Errorf("a path with no skill: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	if after := filesOf(t, home); after != before {
		t.Errorf("the command wrote in the home:\n%s\n---\n%s", before, after)
	}
	if len(fake.Calls()) != 0 {
		t.Errorf("calls to Core: %+v", fake.Calls())
	}
}
