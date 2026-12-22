package agents

// Synthetic homes and skills only: no test starts pi or Claude Code, opens a
// connection or reads a personal folder. Expected lines are written here, and
// none comes from the reader under test. What pi loads is what was recorded
// from the loader of pi 1.11.0.

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

type skillFixture struct {
	*testFixture
	bin string
}

func newSkillFixture(t *testing.T) *skillFixture {
	t.Helper()
	fx := newTestFixture(t)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("HC_TERMINAL_ID", "")
	t.Setenv("HC_TERMINAL_SOCKET", "")
	t.Setenv(herdr.LaunchEnv, "")
	bin := t.TempDir()
	for _, name := range []string{"pi", "claude"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	return &skillFixture{testFixture: fx, bin: bin}
}

// put writes a file below the synthetic home and gives its path.
func (f *skillFixture) put(t *testing.T, rel, content string) string {
	t.Helper()
	p := filepath.Join(f.home, filepath.FromSlash(rel))
	mustWriteFile(t, p, content)
	return p
}

func (f *skillFixture) path(rel string) string {
	return filepath.Join(f.home, filepath.FromSlash(rel))
}

// skill writes rel/SKILL.md with the lines of its front matter.
func (f *skillFixture) skill(t *testing.T, rel string, front ...string) string {
	t.Helper()
	return f.put(t, rel+"/SKILL.md", "---\n"+strings.Join(front, "\n")+"\n---\n")
}

// good is a skill that pi loads.
func (f *skillFixture) good(t *testing.T, rel, name string) string {
	t.Helper()
	return f.skill(t, rel, "name: "+name, "description: does a thing")
}

var roleOptions = map[string]string{"pi": "--append-system-prompt", "claude": "--append-system-prompt-file"}

// row is a team of one agent, t-pi or t-cc.
func (f *skillFixture) row(t *testing.T, kind, skills, args string) string {
	t.Helper()
	name := map[string]string{"pi": "t-pi", "claude": "t-cc"}[kind]
	f.writeTeam(t, name+"\timplementer\t"+kind+"\t"+skills+"\t"+roleOptions[kind]+" {role_file}"+args+"\n")
	return name
}

// look gives the lines that the preview of one row prints after its command.
func (f *skillFixture) look(t *testing.T, kind, skills, args string) []string {
	t.Helper()
	name := f.row(t, kind, skills, args)
	var out bytes.Buffer
	if err := Up(context.Background(), f.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("agents up --dry-run for %s %q: %v", kind, skills, err)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) < 3 || !strings.HasPrefix(lines[0], "would start "+name+" in ") || lines[len(lines)-1] != "names: not checked (offline preview)" {
		t.Fatalf("preview:\n%s", out.String())
	}
	return lines[2 : len(lines)-1]
}

func wantLines(t *testing.T, label string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\ngot:\n%s\nwant:\n%s", label, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// reports are the lines of a preview that say something is wrong.
func reports(lines []string) (out []string) {
	for _, line := range lines {
		if strings.HasPrefix(line, "  ! ") {
			out = append(out, line)
		}
	}
	return out
}

func snapshot(t *testing.T, root string) string {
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

func TestSkillDiscoveryR3AC2(t *testing.T) {
	f := newSkillFixture(t)
	f.good(t, ".agents/skills/twin", "twin")
	f.good(t, ".claude/skills/twin", "twin")
	f.good(t, ".agents/skills/folder-name", "declared-name")
	f.good(t, "pack/a", "first")
	f.good(t, "pack/b", "second")
	f.skill(t, ".agents/skills/unnamed", "description: has no name")
	f.put(t, ".claude/commands/cmd.md", "---\ndescription: a command\n---\n")
	f.good(t, ".agents/skills/bell", "bad\aname")
	mustWriteFile(t, filepath.Join(f.dir, "roles", "implementer.md"), "# implementer\n")

	team := "t-pi\timplementer\tpi\ttwin, folder-name, " + f.path("pack") + ", unnamed, bell\t--append-system-prompt {role_file}\n" +
		"t-cc\timplementer\tclaude\ttwin, cmd\t--append-system-prompt-file {role_file}\n" +
		"t-all\timplementer\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-none\timplementer\tpi\tnone\t--append-system-prompt {role_file}\n"
	f.writeTeam(t, team)

	dir := f.dir
	role := filepath.Join(dir, "roles", "implementer.md")
	command := func(parts ...string) string { return formatQuotedCommand(parts) }
	piBlock := []string{
		"would start t-pi in " + ShellQuote(dir) + ":",
		command(filepath.Join(f.bin, "pi"), "--append-system-prompt", role, "--no-skills",
			"--skill", f.path(".agents/skills/twin"),
			"--skill", f.path(".agents/skills/folder-name"),
			"--skill", f.path("pack"),
			"--skill", f.path(".agents/skills/unnamed"),
			"--skill", f.path(".agents/skills/bell")),
		"  skill twin: twin, ~/.agents/skills/twin/SKILL.md",
		"  skill folder-name: declared-name, ~/.agents/skills/folder-name/SKILL.md",
		"  skill ~/pack: first, ~/pack/a/SKILL.md",
		"  skill ~/pack: second, ~/pack/b/SKILL.md",
		"  skill unnamed: unnamed, ~/.agents/skills/unnamed/SKILL.md",
		`  skill bell: "bad\aname", ~/.agents/skills/bell/SKILL.md`,
	}
	ccBlock := []string{
		"would start t-cc in " + ShellQuote(dir) + ":",
		command(filepath.Join(f.bin, "claude"), "--append-system-prompt-file", role,
			"--settings", filepath.Join(dir, "state", "settings", "t-cc.json")),
		"  skills searched in ~/.claude; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR",
		"  skill twin: twin, ~/.claude/skills/twin/SKILL.md",
		"  skill cmd: cmd, ~/.claude/commands/cmd.md",
	}
	allBlock := []string{
		"would start t-all in " + ShellQuote(dir) + ":",
		command(filepath.Join(f.bin, "pi"), "--append-system-prompt", role),
	}
	noneBlock := []string{
		"would start t-none in " + ShellQuote(dir) + ":",
		command(filepath.Join(f.bin, "pi"), "--append-system-prompt", role, "--no-skills"),
	}
	footer := []string{"names: not checked (offline preview)"}

	before := snapshot(t, dir)
	var out bytes.Buffer
	if err := Up(context.Background(), f.opts(&out, &bytes.Buffer{}), true); err != nil {
		t.Fatalf("up --dry-run: %v", err)
	}
	want := slices.Concat(piBlock, ccBlock, allBlock, noneBlock, footer)
	wantLines(t, "up --dry-run", strings.Split(strings.TrimRight(out.String(), "\n"), "\n"), want...)

	for name, block := range map[string][]string{"t-pi": piBlock, "t-cc": ccBlock} {
		out.Reset()
		if err := Add(context.Background(), f.opts(&out, &bytes.Buffer{}), name, "", true); err != nil {
			t.Fatalf("add %s --dry-run: %v", name, err)
		}
		wantLines(t, "add "+name+" --dry-run", strings.Split(strings.TrimRight(out.String(), "\n"), "\n"), slices.Concat(block, footer)...)
	}
	if after := snapshot(t, dir); after != before {
		t.Errorf("a preview changed the round folder:\n%s\n---\n%s", before, after)
	}
}

func TestSkillDiscoveryR3AC3(t *testing.T) {
	f := newSkillFixture(t)
	// What pi 1.11.0 loads from each path was recorded from its loader.
	if err := os.MkdirAll(f.path("c/empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.put(t, "c/onlymd/guide.md", "---\nname: x\n---\n")
	f.skill(t, ".agents/skills/nodesc", "name: nodesc")
	f.put(t, "c/nofront/SKILL.md", "text\n")
	f.put(t, "c/notes.txt", "x\n")
	f.skill(t, "c/shadow", "name: shadow")
	f.good(t, "c/shadow/good", "good")
	f.good(t, "c/repo/.agents/skills/a", "a")
	f.good(t, "c/mods/node_modules/x", "x")
	// pi takes a SKILL.md of that very name, also on a disk that ignores case.
	f.put(t, "c/small/one/skill.md", "---\nname: one\ndescription: d\n---\n")

	nothing := []struct{ entry, why string }{
		{f.path("c/empty"), "it has no skill that pi reaches"},
		{f.path("c/onlymd"), "~/c/onlymd/guide.md: it has no description"},
		{f.path("c/onlymd/guide.md"), "it has no description"},
		{"nodesc", "~/.agents/skills/nodesc/SKILL.md: it has no description"},
		{f.path(".agents/skills/nodesc/SKILL.md"), "it has no description"},
		{f.path("c/nofront"), "~/c/nofront/SKILL.md: it has no description"},
		{f.path("c/notes.txt"), "it is not a Markdown file"},
		{f.path("c/shadow"), "~/c/shadow/SKILL.md: it has no description"},
		{f.path("c/repo"), "it has no skill that pi reaches"},
		{f.path("c/mods"), "it has no skill that pi reaches"},
		{f.path("c/small"), "it has no skill that pi reaches"},
	}
	for _, c := range nothing {
		shownEntry := strings.Replace(c.entry, f.home+"/", "~/", 1)
		wantLines(t, c.entry, f.look(t, "pi", c.entry, ""),
			"  ! t-pi: pi would load no skill from "+shownEntry+": "+c.why)
	}

	f.put(t, "c/top/guide.md", "---\nname: guide\ndescription: d\n---\n")
	f.good(t, "c/two/one/deep", "deep")
	f.skill(t, "c/lines", "name: lines", "description: >", "  on the first line", "  and on the second")
	f.skill(t, "c/plainlines", "name: plainlines", "description: on the first line", "  and on the second")
	f.good(t, "c/a/shared", "shared")
	f.good(t, "c/b/shared", "shared")
	f.good(t, "c/pack/shared", "shared")
	f.good(t, "c/pack/two", "two")
	if err := os.Symlink(f.path("c/a/shared"), f.path("c/link")); err != nil {
		t.Fatal(err)
	}
	p := func(names ...string) string {
		var all []string
		for _, n := range names {
			all = append(all, f.path("c/"+n))
		}
		return strings.Join(all, ", ")
	}
	f.good(t, "c/below/good", "below")
	f.put(t, "c/below/sub/note.md", "---\nname: note\ndescription: d\n---\n")
	f.put(t, "c/mixed/skill.md", "---\nname: mixed\ndescription: d\n---\n")
	f.good(t, "c/mixed/two", "two")
	f.skill(t, "c/q1/s", `"name": one`, "description: d")
	f.skill(t, "c/q2/s", `"name": two`, "description: d")
	cases := []struct {
		label, entries string
		want           []string
	}{
		{"a Markdown file below the top", p("below"), []string{"  skill ~/c/below: below, ~/c/below/good/SKILL.md"}},
		{"skill.md in small letters is a lone file", p("mixed"), []string{
			"  skill ~/c/mixed: mixed, ~/c/mixed/skill.md",
			"  skill ~/c/mixed: two, ~/c/mixed/two/SKILL.md"}},
		{"names that are not read are not compared", p("q1/s", "q2/s"), []string{
			"  skill ~/c/q1/s: s, ~/c/q1/s/SKILL.md",
			"  ! t-pi: not checked: ~/c/q1/s/SKILL.md has a front matter that is not read here",
			"  skill ~/c/q2/s: s, ~/c/q2/s/SKILL.md",
			"  ! t-pi: not checked: ~/c/q2/s/SKILL.md has a front matter that is not read here"}},
		{"a Markdown file", p("top/guide.md"), []string{"  skill ~/c/top/guide.md: guide, ~/c/top/guide.md"}},
		{"the folder that has it at its top", p("top"), []string{"  skill ~/c/top: guide, ~/c/top/guide.md"}},
		{"a skill two levels below", p("two"), []string{"  skill ~/c/two: deep, ~/c/two/one/deep/SKILL.md"}},
		{"a description on several lines", p("lines"), []string{"  skill ~/c/lines: lines, ~/c/lines/SKILL.md"}},
		{"a plain description on several lines", p("plainlines"), []string{"  skill ~/c/plainlines: plainlines, ~/c/plainlines/SKILL.md"}},
		{"a then b", p("a/shared", "b/shared"), []string{
			"  skill ~/c/a/shared: shared, ~/c/a/shared/SKILL.md",
			"  ! t-pi: pi would drop ~/c/b/shared/SKILL.md of ~/c/b/shared: ~/c/a/shared/SKILL.md has the name shared first"}},
		{"b then a", p("b/shared", "a/shared"), []string{
			"  skill ~/c/b/shared: shared, ~/c/b/shared/SKILL.md",
			"  ! t-pi: pi would drop ~/c/a/shared/SKILL.md of ~/c/a/shared: ~/c/b/shared/SKILL.md has the name shared first"}},
		{"a then a folder", p("a/shared", "pack"), []string{
			"  skill ~/c/a/shared: shared, ~/c/a/shared/SKILL.md",
			"  ! t-pi: pi would drop ~/c/pack/shared/SKILL.md of ~/c/pack: ~/c/a/shared/SKILL.md has the name shared first",
			"  skill ~/c/pack: two, ~/c/pack/two/SKILL.md"}},
		{"the folder then a", p("pack", "a/shared"), []string{
			"  skill ~/c/pack: shared, ~/c/pack/shared/SKILL.md",
			"  skill ~/c/pack: two, ~/c/pack/two/SKILL.md",
			"  ! t-pi: pi would drop ~/c/a/shared/SKILL.md of ~/c/a/shared: ~/c/pack/shared/SKILL.md has the name shared first"}},
		{"a link to the same file", p("a/shared", "link"), []string{
			"  skill ~/c/a/shared: shared, ~/c/a/shared/SKILL.md",
			"  skill ~/c/link: shared, ~/c/link/SKILL.md"}},
	}
	for _, c := range cases {
		wantLines(t, c.label, f.look(t, "pi", c.entries, ""), c.want...)
	}
	if got := f.marks(t, f.path("c/small/one"))["skill"]; got != "one: ~/c/small/one/skill.md" {
		t.Errorf("agents skill on a skill.md in small letters: %q", got)
	}

	for _, c := range []struct {
		label, text string
		loads       bool
	}{
		{"a byte order mark", "\ufeff---\nname: x\ndescription: d\n---\n", true},
		{"lines that end in CR", "---\rname: x\rdescription: d\r---\r", true},
		{"a list at the top level", "---\nname: x\ndescription: d\nallowed-tools:\n- Read\n- Grep\n---\n", true},
		{"null", "---\nname: x\ndescription: null\n---\n", false},
		{"a comment in place of a value", "---\nname: x\ndescription: # to be written\n---\n", false},
		{"a block with nothing under it", "---\nname: x\ndescription: |\n---\n", false},
	} {
		f := newSkillFixture(t)
		f.put(t, ".agents/skills/x/SKILL.md", c.text)
		want := "  skill x: x, ~/.agents/skills/x/SKILL.md"
		if !c.loads {
			want = "  ! t-pi: pi would load no skill from x: ~/.agents/skills/x/SKILL.md: it has no description"
		}
		wantLines(t, c.label, f.look(t, "pi", "x", ""), want)
	}
}

// overrides writes the skillOverrides of a settings file.
func overrides(name, value string) string {
	raw, err := json.Marshal(map[string]any{"skillOverrides": map[string]string{name: value}, "env": map[string]string{}})
	if err != nil {
		panic(err)
	}
	return string(raw)
}

const marked = "disable-model-invocation"

func TestSkillDiscoveryR3AC4(t *testing.T) {
	const searched = "  skills searched in ~/.claude; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR"
	const skillLine = "  skill declared: declared, ~/.claude/skills/folder/SKILL.md"

	t.Run("off and user-invocable-only", func(t *testing.T) {
		for _, value := range []string{"off", "user-invocable-only", "name-only", ""} {
			for _, name := range []string{"declared", "folder"} {
				for _, where := range []string{"row", "user", "no file"} {
					f := newSkillFixture(t)
					f.good(t, ".claude/skills/folder", "declared")
					set := "{}"
					if value != "" {
						set = overrides(name, value)
					}
					args, file := "", ""
					switch where {
					case "row":
						own := f.put(t, "own.json", set)
						args, file = " --settings "+own, "~/own.json"
					case "user":
						f.put(t, ".claude/settings.json", set)
						file = "~/.claude/settings.json"
					case "no file":
						if value != "" {
							continue
						}
					}
					want := []string{searched, skillLine}
					if value == "off" || value == "user-invocable-only" {
						want = append(want, `  ! t-cc: declared is hidden from the agent: "`+name+`" is `+value+" in "+file)
					}
					wantLines(t, value+" "+name+" "+where, f.look(t, "claude", "declared", args), want...)
				}
			}
		}
	})

	t.Run("settings in the arguments", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, ".claude/skills/folder", "declared")
		wantLines(t, "inline", f.look(t, "claude", "declared", ` --settings '{"skillOverrides":{"declared":"off"}}'`),
			searched, skillLine,
			`  ! t-cc: declared is hidden from the agent: "declared" is off in the settings in the arguments of the row`)
	})

	t.Run("the row's own value wins", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, ".claude/skills/folder", "declared")
		own := f.path("own.json")
		f.put(t, "own.json", overrides("declared", "on"))
		f.put(t, ".claude/settings.json", overrides("declared", "off"))
		wantLines(t, "on in the row", f.look(t, "claude", "declared", " --settings "+own), searched, skillLine)
		f.put(t, "own.json", overrides("declared", "off"))
		f.put(t, ".claude/settings.json", overrides("declared", "on"))
		wantLines(t, "off in the row", f.look(t, "claude", "declared", " --settings "+own), searched, skillLine,
			`  ! t-cc: declared is hidden from the agent: "declared" is off in ~/own.json`)
	})

	t.Run("the mark of the author", func(t *testing.T) {
		f := newSkillFixture(t)
		f.skill(t, ".claude/skills/folder", "name: declared", "description: d", marked+": true")
		own := f.put(t, "own.json", overrides("declared", "on"))
		wantLines(t, "claude with an on", f.look(t, "claude", "declared", " --settings "+own), searched, skillLine,
			"  ! t-cc: declared is hidden from the agent: "+marked+" in ~/.claude/skills/folder/SKILL.md")
		wantLines(t, "pi", f.look(t, "pi", "folder", ""),
			"  skill folder: declared, ~/.claude/skills/folder/SKILL.md",
			"  ! t-pi: declared is hidden from the agent: "+marked+" in ~/.claude/skills/folder/SKILL.md")
	})

	t.Run("a value that is not one of the four", func(t *testing.T) {
		for _, value := range []string{`"hidden"`, "false", "1"} {
			f := newSkillFixture(t)
			f.good(t, ".claude/skills/folder", "declared")
			f.put(t, ".claude/settings.json", `{"skillOverrides":{"declared":`+value+`}}`)
			wantLines(t, value, f.look(t, "claude", "declared", ""), searched, skillLine,
				`  ! t-cc: not checked: ~/.claude/settings.json gives "declared" a value that is not read here`)
		}
	})

	t.Run("a settings file that cannot be read", func(t *testing.T) {
		for label, make := range map[string]func(*skillFixture){
			"broken": func(f *skillFixture) { f.put(t, ".claude/settings.json", "{") },
			"a list": func(f *skillFixture) { f.put(t, ".claude/settings.json", `{"skillOverrides":[]}`) },
			"a folder": func(f *skillFixture) {
				if err := os.MkdirAll(f.path(".claude/settings.json"), 0o755); err != nil {
					t.Fatal(err)
				}
			},
		} {
			f := newSkillFixture(t)
			f.good(t, ".claude/skills/folder", "declared")
			make(f)
			why := "is not the JSON that was expected"
			if label == "a folder" {
				why = "cannot be read"
			}
			wantLines(t, label, f.look(t, "claude", "declared", ""), searched,
				"  ! t-cc: not checked: ~/.claude/settings.json "+why, skillLine)
		}
	})

	t.Run("a name that discovery read in another way", func(t *testing.T) {
		for label, c := range map[string]struct{ text, entry, name, set string }{
			"after the bytes that discovery reads": {"---\ndescription: " + strings.Repeat("d", 2300) + "\nname: declared\n---\n", "folder", "declared", "declared"},
			"after a byte order mark":              {"\ufeff---\nname: declared\ndescription: d\n---\n", "folder", "declared", "declared"},
			"cut at a quote":                       {"---\nname: kit's\ndescription: d\n---\n", "kit", "kit's", "kit"},
		} {
			f := newSkillFixture(t)
			f.put(t, ".claude/skills/folder/SKILL.md", c.text)
			f.put(t, ".claude/settings.json", overrides(c.set, "off"))
			wantLines(t, label, f.look(t, "claude", c.entry, ""), searched,
				"  skill "+c.entry+": "+c.name+", ~/.claude/skills/folder/SKILL.md",
				"  ! t-cc: "+c.name+` is hidden from the agent: "`+c.set+`" is off in ~/.claude/settings.json`)
		}
	})

	t.Run("a command that declares a name", func(t *testing.T) {
		f := newSkillFixture(t)
		f.put(t, ".claude/commands/deploy.md", "---\nname: x\ndescription: d\n---\n")
		// The preview shows the name and the mark that `agents skill` gives for the file.
		for _, key := range []string{"x", "deploy"} {
			f.put(t, ".claude/settings.json", overrides(key, "off"))
			wantLines(t, key, f.look(t, "claude", "deploy", ""), searched,
				"  skill deploy: x, ~/.claude/commands/deploy.md",
				`  ! t-cc: x is hidden from the agent: "`+key+`" is off in ~/.claude/settings.json`)
			f.claude(t, key, ".claude/commands/deploy.md", `"`+key+`" is off in `+claudeSettingsFile)
		}
	})

	t.Run("front matter", func(t *testing.T) {
		unclearMark := "disable-model-invocation in a form that is not read here"
		unreadHead := "a front matter that is not read here"
		cases := []struct {
			label string
			front []string
			note  string // "" for no report
		}{
			{"false", []string{"name: s", "description: d", marked + ": false"}, ""},
			{"no key", []string{"name: s", "description: d"}, ""},
			{"a tag", []string{"name: s", "description: d", marked + ": !!bool true"}, unclearMark},
			{"a space before the colon", []string{"name: s", "description: d", marked + " : true"}, unreadHead},
			{"a key in quotes", []string{"name: s", "description: d", `"` + marked + `": true`}, unreadHead},
			{"braces", []string{"{name: s, description: d, " + marked + ": true}"}, unreadHead},
			{"indented", []string{"  name: s", "  description: d", "  " + marked + ": true"}, unreadHead},
			// Good skills with no mark, in forms that the small reader does not follow.
			{"a description in quotes as a key", []string{"name: s", `"description": d`}, unreadHead},
			{"a name in quotes as a key", []string{`"name": s`, "description: d"}, unreadHead},
		}
		for _, c := range cases {
			for _, kind := range []string{"pi", "claude"} {
				f := newSkillFixture(t)
				home := map[string]string{"pi": ".agents/skills/s", "claude": ".claude/skills/s"}[kind]
				f.skill(t, home, c.front...)
				name := map[string]string{"pi": "t-pi", "claude": "t-cc"}[kind]
				var want []string
				if kind == "claude" {
					want = append(want, searched)
				}
				want = append(want, "  skill s: s, ~/"+home+"/SKILL.md")
				if c.note != "" {
					note := "not checked: ~/" + home + "/SKILL.md has " + c.note
					want = append(want, "  ! "+name+": "+note)
				}
				wantLines(t, c.label+" "+kind, f.look(t, kind, "s", ""), want...)
			}
		}
	})
}

func TestSkillDiscoveryR3AC5(t *testing.T) {
	f := newSkillFixture(t)
	f.good(t, ".claude/skills/x", "x")
	wantLines(t, "no variable", f.look(t, "claude", "x", ""),
		"  skills searched in ~/.claude; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR",
		"  skill x: x, ~/.claude/skills/x/SKILL.md")

	f.good(t, "cfg/skills/x", "x")
	t.Setenv("CLAUDE_CONFIG_DIR", f.path("cfg"))
	wantLines(t, "with the variable", f.look(t, "claude", "x", ""),
		"  skills searched in ~/cfg",
		"  skill x: x, ~/cfg/skills/x/SKILL.md")

	t.Setenv("CLAUDE_CONFIG_DIR", "")
	f.good(t, ".agents/skills/x", "x")
	wantLines(t, "a pi row", f.look(t, "pi", "x", ""), "  skill x: x, ~/.agents/skills/x/SKILL.md")
}

func TestSkillDiscoveryR3AC6(t *testing.T) {
	f := newSkillFixture(t)
	f.good(t, ".claude/skills/folder-name", "declared-name")
	wantLines(t, "the name of the folder on pi", f.look(t, "pi", "folder-name", ""),
		"  skill folder-name: declared-name, ~/.claude/skills/folder-name/SKILL.md")
	wantLines(t, "the declared name on Claude Code", f.look(t, "claude", "declared-name", ""),
		"  skills searched in ~/.claude; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR",
		"  skill declared-name: declared-name, ~/.claude/skills/folder-name/SKILL.md")
}

// The lines of `agents skill`, one value for each of the four, for the first
// skill at a path.
func (f *skillFixture) marks(t *testing.T, path string) map[string]string {
	t.Helper()
	var out bytes.Buffer
	if err := SkillMarks(&out, []string{path}); err != nil {
		t.Fatalf("agents skill %s: %v", path, err)
	}
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("agents skill %s:\n%s", path, out.String())
	}
	got := map[string]string{"skill": lines[0]}
	for _, line := range lines[1:] {
		who, what, ok := strings.Cut(strings.TrimPrefix(line, "  "), ": ")
		if !ok {
			t.Fatalf("line %q", line)
		}
		got[who] = what
	}
	return got
}

