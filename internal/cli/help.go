package cli

// factory help <role>: each command that the table of who may run what admits
// for the role, with its usage and one example.

import (
	"fmt"
	"strings"
)

// examples has one call of each command of the agents, in the order in which
// help lists them.
var examples = []struct{ name, call string }{
	{"item add", `factory item add A --title "The log" --kind feature --feature event-log --source "plan, row 1" ` +
		`--worktree walden-factory=wt/walden-factory/event-log`},
	{"assign", `factory assign A --to reviewer --step round0 --on design --commit 66fed9d`},
	{"done", `factory done A --step design --commit 66fed9d --text "The design, ready for round 0."`},
	{"blocked", `factory blocked A --reason "the proof of a criterion cannot run"`},
	{"paused", `factory paused A --commit 66fed9d --file handover.md`},
	{"note", `factory note A --section implementation --file note.md`},
	{"signal", `factory signal "a verify waited 20 minutes for the lock" --source "the log of A"`},
	{"review submit", `factory review submit A --file round.json`},
	{"finding leave", `factory finding leave A 0.2 --reason "accepted risk" --question 6`},
	{"ask", `factory ask --approval A design`},
	{"answer", `factory answer 3 --text "Yes." --by operator`},
	{"decide", `factory decide --item C --text "C waits for the next release"`},
	{"drop", `factory drop C --question 7`},
	{"hold", `factory hold --text "weekly usage limit"`},
	{"resume", `factory resume`},
	{"approve", `factory approve A design`},
	{"merge request", `factory merge request A`},
	{"merge done", `factory merge done A --repo walden-factory`},
	{"delivery merged", `factory delivery merged 0123abc --link https://example.test/pr/1`},
	{"inbox", `factory inbox`},
	{"wait", `factory wait --limit 3600`},
	{"show", `factory show A`},
	{"status", `factory status`},
	{"view", `factory view`},
	{"metrics", `factory metrics`},
	{"preflight", `factory preflight wt/app/feat-a --all`},
	{"validate-ci", `factory validate-ci wt/app/feat-a`},
	{"lock", `factory lock wf-suite -- tests/run.sh`},
	{"close", `factory close`},
	{"worktree main", `factory worktree main app /path/to/app`},
	{"worktree add", `factory worktree add app /path/to/app feat-a`},
	{"worktree integration", `factory worktree integration app /path/to/app`},
	{"worktree list", `factory worktree list`},
	{"notify", `factory notify "A: decision needed" "Choose option A or B"`},
	{"agents up", `factory agents up --dry-run`},
	{"agents add", `factory agents add implementer3 --like implementer`},
	{"agents remove", `factory agents remove implementer3`},
	{"agents list", `factory agents list`},
	{"agents kinds", `factory agents kinds --json`},
	{"init", `factory init ./my-round --name my-round --prefix r1`},
	{"help", `factory help reviewer`},
}

type entry struct{ usage, call string }

// ofRole replaces the usage and the example of a command for a role that uses
// it in one way only: a reviewer commits nothing, and a tester holds the step
// of the round.
var ofRole = map[string]map[string]entry{
	specRole: {
		"approve": {"approve <item> <phase> [--feature <feature>]", `factory approve A design`},
	},
	reviewer: {
		"paused": {"paused <item> (--text <handover> | --file <path>)",
			`factory paused A --text "Read to the third section; the fourth is next."`},
	},
	tester: {
		"done": {"done --step test [--text <text> | --file <path>]", `factory done --step test --text "3/0/1"`},
		"blocked": {"blocked --step test --reason <reason> [--text <text> | --file <path>]",
			`factory blocked --step test --reason "the build does not start"`},
		"paused": {"paused --step test (--text <handover> | --file <path>)",
			`factory paused --step test --text "Checks 1 to 3 pass; check 4 is next."`},
	},
}

var helpCommand = Command{
	Path:  []string{"help"},
	Usage: "help <" + strings.Join(roles, "|") + "> [--factory <folder>]",
	Help:  "List the commands that a role runs, each with an example.",
	Args:  [2]int{1, 1},
	Run: command(func(c *Context) error {
		role := c.arg(0)
		if !contains(roles, role) {
			return Wrong("no role %q: the roles are %s", role, strings.Join(roles, ", "))
		}
		for _, e := range examples {
			if !admits(e.name, role) {
				continue
			}
			shown := entry{usageOf(e.name), e.call}
			if own, found := ofRole[role][e.name]; found {
				shown = own
			}
			fmt.Fprintf(c.Env.Stdout, "factory %s\n  example: %s\n", shown.usage, shown.call)
		}
		return nil
	}),
}

// usageOf is the usage of a command of the table.
func usageOf(name string) string {
	for _, c := range commands {
		if strings.Join(c.Path, " ") == name {
			return strings.TrimSuffix(c.Usage, " [--factory <folder>]")
		}
	}
	return name
}
