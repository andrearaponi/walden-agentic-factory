package cli

// The commands of the reviews: review submit and finding leave.

import (
	"encoding/json"
	"flag"
	"fmt"
	"sort"
	"strconv"
	"strings"

	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// reviewScope is the round step of a review or a finding with no item.
const reviewScope = "integration"

func init() {
	register(reviewSubmitCommand, findingLeaveCommand)
}

var reviewSubmitCommand = Command{
	Path:    []string{"review", "submit"},
	Usage:   "review submit [<item>] --file <round.json> [--factory <folder>]",
	Help:    "Record a review round: its findings and the findings that it closes.",
	Args:    [2]int{0, 1},
	Roles:   []string{reviewer},
	Example: `factory review submit A --file round.json`,
	Order:   120,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "file", "a JSON file with round, on, commits, findings and, optionally, delta, closes and text; or -")
	},
	Run: command(reviewSubmit),
}

func reviewSubmit(c *Context) error {
	if c.option("file") == "" {
		return Wrong("give the round with --file")
	}
	if err := c.caller("review submit"); err != nil {
		return err
	}
	_, state, err := c.state()
	if err != nil {
		return err
	}
	s, err := c.scope(state, c.arg(0), reviewScope)
	if err != nil {
		return err
	}
	// A second reviewer, or a wrong item id, must not close another reviewer's
	// step. With no open step there is no holder, and the check of the log answers.
	if track := s.track(state); track != nil && track.Step != nil && track.Step.Holder != c.actor.name {
		return Refuse("factory review submit: %s holds the open step of %s, not %s",
			track.Step.Holder, s.name(), c.actor.name)
	}
	data, text, err := c.decodeFile("review submit")
	if err != nil {
		return err
	}
	if err := c.roundShape(data); err != nil {
		return err
	}
	e, err := event("review.round", s.id(), data, text)
	if err != nil {
		return err
	}
	if err := c.judge("review submit", state, e); err != nil {
		return err
	}
	if err := c.roundCommits(s, data); err != nil {
		return err
	}
	// After the other checks, so that a round with two mistakes gets the
	// message that it always got.
	if err := c.roundRepeats(s, data); err != nil {
		return err
	}
	written, err := c.write("review.round", s.id(), data, text)
	if err != nil {
		return err
	}
	var round struct {
		Findings []struct{ ID, Severity, Title string }
	}
	if err := json.Unmarshal(written.Data, &round); err != nil {
		return err
	}
	for _, f := range round.Findings {
		fmt.Fprintf(c.Env.Stdout, "%s %s %s\n", f.ID, f.Severity, strings.ReplaceAll(f.Title, "\n", " "))
	}
	// The line that the board of the scope holds for this round.
	fmt.Fprintln(c.Env.Stdout, view.ClosingLine(written))
	return nil
}

// roundShape refuses what the checks of event-log cannot say as a reviewer
// needs it: the values that the binary sets, the owners that are not of the
// factory, and a commit that has not the shape of one.
func (c *Context) roundShape(data map[string]any) error {
	const command = "review submit"
	findings, _ := data["findings"].([]any)
	for i, element := range findings {
		one, _ := element.(map[string]any)
		if _, given := one["id"]; given {
			return c.misfit(command, "findings[%d].id: set by the binary", i)
		}
	}
	for _, name := range []string{"counts", "number"} {
		if _, given := data[name]; given {
			return c.misfit(command, "%s: set by the binary", name)
		}
	}
	team, err := c.team()
	if err != nil {
		return err
	}
	owners := map[string]bool{assistant: true, "operator": true}
	for _, m := range team {
		owners[m.name] = true
	}
	for i, element := range findings {
		one, isObject := element.(map[string]any)
		if owner, _ := one["owner"].(string); isObject && !owners[owner] {
			return c.misfit(command, "findings[%d].owner: %q is not an agent of the factory, assistant or operator", i, owner)
		}
	}
	commits, _ := data["commits"].(map[string]any)
	for _, repo := range keys(commits) {
		sha, _ := commits[repo].(string)
		if !shaForm.MatchString(sha) {
			return c.misfit(command, "commits.%s: not a commit of 7 to 40 hexadecimal digits", repo)
		}
		commits[repo] = strings.ToLower(sha)
	}
	return nil
}

// roundRepeats refuses a title that goes back to a finding that the item does
// not have. It is not a check of the log, which would refuse a log that exists:
// findings are never removed, so the state that was read is enough. A round of
// the integration has no item.
func (c *Context) roundRepeats(s scope, data map[string]any) error {
	if s.item == nil {
		return nil
	}
	have := map[string]bool{}
	for _, f := range s.item.Findings {
		have[f.ID] = true
	}
	findings, _ := data["findings"].([]any)
	for i, element := range findings {
		one, _ := element.(map[string]any)
		title, _ := one["title"].(string)
		relation, id, ok := roundpkg.GoesBack(title)
		if !ok || have[id] {
			continue
		}
		stands := "nothing"
		if id != "" {
			if runes := []rune(id); len(runes) > 40 {
				id = string(runes[:40]) + "…"
			}
			stands = strconv.Quote(id)
		}
		return Refuse("factory review submit: findings[%d].title: after %q stands %s, which is not the id of an earlier finding of %s",
			i, string(relation)+":", stands, s.name())
	}
	return nil
}

// roundCommits puts the full name of each commit of the round in the data.
func (c *Context) roundCommits(s scope, data map[string]any) error {
	all, err := c.worktrees(s)
	if err != nil {
		return err
	}
	commits, _ := data["commits"].(map[string]any)
	for _, repo := range keys(commits) {
		w, found := worktreeOf(all, repo)
		if !found {
			return Refuse("factory review submit: commits.%s: %s has no worktree in it: its repositories are %s",
				repo, s.name(), repositories(all))
		}
		sha, _ := commits[repo].(string)
		if commits[repo], err = c.commitOf(s, w, sha); err != nil {
			return err
		}
	}
	return nil
}

func keys(m map[string]any) []string {
	var names []string
	for name := range m {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

var findingLeaveCommand = Command{
	Path:    []string{"finding", "leave"},
	Usage:   "finding leave [<item>] <finding> --reason <reason> [--question <n>] [--factory <folder>]",
	Help:    "Leave a finding open on purpose, with the reason.",
	Args:    [2]int{1, 2},
	Roles:   []string{reviewer, orchestrator},
	Example: `factory finding leave A 0.2 --reason "accepted risk" --question 6`,
	Order:   130,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "reason", "why it is left", "question", "the number of the question that decided it")
	},
	Run: command(func(c *Context) error {
		id, finding := "", c.arg(0)
		if len(c.Args) == 2 {
			id, finding = c.arg(0), c.arg(1)
		}
		data := map[string]any{"finding": finding, "reason": c.option("reason")}
		if c.option("reason") == "" {
			return Wrong("give --reason")
		}
		if c.given("question") {
			n, err := positive("--question", c.option("question"))
			if err != nil {
				return err
			}
			data["question"] = n
		}
		if err := c.caller("finding leave"); err != nil {
			return err
		}
		_, state, err := c.state()
		if err != nil {
			return err
		}
		s, err := c.scope(state, id, reviewScope)
		if err != nil {
			return err
		}
		_, err = c.write("finding.left", s.id(), data, "")
		return err
	}),
}