const piFile = "~/.pi/agent/settings.json"

// piSettings writes the settings of pi with these entries of skills.
func (f *skillFixture) piSettings(t *testing.T, entries ...string) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"skills": entries})
	if err != nil {
		t.Fatal(err)
	}
	f.put(t, ".pi/agent/settings.json", string(raw))
}

// pi compares the line of the command and the reports of the preview of a pi row
// that gets the skill at rel. An off value is "off", or what names the file that
// is turned off; a value that starts with "has" is "not checked".
func (f *skillFixture) pi(t *testing.T, label, rel, name, want string) {
	t.Helper()
	command, preview := "no mark in "+piFile, []string(nil)
	switch {
	case want == "off":
		command = "turned off in " + piFile
		preview = []string{"  ! t-pi: " + name + " is turned off for pi in " + piFile + ", and this row loads it"}
	case strings.HasPrefix(want, "~"): // another path or copy of the skill
		command = want + " has this name and is turned off in " + piFile
		preview = []string{"  ! t-pi: " + command + ", and this row loads it"}
	case want != "no mark":
		command = "not checked, " + piFile + " " + want
		preview = []string{"  ! t-pi: not checked: " + piFile + " " + want}
	}
	if got := f.marks(t, f.path(rel))["pi"]; got != command {
		t.Errorf("%s, %s: command says %q, want %q", label, rel, got, command)
	}
	if got := reports(f.look(t, "pi", f.path(rel), "")); !slices.Equal(got, preview) {
		t.Errorf("%s, %s: preview says %q, want %q", label, rel, got, preview)
	}
}

