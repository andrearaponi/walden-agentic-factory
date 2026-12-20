package cli

import (
	"bytes"
	"flag"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type helpSection struct {
	name string
	body string
}

func parseHelpSections(t *testing.T, path string) []helpSection {
	t.Helper()
	raw := readFile(t, path)
	var (
		sections []helpSection
		cur      *helpSection
		buf      strings.Builder
	)
	flush := func() {
		if cur != nil {
			cur.body = buf.String()
			sections = append(sections, *cur)
			buf.Reset()
		}
	}
	for _, line := range strings.SplitAfter(raw, "\n") {
		if line == "" {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "=== factory "); ok {
			if name, ok := strings.CutSuffix(rest, " --help ===\n"); ok {
				flush()
				cur = &helpSection{name: name}
				continue
			}
		}
		if cur == nil {
			t.Fatalf("%s: content before first section header: %q", path, line)
		}
		buf.WriteString(line)
	}
	flush()
	return sections
}

func runHelpArgs(t *testing.T, argv ...string) string {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main(Env{
		Args:   argv,
		Stdout: &out,
		Stderr: &errOut,
		Exe:    "/factory/bin/factory",
	})
	if code != 0 || errOut.Len() != 0 {
		t.Fatalf("factory %s: exit %d, stderr %q", strings.Join(argv, " "), code, errOut.String())
	}
	return out.String()
}

// filterGroupHelp strips lines generated for commands registered after 0.6.0
// (not present in known060), leaving every 0.6.0 line untouched.
func filterGroupHelp(out string, known060 map[string]bool) string {
	extra := map[string]bool{}
	for _, c := range commands {
		if name := commandName(c); !known060[name] {
			extra[fmt.Sprintf("  %-12s %s\n", name, c.Help)] = true
		}
	}
	if len(extra) == 0 {
		return out
	}
	var b strings.Builder
	for _, line := range strings.SplitAfter(out, "\n") {
		if line == "" || extra[line] {
			continue
		}
		b.WriteString(line)
	}
	return b.String()
}

// filterRoleHelp strips 2-line entries generated for commands registered after
// 0.6.0 (not present in known060), leaving every 0.6.0 entry untouched.
func filterRoleHelp(out string, known060 map[string]bool) string {
	hasExtra := false
	for _, c := range commands {
		if !known060[commandName(c)] {
			hasExtra = true
			break
		}
	}
	if !hasExtra {
		return out
	}
	isExtra := func(line string) bool {
		rest, ok := strings.CutPrefix(line, "factory ")
		if !ok {
			return false
		}
		matched := ""
		for _, c := range commands {
			name := commandName(c)
			if len(name) > len(matched) && (rest == name+"\n" || strings.HasPrefix(rest, name+" ")) {
				matched = name
			}
		}
		return matched != "" && !known060[matched]
	}
	lines := strings.SplitAfter(out, "\n")
	var b strings.Builder
	for i := 0; i < len(lines); i++ {
		if lines[i] == "" {
			continue
		}
		if isExtra(lines[i]) {
			if i+1 < len(lines) && strings.HasPrefix(lines[i+1], "  example: ") {
				i++
			}
			continue
		}
		b.WriteString(lines[i])
	}
	return b.String()
}

// The historical reference is unchanged. Only these specific descriptions
// differ: the transport, preview, verified stop and notification channels.
func coreHelp(baseline string) string {
	return strings.NewReplacer(
		"Notify the operator through Herdr, desktop notification, or bell.", "Notify the operator by desktop notification or terminal bell.",
		"Start every enabled agent of team.tsv in Herdr panes.", "Start each enabled agent of team.tsv in a Herdr Core terminal.",
		"print the Herdr commands without starting any agent", "preview terminal names, folder and arguments without starting agents",
		"print the Herdr command without starting the agent", "preview the terminal name, folder and arguments without starting the agent",
		"Close an agent's recorded pane and disable its row in team.tsv.", "Stop the verified terminal and disable the agent's row in team.tsv.",
		"close the pane even if the agent is working", "stop a verified worker even while it is working",
		"List every row of team.tsv with its recorded pane and live Herdr state.", "Show the registered addresses and live Core state of the team.",
	).Replace(baseline)
}

func check060Contract(t *testing.T) {
	t.Helper()
	dir := filepath.Join("testdata", "0.6.0")

	cmdSections := parseHelpSections(t, filepath.Join(dir, "command-help.txt"))
	if len(cmdSections) != 43 {
		t.Fatalf("0.6.0 command-help.txt has %d commands, want 43", len(cmdSections))
	}
	known060 := make(map[string]bool, len(cmdSections))
	for _, sec := range cmdSections {
		known060[sec.name] = true
		sec.body = coreHelp(sec.body)
		got := runHelpArgs(t, append(strings.Fields(sec.name), "--help")...)
		if got != sec.body {
			t.Errorf("factory %s --help differs from 0.6.0:\ngot:\n%s\nwant:\n%s", sec.name, got, sec.body)
		}
	}

	wantTop := coreHelp(readFile(t, filepath.Join(dir, "top-help.txt")))
	gotTop := filterGroupHelp(runHelpArgs(t, "--help"), known060)
	if gotTop != wantTop {
		t.Errorf("factory --help differs from 0.6.0:\ngot:\n%s\nwant:\n%s", gotTop, wantTop)
	}

	for _, sec := range parseHelpSections(t, filepath.Join(dir, "group-help.txt")) {
		sec.body = coreHelp(sec.body)
		got := filterGroupHelp(runHelpArgs(t, append(strings.Fields(sec.name), "--help")...), known060)
		if got != sec.body {
			t.Errorf("factory %s --help differs from 0.6.0:\ngot:\n%s\nwant:\n%s", sec.name, got, sec.body)
		}
	}

	for _, role := range roles {
		want := readFile(t, filepath.Join(dir, "help-"+role+".txt"))
		got := filterRoleHelp(runHelpArgs(t, "help", role), known060)
		if got != want {
			t.Errorf("factory help %s differs from 0.6.0:\ngot:\n%s\nwant:\n%s", role, got, want)
		}
	}
}

func TestCommandRegistration_060Contract(t *testing.T) {
	check060Contract(t)
}

func TestCommandRegistration_NewCommandIsolation(t *testing.T) {
	orig := append([]Command(nil), commands...)
	t.Cleanup(func() { commands = orig })

	// Register two commands in reverse alphabetical order without setting
	// Order or HelpOrder, as a new command file would.
	register(
		Command{
			Path:    []string{"zebra"},
			Usage:   "zebra [--factory <folder>]",
			Help:    "A sample assistant-only command.",
			Roles:   []string{assistant},
			Example: `factory zebra`,
			Run: command(func(c *Context) error {
				if err := c.caller("zebra"); err != nil {
					return err
				}
				fmt.Fprintln(c.Env.Stdout, "zebra ok")
				return nil
			}),
		},
		Command{
			Path:    []string{"alpha", "probe"},
			Usage:   "alpha probe [--flag <v>] [--factory <folder>]",
			Help:    "A sample command for everyone.",
			Roles:   []string{anyone},
			Example: `factory alpha probe --flag x`,
			Flags: func(fs *flag.FlagSet) {
				fs.String("flag", "", "sample flag")
			},
			Run: func(c *Context) error { return nil },
		},
	)

	// 1. factory --help lists alpha probe before zebra, both after wait.
	top := runHelpArgs(t, "--help")
	iWait := strings.Index(top, "  wait ")
	iAlpha := strings.Index(top, "  alpha probe ")
	iZebra := strings.Index(top, "  zebra ")
	if !(0 <= iWait && iWait < iAlpha && iAlpha < iZebra) {
		t.Fatalf("unexpected order in factory --help (wait=%d alpha=%d zebra=%d):\n%s", iWait, iAlpha, iZebra, top)
	}

	// 2. Group help works automatically for a new multi-word command.
	alphaGroup := runHelpArgs(t, "alpha", "--help")
	if !strings.Contains(alphaGroup, "alpha probe") {
		t.Fatalf("factory alpha --help missing alpha probe:\n%s", alphaGroup)
	}

	// 3. factory help <role> places new commands alphabetically before help,
	//    only for admitted roles. Use relative positions so adding other
	//    post-0.6.0 commands does not break this test.
	indexOf := func(names []string, target string) int {
		for i, name := range names {
			if name == target {
				return i
			}
		}
		return -1
	}
	f := newFixture(t)
	assistNames, _, _ := listed(t, f, assistant)
	iInit := indexOf(assistNames, "init")
	iAlphaA := indexOf(assistNames, "alpha probe")
	iZebraA := indexOf(assistNames, "zebra")
	iHelpA := indexOf(assistNames, "help")
	if !(0 <= iInit && iInit < iAlphaA && iAlphaA < iZebraA && iZebraA < iHelpA && iHelpA == len(assistNames)-1) {
		t.Fatalf("assistant order (init=%d alpha=%d zebra=%d help=%d len=%d): %v",
			iInit, iAlphaA, iZebraA, iHelpA, len(assistNames), assistNames)
	}
	revNames, _, _ := listed(t, f, reviewer)
	iAgentsList := indexOf(revNames, "agents list")
	iAlphaR := indexOf(revNames, "alpha probe")
	iHelpR := indexOf(revNames, "help")
	if !(0 <= iAgentsList && iAgentsList < iAlphaR && iAlphaR < iHelpR && iHelpR == len(revNames)-1) || contains(revNames, "zebra") {
		t.Fatalf("reviewer order (agents list=%d alpha=%d help=%d len=%d contains zebra=%v): %v",
			iAgentsList, iAlphaR, iHelpR, len(revNames), contains(revNames, "zebra"), revNames)
	}

	// 4. caller() enforces the command's declared Roles.
	f.ok(noPane, "zebra")
	f.refused(pImpl, []string{"zebra"}, "only the assistant runs it", "next: factory help implementer")

	// 5. Existing contract and R11 tests keep passing with new commands registered.
	check060Contract(t)
	TestCommands_R11_AC4_HelpWithExamples(t)
	TestCommands_R11_AC5_OnlyWhatTheRoleMayRun(t)
}

func TestCommandRegistration_Validation(t *testing.T) {
	orig := append([]Command(nil), commands...)
	t.Cleanup(func() { commands = orig })

	mustPanic := func(name string, cmd Command) {
		t.Helper()
		defer func() {
			if recover() == nil {
				t.Errorf("%s: expected register to panic", name)
			}
		}()
		register(cmd)
	}

	mustPanic("empty path", Command{Usage: "x", Help: "x"})
	mustPanic("empty path word", Command{Path: []string{"alpha", ""}, Usage: "x", Help: "x"})
	mustPanic("duplicate path", Command{Path: []string{"metrics"}, Usage: "metrics", Help: "dup"})
	mustPanic("unknown role", Command{Path: []string{"_badrole"}, Usage: "_badrole", Help: "x", Roles: []string{"operator"}, Example: "factory _badrole"})
	mustPanic("missing example", Command{Path: []string{"_noex"}, Usage: "_noex", Help: "x", Roles: []string{assistant}})
	mustPanic("unknown ByRole key", Command{
		Path: []string{"_badbyrole"}, Usage: "_badbyrole", Help: "x",
		Roles: []string{anyone}, Example: "factory _badbyrole",
		ByRole: map[string]RoleExample{"operator": {Usage: "_badbyrole", Call: "factory _badbyrole"}},
	})
	mustPanic("incomplete ByRole", Command{
		Path: []string{"_incbyrole"}, Usage: "_incbyrole", Help: "x",
		Roles: []string{anyone}, Example: "factory _incbyrole",
		ByRole: map[string]RoleExample{tester: {Usage: "_incbyrole"}},
	})
}