const (
	whyPattern   = "has a pattern that is not read here"
	whyPackage   = "has a filter for a package that is not read here"
	whyInPackage = "has a filter for a package with this skill, that is not read here"
	whyNoName    = "turns off skills, and a front matter that would name one is not read here"
	whyValue     = "gives a skill a value that is not read here"
	whyJSON      = "is not the JSON that was expected"
	whyUnread    = "cannot be read"
)

func TestSkillDiscoveryR3AC8Pi(t *testing.T) {
	// The six skills of what was recorded from pi 1.11.0.
	six := []struct{ name, rel string }{
		{"one", ".pi/agent/skills/one"}, {"two", ".pi/agent/skills/two"}, {"three", ".agents/skills/three"},
		{"pa", "pack/pa"}, {"pb", "pack/pb"}, {"cc", ".claude/skills/cc"},
	}
	f := newSkillFixture(t)
	for _, s := range six {
		f.good(t, s.rel, s.name)
	}
	all := func(t *testing.T, label string, entries []string, want func(name string) string) {
		t.Helper()
		f.piSettings(t, append([]string{"~/pack", "~/.claude/skills"}, entries...)...)
		for _, s := range six {
			f.pi(t, label, s.rel, s.name, want(s.name))
		}
	}

	for _, c := range []struct {
		entries []string
		off     string
	}{
		{nil, ""}, {[]string{"-one"}, ""}, {[]string{"!*/*/pa"}, ""}, {[]string{"!~/*/skills/cc"}, ""},
		{[]string{"-skills/one"}, "one"}, {[]string{"-skills/one/SKILL.md"}, "one"},
		{[]string{"-./skills/one"}, "one"}, {[]string{"!skills/o*"}, "one"},
		{[]string{"!t*"}, "two three"}, {[]string{"!t*", "+skills/two", "-skills/two"}, "two three"},
		{[]string{"!t*", "+skills/two"}, "three"},
		{[]string{"-~/.agents/skills/three"}, "three"},
		{[]string{"!skills/*"}, "one two three"},
		{[]string{"!~/pack/p?"}, "pa pb"},
		{[]string{"!~/pack/pa"}, "pa"}, {[]string{"!~/*/pa"}, "pa"}, {[]string{"-~/pack/pa", "+~/pack/pa"}, "pa"},
		{[]string{"!~/.claude/skills/*"}, "cc"}, {[]string{"!cc"}, "cc"}, {[]string{"-~/.claude/skills/cc"}, "cc"},
	} {
		all(t, "recorded "+strings.Join(c.entries, " "), c.entries, func(name string) string {
			if slices.Contains(strings.Fields(c.off), name) {
				return "off"
			}
			return "no mark"
		})
	}
	for _, entry := range []string{"![!t]*", "![^t]*", "!!one", "!#one", "!**/one", "!{one,two}", "!@(one|two)", "pa*", "*/pa"} {
		all(t, "recorded, not read: "+entry, []string{entry}, func(string) string { return whyPattern })
	}
	all(t, "recorded pa* with +", []string{"pa*", "+~/pack/pb"}, func(name string) string {
		if name == "pb" {
			return "no mark"
		}
		return whyPattern
	})
	all(t, "recorded pa* with -", []string{"pa*", "-~/pack/pa"}, func(name string) string {
		if name == "pa" {
			return "off"
		}
		return whyPattern
	})

	const agents, claude = ".agents/skills/x", ".claude/skills/x"
	link := func(t *testing.T, f *skillFixture, from, to string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(f.path(to)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(f.path(from), f.path(to)); err != nil {
			t.Fatal(err)
		}
	}
	// As pi config writes them, and as its code reads them.
	for _, c := range []struct {
		label   string
		make    func(*testing.T, *skillFixture)
		entries []string
		want    map[string]string // for each file that is asked
	}{
		{"recorded: with a link", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x"); link(t, f, agents, claude) },
			[]string{"~/.claude/skills", "-../../.claude/skills/x/SKILL.md"},
			map[string]string{agents: "~/" + claude + "/SKILL.md", claude: "off"}},
		{"recorded: two copies", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x"); f.good(t, claude, "x") },
			[]string{"~/.claude/skills", "-../../.claude/skills/x/SKILL.md", "-skills/x/SKILL.md"},
			map[string]string{agents: "off", claude: "off"}},
		{"recorded: listed agents", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"~/.agents/skills", "-../../.agents/skills/x/SKILL.md"}, map[string]string{agents: "off"}},
		{"recorded: agents", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"-skills/x/SKILL.md"}, map[string]string{agents: "off"}},
		{"recorded: claude only", func(t *testing.T, f *skillFixture) { f.good(t, claude, "x") },
			[]string{"~/.claude/skills", "-../../.claude/skills/x/SKILL.md"}, map[string]string{claude: "off"}},
		{"recorded: the other base", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"~/.agents/skills", "-skills/x"}, map[string]string{agents: "no mark"}},
		{"read: ! and + of the other base", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"~/.agents/skills", "!x", "+skills/x"}, map[string]string{agents: "off"}},
		{"read: ! and +", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"!x", "+skills/x/SKILL.md"}, map[string]string{agents: "no mark"}},
		{"read: a file URL", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"-file:///x"}, map[string]string{agents: whyPattern}},
		{"read: an empty segment", func(t *testing.T, f *skillFixture) { f.good(t, agents, "x") },
			[]string{"!skills//x"}, map[string]string{agents: whyPattern}},
		{"a copy under another folder name", func(t *testing.T, f *skillFixture) {
			f.good(t, ".agents/skills/a", "shared")
			f.good(t, ".claude/skills/b", "shared")
		}, []string{"~/.claude/skills", "-../../.claude/skills/b/SKILL.md"},
			map[string]string{".agents/skills/a": "~/.claude/skills/b/SKILL.md", ".claude/skills/b": "off"}},
		{"a link to a skill with no name, under another folder name", func(t *testing.T, f *skillFixture) {
			f.skill(t, ".agents/skills/a", "description: d")
			link(t, f, ".agents/skills/a", ".claude/skills/b")
		}, []string{"~/.claude/skills", "-../../.claude/skills/b/SKILL.md"},
			map[string]string{".agents/skills/a": "~/.claude/skills/b/SKILL.md"}},
		{"read: found nowhere, the base of pi's folder", func(t *testing.T, f *skillFixture) { f.good(t, "checkout/x", "x") },
			[]string{"-../../checkout/x"}, map[string]string{"checkout/x": "off"}},
		{"read: found nowhere, the base of ~/.agents", func(t *testing.T, f *skillFixture) { f.good(t, "checkout/x", "x") },
			[]string{"-../checkout/x"}, map[string]string{"checkout/x": "off"}},
		{"read: a copy in a lone file below ~/.agents/skills", func(t *testing.T, f *skillFixture) {
			f.good(t, "checkout/a", "shared")
			f.put(t, ".agents/skills/sub/note.md", "---\nname: shared\ndescription: d\n---\n")
		}, []string{"-skills/sub/note.md"}, map[string]string{"checkout/a": "~/.agents/skills/sub/note.md"}},
		{"read: a lone file at the top of ~/.agents/skills is none", func(t *testing.T, f *skillFixture) {
			f.good(t, "checkout/a", "shared")
			f.put(t, ".agents/skills/top.md", "---\nname: shared\ndescription: d\n---\n")
		}, []string{"-skills/top.md"}, map[string]string{"checkout/a": "no mark"}},
		{"read: skill.md in small letters is no SKILL.md", func(t *testing.T, f *skillFixture) {
			f.good(t, "checkout/a", "shared")
			f.put(t, ".pi/agent/skills/sub/skill.md", "---\nname: shared\ndescription: d\n---\n")
		}, []string{"-skills/sub"}, map[string]string{"checkout/a": "no mark"}},
		{"a copy whose name is not read", func(t *testing.T, f *skillFixture) {
			f.good(t, "checkout/a", "shared")
			f.skill(t, ".claude/skills/b", `"name": shared`, "description: d")
		}, []string{"~/.claude/skills", "-../../.claude/skills/b/SKILL.md"},
			map[string]string{"checkout/a": whyNoName}},
	} {
		f := newSkillFixture(t)
		c.make(t, f)
		f.piSettings(t, c.entries...)
		for rel, want := range c.want {
			name := "x"
			if strings.HasSuffix(rel, "/b") || strings.HasSuffix(rel, "/a") {
				name = "shared"
				if strings.HasPrefix(c.label, "a link to") {
					name = "b"
				}
			}
			f.pi(t, c.label, rel, name, want)
		}
	}

	t.Run("a skill whose own name is not read", func(t *testing.T) {
		f := newSkillFixture(t)
		f.skill(t, "checkout/a", `"name": shared`, "description: d")
		f.good(t, ".claude/skills/b", "shared")
		f.piSettings(t, "~/.claude/skills", "-../../.claude/skills/b/SKILL.md")
		if got := f.marks(t, f.path("checkout/a"))["pi"]; got != "not checked, "+piFile+" "+whyNoName {
			t.Errorf("command says %q", got)
		}
		if got := reports(f.look(t, "pi", f.path("checkout/a"), "")); !slices.Contains(got, "  ! t-pi: not checked: "+piFile+" "+whyNoName) {
			t.Errorf("preview says %q", got)
		}
	})

	t.Run("one line for a row when the settings are not read", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, ".agents/skills/a", "a")
		f.good(t, ".agents/skills/b", "b")
		f.piSettings(t, "!**/zz")
		wantLines(t, "two skills", reports(f.look(t, "pi", "a, b", "")),
			"  ! t-pi: not checked: "+piFile+" "+whyPattern)
	})

	t.Run("the folder of pi's settings", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, agents, "x")
		// The copy has its own folder name, so the entry fits no path below ~/.agents.
		f.put(t, "other/settings.json", `{"skills":["-skills/copy"]}`)
		f.good(t, "other/skills/copy", "x")
		t.Setenv("PI_CODING_AGENT_DIR", f.path("other"))
		if got := f.marks(t, f.path(agents))["pi"]; got != "~/other/skills/copy/SKILL.md has this name and is turned off in ~/other/settings.json" {
			t.Errorf("command says %q", got)
		}
		want := []string{"  ! t-pi: ~/other/skills/copy/SKILL.md has this name and is turned off in ~/other/settings.json, and this row loads it"}
		if got := reports(f.look(t, "pi", f.path(agents), "")); !slices.Equal(got, want) {
			t.Errorf("preview says %q", got)
		}
	})

	// Packages, read in the code of pi 1.11.0 and not run on it.
	pack := func(t *testing.T, folder, inside string, manifest string) *skillFixture {
		t.Helper()
		f := newSkillFixture(t)
		f.good(t, folder+"/"+inside+"/review", "acme-review")
		f.good(t, "checkout/r2", "acme-review")
		f.good(t, ".agents/skills/other", "other")
		link(t, f, folder+"/"+inside+"/review", "linked")
		if manifest != "" {
			f.put(t, folder+"/package.json", manifest)
		}
		return f
	}
	listing := func(folders ...string) string {
		raw, err := json.Marshal(map[string]any{"name": "acme", "pi": map[string]any{"skills": folders}})
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	packages := func(t *testing.T, f *skillFixture, entry any) {
		t.Helper()
		raw, err := json.Marshal(map[string]any{"packages": []any{entry}})
		if err != nil {
			t.Fatal(err)
		}
		f.put(t, ".pi/agent/settings.json", string(raw))
	}
	name := func(rel string) string {
		if strings.HasSuffix(rel, "other") {
			return "other"
		}
		return "acme-review"
	}
	for _, place := range []struct{ folder, source string }{
		{"src/acme", "~/src/acme"},
		{".pi/agent/npm/node_modules/acme", "npm:acme"},
		{".pi/agent/npm/node_modules/acme", "npm:acme@1.2.0"},
	} {
		review := place.folder + "/skills/review"
		for _, manifest := range []string{"", listing("skills")} {
			f := pack(t, place.folder, "skills", manifest)
			for _, entry := range []any{place.source, map[string]any{"source": place.source},
				map[string]any{"source": place.source, "extensions": []string{}}} {
				packages(t, f, entry)
				for _, rel := range []string{review, "linked", "checkout/r2", ".agents/skills/other"} {
					f.pi(t, "no filter "+place.source, rel, name(rel), "no mark")
				}
			}
			for _, filter := range []map[string]any{{"skills": []string{"-skills/review/SKILL.md"}}, {"skills": []string{}}, {"autoload": false}} {
				filter["source"] = place.source
				packages(t, f, filter)
				for _, rel := range []string{review, "linked", "checkout/r2"} {
					f.pi(t, "a filter "+place.source, rel, name(rel), whyInPackage)
				}
				f.pi(t, "a filter "+place.source, ".agents/skills/other", "other", "no mark")
			}
		}
		for _, inside := range []string{".agents/skills", "node_modules/other/skills"} {
			f := pack(t, place.folder, inside, listing(inside))
			packages(t, f, map[string]any{"source": place.source, "skills": []string{"-" + inside + "/review/SKILL.md"}})
			f.pi(t, "listed in package.json "+inside, "checkout/r2", "acme-review", whyInPackage)
			f.pi(t, "listed in package.json "+inside, ".agents/skills/other", "other", "no mark")
		}
	}
	// With no pi.skills pi starts from skills/, so nothing at the top of the
	// package hides what is there.
	for _, manifest := range []string{"", `{"name":"acme"}`} {
		for label, lay := range map[string]func(*skillFixture){
			"a SKILL.md at the top": func(f *skillFixture) {
				f.good(t, "src/acme", "top")
				f.good(t, "src/acme/skills/review", "acme-review")
			},
			"a lone file in skills/": func(f *skillFixture) {
				f.put(t, "src/acme/skills/review.md", "---\nname: acme-review\ndescription: d\n---\n")
			},
		} {
			f := newSkillFixture(t)
			lay(f)
			f.good(t, "checkout/r2", "acme-review")
			if manifest != "" {
				f.put(t, "src/acme/package.json", manifest)
			}
			packages(t, f, map[string]any{"source": "~/src/acme", "skills": []string{"-skills/review/SKILL.md"}})
			f.pi(t, label, "checkout/r2", "acme-review", whyInPackage)
		}
	}
	// A skill below the folder of the package that no walk of it lists.
	f = pack(t, "src/acme", "skills", "")
	f.good(t, "src/acme/.drafts/x", "draft")
	packages(t, f, map[string]any{"source": "~/src/acme", "skills": []string{}})
	f.pi(t, "below the folder of a package", "src/acme/.drafts/x", "draft", whyInPackage)
	for label, c := range map[string]struct{ source, manifest string }{
		"not found":         {"~/nowhere", ""},
		"from git":          {"git:github.com/acme/repo", ""},
		"a broken manifest": {"~/src/acme", "{"},
		"a path with a *":   {"~/src/acme", listing("skills/*")},
	} {
		f := pack(t, "src/acme", "skills", c.manifest)
		packages(t, f, map[string]any{"source": c.source, "skills": []string{}})
		for _, rel := range []string{"checkout/r2", ".agents/skills/other"} {
			f.pi(t, label, rel, name(rel), whyPackage)
		}
	}

	t.Run("a skill folder that cannot be listed", func(t *testing.T) {
		for _, base := range []string{".pi/agent/skills", ".agents/skills"} {
			f := newSkillFixture(t)
			f.good(t, "checkout/x", "x")
			f.good(t, base+"/y", "x")
			f.piSettings(t, "-skills/y")
			unlisted(t, f.path(base+"/y"), 0o311)
			f.pi(t, "entered and not listed", "checkout/x", "x", "~/"+base+"/y/SKILL.md")
			unlisted(t, f.path(base+"/y"), 0)
			f.pi(t, "not entered", "checkout/x", "x", whyNoName)
		}
		for _, mode := range []os.FileMode{0o311, 0} {
			f := pack(t, "src/acme", "skills", "")
			packages(t, f, map[string]any{"source": "~/src/acme", "skills": []string{}})
			unlisted(t, f.path("src/acme/skills/review"), mode)
			f.pi(t, "in a filtered package, "+mode.String(), "checkout/r2", "acme-review", whyInPackage)
		}
	})

	t.Run("the settings file", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, agents, "x")
		f.pi(t, "no settings", agents, "x", "no mark")
		f.put(t, ".pi/agent/settings.json", "{")
		f.pi(t, "broken", agents, "x", whyJSON)
		f.put(t, ".pi/agent/settings.json", `{"skills":"x"}`)
		f.pi(t, "skills is no list", agents, "x", whyJSON)
		if err := os.Remove(f.path(".pi/agent/settings.json")); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(f.path(".pi/agent/settings.json"), 0o755); err != nil {
			t.Fatal(err)
		}
		f.pi(t, "a folder", agents, "x", whyUnread)
	})
}

const claudeSettingsFile = "~/.claude/settings.json"

func (f *skillFixture) claude(t *testing.T, label, rel, want string) {
	t.Helper()
	if got := f.marks(t, f.path(rel))["claude"]; got != want {
		t.Errorf("%s, %s: command says %q, want %q", label, rel, got, want)
	}
}

func TestSkillDiscoveryR3AC8Claude(t *testing.T) {
	noMark := "no mark in " + claudeSettingsFile
	for _, value := range []string{"off", "user-invocable-only", "name-only", "on"} {
		hides := value == "off" || value == "user-invocable-only"
		want := func(key string) string {
			if !hides {
				return noMark
			}
			return `"` + key + `" is ` + value + " in " + claudeSettingsFile
		}
		for _, key := range []string{"declared", "folder"} {
			f := newSkillFixture(t)
			f.good(t, ".claude/skills/folder", "declared")
			f.put(t, ".claude/settings.json", overrides(key, value))
			f.claude(t, value+" "+key, ".claude/skills/folder", want(key))
		}
		f := newSkillFixture(t)
		f.put(t, ".claude/commands/cmd.md", "---\ndescription: d\n---\n")
		f.put(t, ".claude/settings.json", overrides("cmd", value))
		f.claude(t, value+" command", ".claude/commands/cmd.md", want("cmd"))
	}

	t.Run("another copy, a link and a synced skill", func(t *testing.T) {
		for _, c := range []struct{ folder, key string }{{".claude/skills/b", "b"}, {".claude/skills/synced/org/y", "y"}} {
			for _, how := range []string{"copy", "link"} {
				f := newSkillFixture(t)
				f.good(t, ".agents/skills/a", "shared")
				if how == "copy" {
					f.good(t, c.folder, "shared")
				} else {
					if err := os.MkdirAll(filepath.Dir(f.path(c.folder)), 0o755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(f.path(".agents/skills/a"), f.path(c.folder)); err != nil {
						t.Fatal(err)
					}
				}
				f.put(t, ".claude/settings.json", overrides(c.key, "off"))
				f.claude(t, how, ".agents/skills/a", "~/"+c.folder+`/SKILL.md is the same skill or has its name, and "`+c.key+`" is off in `+claudeSettingsFile)
			}
		}
		// A link to a skill that declares no name has the name of its own folder.
		f := newSkillFixture(t)
		f.skill(t, ".agents/skills/a", "description: d")
		if err := os.MkdirAll(f.path(".claude/skills"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(f.path(".agents/skills/a"), f.path(".claude/skills/b")); err != nil {
			t.Fatal(err)
		}
		f.put(t, ".claude/settings.json", overrides("b", "off"))
		f.claude(t, "a link with no name", ".agents/skills/a", `~/.claude/skills/b/SKILL.md is the same skill or has its name, and "b" is off in `+claudeSettingsFile)

		f = newSkillFixture(t)
		f.good(t, "checkout/x", "x")
		f.put(t, ".claude/commands/deploy.md", "---\nname: x\ndescription: d\n---\n")
		f.put(t, ".claude/settings.json", overrides("deploy", "off"))
		f.claude(t, "a command", "checkout/x", `~/.claude/commands/deploy.md is the same skill or has its name, and "deploy" is off in `+claudeSettingsFile)

		f.put(t, ".claude/commands/ship.md", "Ship it.\n")
		if got := f.marks(t, f.path(".claude/commands/ship.md"))["skill"]; got != "ship: ~/.claude/commands/ship.md" {
			t.Errorf("the name of a command: %q", got)
		}
	})

	t.Run("a skill folder that cannot be listed", func(t *testing.T) {
		for _, folder := range []string{".claude/skills/y", ".claude/skills/synced/org/y"} {
			f := newSkillFixture(t)
			f.good(t, "checkout/x", "x")
			f.good(t, folder, "x")
			f.put(t, ".claude/settings.json", overrides("y", "off"))
			unlisted(t, f.path(folder), 0o311)
			f.claude(t, "entered and not listed", "checkout/x", "~/"+folder+`/SKILL.md is the same skill or has its name, and "y" is off in `+claudeSettingsFile)
			unlisted(t, f.path(folder), 0)
			f.claude(t, "not entered", "checkout/x", "not checked, "+claudeSettingsFile+" "+whyNoName)
		}
	})

	t.Run("the folder of Claude Code", func(t *testing.T) {
		f := newSkillFixture(t)
		f.good(t, "cfg/skills/x", "x")
		f.put(t, "cfg/settings.json", overrides("x", "off"))
		t.Setenv("CLAUDE_CONFIG_DIR", f.path("cfg"))
		f.claude(t, "CLAUDE_CONFIG_DIR", "cfg/skills/x", `"x" is off in ~/cfg/settings.json`)
		want := []string{`  ! t-cc: x is hidden from the agent: "x" is off in ~/cfg/settings.json`}
		if got := reports(f.look(t, "claude", "x", "")); !slices.Equal(got, want) {
			t.Errorf("preview says %q", got)
		}
	})

	t.Run("what is not read", func(t *testing.T) {
		notChecked := func(why string) string { return "not checked, " + claudeSettingsFile + " " + why }
		f := newSkillFixture(t)
		f.good(t, ".claude/skills/x", "x")
		f.claude(t, "no settings", ".claude/skills/x", noMark)
		f.put(t, ".claude/settings.json", `{"permissions":{"deny":["Skill(x)"]}}`)
		f.claude(t, "a permission rule", ".claude/skills/x", "not checked, "+claudeSettingsFile+" has a permission rule that denies skills")
		f.put(t, ".claude/settings.json", "{")
		f.claude(t, "broken", ".claude/skills/x", notChecked(whyJSON))
		f.put(t, ".claude/settings.json", `{"permissions":{"deny":"Skill"}}`)
		f.claude(t, "deny is no list", ".claude/skills/x", notChecked(whyJSON))
		for _, value := range []string{`"hidden"`, "false"} {
			f.put(t, ".claude/settings.json", `{"skillOverrides":{"x":`+value+`}}`)
			f.claude(t, value, ".claude/skills/x", notChecked(whyValue))
		}

		f.put(t, ".claude/settings.json", `{"permissions":{"deny":["Skill"]}}`)
		f.claude(t, "a rule with no name", ".claude/skills/x", "not checked, "+claudeSettingsFile+" has a permission rule that denies skills")
		f.good(t, ".agents/skills/z", "z")
		f.put(t, ".claude/settings.json", `{"skillOverrides":{"z":"hidden"}}`)
		f.claude(t, "a value for a skill of another folder", ".agents/skills/z", notChecked(whyValue))

		// A front matter that is not read hides a name, here or in a copy.
		f.good(t, ".claude/skills/b", "shared")
		f.good(t, "checkout/plain", "shared")
		f.skill(t, "checkout/a", `"name": shared`, "description: d")
		f.put(t, ".claude/settings.json", overrides("b", "off"))
		f.claude(t, "plain", "checkout/plain", `~/.claude/skills/b/SKILL.md is the same skill or has its name, and "b" is off in `+claudeSettingsFile)
		f.claude(t, "the asked name is not read", "checkout/a", notChecked(whyNoName))
		f.put(t, ".claude/settings.json", overrides("elsewhere", "off"))
		f.claude(t, "a name that no file here has can be its name", "checkout/a", notChecked(whyNoName))
		f.put(t, ".claude/settings.json", overrides("b", "off"))
		f.skill(t, ".claude/skills/b", `"name": shared`, "description: d")
		f.claude(t, "the name of the copy is not read", "checkout/plain", notChecked(whyNoName))
	})

	// What only the command shows: the preview is silent.
	silent := func(t *testing.T, label string, f *skillFixture, skills, args string) {
		t.Helper()
		if got := reports(f.look(t, "claude", skills, args)); len(got) != 0 {
			t.Errorf("%s: preview says %q", label, got)
		}
	}
	f := newSkillFixture(t)
	f.good(t, ".claude/skills/x", "x")
	own := f.put(t, "own.json", overrides("x", "on"))
	f.put(t, ".claude/settings.json", overrides("x", "off"))
	silent(t, "an on in the row", f, "x", " --settings "+own)
	f.claude(t, "an on in the row", ".claude/skills/x", `"x" is off in `+claudeSettingsFile)

	f = newSkillFixture(t)
	f.good(t, ".claude/skills/a", "shared")
	f.good(t, ".claude/skills/b", "shared")
	f.put(t, ".claude/settings.json", overrides("b", "off"))
	silent(t, "two copies", f, "shared", "")
	f.claude(t, "two copies", ".claude/skills/a", `~/.claude/skills/b/SKILL.md is the same skill or has its name, and "b" is off in `+claudeSettingsFile)
}

func TestSkillDiscoveryR3AC8Author(t *testing.T) {
	const hidden = "hidden by disable-model-invocation in the file"
	const unread = "not checked, the file has a front matter that is not read here"
	const unclear = "not checked, the file has disable-model-invocation in a form that is not read here"
	for _, c := range []struct {
		label  string
		front  []string
		author string
		note   string // the report of a preview, "" for none
	}{
		{"marked", []string{"name: s", "description: d", marked + ": true"}, hidden, "hidden"},
		{"a quoted value", []string{"name: s", "description: d", marked + `: "true"`}, hidden, "hidden"},
		{"a comment after the value", []string{"name: s", "description: d", marked + ": true # by the author"}, hidden, "hidden"},
		{"no mark", []string{"name: s", "description: d"}, "no mark", ""},
		{"a list at the top level", []string{"name: s", "description: d", "allowed-tools:", "- Read"}, "no mark", ""},
		{"false", []string{"name: s", "description: d", marked + ": false"}, "no mark", ""},
		{"a space before the colon", []string{"name: s", "description: d", marked + " : true"}, unread, "a front matter that is not read here"},
		{"a key in quotes", []string{"name: s", "description: d", `"` + marked + `": true`}, unread, "a front matter that is not read here"},
		{"a tag", []string{"name: s", "description: d", marked + ": !!bool true"}, unclear, marked + " in a form that is not read here"},
		{"braces", []string{"{name: s, description: d, " + marked + ": true}"}, unread, "a front matter that is not read here"},
		{"indented", []string{"  name: s", "  description: d", "  " + marked + ": true"}, unread, "a front matter that is not read here"},
	} {
		f := newSkillFixture(t)
		f.skill(t, ".agents/skills/s", c.front...)
		f.skill(t, ".claude/skills/s", c.front...)
		for _, rel := range []string{".agents/skills/s", ".claude/skills/s"} {
			if got := f.marks(t, f.path(rel))["author"]; got != c.author {
				t.Errorf("%s, %s: %q, want %q", c.label, rel, got, c.author)
			}
		}
		for kind, rel := range map[string]string{"pi": ".agents/skills/s", "claude": ".claude/skills/s"} {
			name := map[string]string{"pi": "t-pi", "claude": "t-cc"}[kind]
			file := "~/" + rel + "/SKILL.md"
			var want []string
			switch {
			case c.note == "hidden":
				want = []string{"  ! " + name + ": s is hidden from the agent: " + marked + " in " + file}
			case c.note != "":
				want = []string{"  ! " + name + ": not checked: " + file + " has " + c.note}
			}
			if got := reports(f.look(t, kind, "s", "")); !slices.Equal(got, want) {
				t.Errorf("%s, preview of a %s row: %q, want %q", c.label, kind, got, want)
			}
		}
	}
}

// closed takes away the right to read a file, and skips where that does nothing.
func closed(t *testing.T, file string) {
	t.Helper()
	if err := os.Chmod(file, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(file); err == nil {
		t.Skip("this user reads every file")
	}
}

// unlisted takes away the right to list a folder, with or without that to enter
// it, and skips where that does nothing.
func unlisted(t *testing.T, dir string, mode os.FileMode) {
	t.Helper()
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	if _, err := os.ReadDir(dir); err == nil {
		t.Skip("this user lists every folder")
	}
}

func TestSkillDiscoveryR3AC8Unreadable(t *testing.T) {
	f := newSkillFixture(t)
	closed(t, f.good(t, ".claude/skills/x", "x"))
	if got := f.marks(t, f.path(".claude/skills/x"))["author"]; got != "not checked, the file cannot be read" {
		t.Errorf("author: %q", got)
	}
	wantLines(t, "claude", reports(f.look(t, "claude", "x", "")),
		"  ! t-cc: not checked: ~/.claude/skills/x/SKILL.md cannot be read")
	closed(t, f.good(t, ".agents/skills/p", "p"))
	wantLines(t, "pi", f.look(t, "pi", "p", ""),
		"  ! t-pi: pi would load no skill from p: ~/.agents/skills/p/SKILL.md: it cannot be read")

	// A copy that cannot be read may have the name that is off.
	f = newSkillFixture(t)
	f.good(t, "checkout/x", "x")
	closed(t, f.good(t, ".claude/skills/y", "x"))
	f.put(t, ".claude/settings.json", overrides("y", "off"))
	f.claude(t, "a copy that cannot be read", "checkout/x", "not checked, "+claudeSettingsFile+" "+whyNoName)
	closed(t, f.good(t, ".agents/skills/y", "x"))
	f.piSettings(t, "-skills/y")
	f.pi(t, "a copy that cannot be read", "checkout/x", "x", whyNoName)
}

func TestSkillDiscoveryR3AC8Private(t *testing.T) {
	f := newSkillFixture(t)
	f.good(t, ".agents/skills/x", "x")
	f.good(t, ".claude/skills/x", "x")
	f.good(t, "src/acme/skills/review", "r")
	f.put(t, "src/acme/package.json", `{"name":"acme","CANARY-key":"CANARY-value","pi":{"skills":["CANARY-listed/*"]}}`)
	piText := `{"apiKey":"CANARY-token","skills":["!CANARY-pattern/**"],"packages":[` +
		`{"source":"~/src/acme?CANARY-source","skills":[]},{"source":"~/src/acme","skills":["!CANARY-filter"]}]}`
	claudeText := `{"env":{"KEY":"CANARY-env"},"permissions":{"deny":["Skill(CANARY-rule)"]},` +
		`"skillOverrides":{"x":"off","CANARY-other":"off"}}`
	var seen []string
	run := func() {
		var out bytes.Buffer
		if err := SkillMarks(&out, []string{f.path(".agents/skills/x"), f.path("src/acme/skills/review")}); err != nil {
			t.Fatal(err)
		}
		seen = append(seen, out.String())
		err := SkillMarks(&out, []string{f.path("no-skill")})
		if err == nil {
			t.Fatal("a path with no skill is accepted")
		}
		seen = append(seen, err.Error())
		for _, kind := range []string{"pi", "claude"} {
			seen = append(seen, strings.Join(f.look(t, kind, "x", ""), "\n"))
		}
	}
	f.put(t, ".pi/agent/settings.json", piText)
	f.put(t, ".claude/settings.json", claudeText)
	run()
	// Files that cannot be parsed, with the same words in them.
	f.put(t, ".pi/agent/settings.json", `{"apiKey":"CANARY-token",`)
	f.put(t, ".claude/settings.json", `{"env":"CANARY-env",`)
	run()
	f.put(t, ".claude/settings.json", `{"skillOverrides":{"x":"CANARY-setting"}}`)
	run()
	for _, text := range seen {
		if strings.Contains(text, "CANARY") {
			t.Errorf("a word of a settings file is shown:\n%s", text)
		}
	}
	if !strings.Contains(seen[0], "not checked") {
		t.Errorf("the run that reads the files says nothing:\n%s", seen[0])
	}
}
