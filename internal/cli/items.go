package cli

// The commands of the items and of their steps: item add, assign, done, blocked
// and paused.

import (
	"errors"
	"flag"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

const preparation = "preparation"

// featureForm is the shape of a Walden feature, so that one never reaches
// Walden or git as an option.
var featureForm = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

func init() {
	register(itemAddCommand, assignCommand, doneCommand, blockedCommand, pausedCommand)
}

var itemAddCommand = Command{
	Path: []string{"item", "add"},
	Usage: "item add <id> --title <title> --kind <kind> --source <source> --worktree <repo>=<path>... " +
		"[--feature <feature>] [--branch <branch>] [--base <ref>] [--scope <scope>] [--factory <folder>]",
	Help:  "Add a work item with its worktrees.",
	Args:  [2]int{1, 1},
	Roles: []string{orchestrator},
	Example: `factory item add A --title "The log" --kind feature --feature event-log --source "plan, row 1" ` +
		`--worktree walden-factory=wt/walden-factory/event-log`,
	Order: 50,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "title", "the title", "kind", "feature, revision, reproduce-first or maintenance",
			"feature", "the Walden feature", "source", "where the item comes from", "scope", "its scope",
			"branch", "the branch of the worktrees (default: the last folder of the first path)")
		fs.String("base", "origin/main", "what the branch starts from")
		fs.Var(&list{}, "worktree", "a worktree as <repo>=wt/<repo>/<name>; may be repeated")
	},
	Run: command(itemAdd),
}

func itemAdd(c *Context) error {
	for _, name := range []string{"title", "kind", "source", "worktree"} {
		if c.option(name) == "" {
			return Wrong("give --%s", name)
		}
	}
	feature := c.option("feature")
	if c.given("feature") && !featureForm.MatchString(feature) {
		return Wrong("--feature is a name of lower-case letters, digits and -, not %q", feature)
	}
	var places [][2]string
	for _, value := range c.repeated("worktree") {
		repo, place, found := strings.Cut(value, "=")
		if !found || !repoForm.MatchString(repo) {
			return Wrong("--worktree is <repo>=<path>, not %q", value)
		}
		places = append(places, [2]string{repo, place})
	}
	if err := c.caller("item add"); err != nil {
		return err
	}

	branch := c.option("branch")
	var (
		worktrees []any
		first     string // the path of the first worktree, which can name the board
	)
	for _, p := range places {
		repo, place := p[0], p[1]
		clean, err := c.placeOfWorktree(repo, place)
		if err != nil {
			return err
		}
		if first == "" {
			first = clean
		}
		if branch == "" {
			branch = path.Base(clean)
		}
		worktrees = append(worktrees, map[string]any{"repo": repo, "path": clean, "branch": branch, "base": c.option("base")})
	}

	_, state, err := c.state()
	if err != nil {
		return err
	}
	c.known(state, c.arg(0))
	if err := freeBoardPath(state, &board.Item{ID: c.arg(0), Feature: feature,
		Worktrees: []board.Worktree{{Path: first}}}); err != nil {
		return err
	}
	data := map[string]any{"title": c.option("title"), "kind": c.option("kind"), "source": c.option("source"),
		"worktrees": worktrees}
	if feature != "" {
		data["feature"] = feature
	}
	if text := c.option("scope"); text != "" {
		data["scope"] = text
	}
	_, err = c.write("item.added", c.arg(0), data, "")
	return err
}

// freeBoardPath refuses a new item whose board would have the path of another
// item's board: the views would then write neither. A dropped item keeps its
// board. The same id is for the check of the log to refuse.
func freeBoardPath(state *board.State, added *board.Item) error {
	wanted := view.BoardPath(added)
	for _, it := range state.Items {
		if it.ID != added.ID && view.SamePath(view.BoardPath(it), wanted) {
			return RefuseNext("factory show "+it.ID, "factory item add: item %s has the board %s: choose another id or feature",
				it.ID, view.BoardPath(it))
		}
	}
	return nil
}

// placeOfWorktree checks the path of a worktree of a new item: wt/<repo>/<name>,
// not a worktree of the factory itself, and a git worktree if it exists.
func (c *Context) placeOfWorktree(repo, place string) (string, error) {
	const next = "factory item add --help"
	clean := filepath.ToSlash(filepath.Clean(place))
	parts := strings.Split(clean, "/")
	if filepath.IsAbs(place) || len(parts) != 3 || parts[0] != "wt" || parts[1] != repo || parts[2] == ".." {
		return "", RefuseNext(next, "factory: a worktree of %s is wt/%s/<name> of the factory folder, not %q", repo, repo, place)
	}
	if strings.HasPrefix(parts[2], "_") {
		return "", RefuseNext(next, "factory: %s is a worktree of the factory, and no item works there", clean)
	}
	dir := c.folder(clean)
	_, err := os.Lstat(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return clean, nil
	case err != nil:
		return "", err
	case !isWorktree(dir):
		return "", RefuseNext(next, "factory: %s exists and is not the top folder of a git worktree", clean)
	}
	return clean, nil
}

// stepScope checks, before anything is read, that a call with no item names a
// step of the round.
func (c *Context) stepScope() error {
	if c.arg(0) == "" && !board.RoundStep(c.option("step")) {
		return Wrong("without an item, --step names a step of the round: %s", strings.Join(board.RoundStepNames(), " or "))
	}
	return nil
}

var assignCommand = Command{
	Path: []string{"assign"},
	Usage: "assign [<item>] --to <agent or role> --step <step> [--on <subject>] [--commit [<repo>=]<sha>]... " +
		"[--text <text> | --file <path>] [--factory <folder>]",
	Help:    "Give a step of an item, or of the round, to an agent.",
	Args:    [2]int{0, 1},
	Roles:   []string{orchestrator},
	Example: `factory assign A --to reviewer --step round0 --on design --commit 66fed9d`,
	Order:   60,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "to", "an agent, or a role that one agent has", "step", "the step",
			"on", "requirements, design, tasks or code")
		fs.Var(&list{}, "commit", "a commit of the scope, as [<repo>=]<sha>; may be repeated")
		textOptions(fs)
	},
	Run: command(assign),
}

func assign(c *Context) error {
	if err := c.stepScope(); err != nil {
		return err
	}
	step := c.option("step")
	switch {
	case step == "":
		return Wrong("give --step")
	case c.option("to") == "":
		return Wrong("give --to")
	}
	values, err := c.commitOptions()
	if err != nil {
		return err
	}
	text, _, err := c.text()
	if err != nil {
		return err
	}
	if err := c.caller("assign"); err != nil {
		return err
	}
	_, state, err := c.state()
	if err != nil {
		return err
	}
	s, err := c.scope(state, c.arg(0), step)
	if err != nil {
		return err
	}
	to, err := c.agent(c.option("to"))
	if err != nil {
		return err
	}
	if step != preparation {
		if err := c.worktreesMade(s); err != nil {
			return err
		}
	}
	commits, err := c.commits(s, values)
	if err != nil {
		return err
	}
	data := map[string]any{"to": to, "step": step}
	if on := c.option("on"); on != "" {
		data["on"] = on
	}
	if commits != nil {
		data["commits"] = commits
	}
	if _, err := c.write("item.assigned", s.id(), data, text); err != nil {
		return err
	}
	if to != c.actor.name {
		read := "factory show " + s.id()
		if s.item == nil {
			read = "factory show --step " + s.step
		}
		c.deliver(to, "factory: "+s.name()+" "+step+" is assigned to you by "+c.actor.name+". Read it with: "+read)
	}
	return nil
}

// agent is the agent that --to names: by its name, or by a role that only it
// has.
func (c *Context) agent(to string) (string, error) {
	team, err := c.team()
	if err != nil {
		return "", err
	}
	var ofRole, all []string
	for _, m := range team {
		if m.name == to {
			return to, nil
		}
		if m.role == to {
			ofRole = append(ofRole, m.name)
		}
		all = append(all, m.name+" ("+m.role+")")
	}
	if len(ofRole) == 1 {
		return ofRole[0], nil
	}
	return "", Refuse("factory: %q is not an agent, nor the role of one agent only. The agents are: %s", to, strings.Join(all, ", "))
}

// worktreesMade checks that every worktree of the scope is there.
func (c *Context) worktreesMade(s scope) error {
	all, err := c.worktrees(s)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		return Refuse("factory: the factory folder has no wt/<repo>/%s", integrationName)
	}
	for _, w := range all {
		if !isWorktree(w.dir) {
			return Refuse("factory: %s is not the top folder of a git worktree: make it first", w.path)
		}
	}
	return nil
}

// held checks that the caller holds the scope of a call of done, blocked or
// paused, and the step it names, and returns the step.
func (c *Context) held(command string) (scope, string, error) {
	if err := c.caller(command); err != nil {
		return scope{}, "", err
	}
	_, state, err := c.state()
	if err != nil {
		return scope{}, "", err
	}
	named := c.option("step")
	s, err := c.scope(state, c.arg(0), named)
	if err != nil {
		return scope{}, "", err
	}
	track := s.track(state)
	if track == nil || track.Step == nil || track.Step.Holder != c.actor.name {
		return scope{}, "", Refuse("factory %s: %s does not hold an open step of %s", command, c.actor.name, s.name())
	}
	step := track.Step.Step
	if command == "done" && board.ReviewStep(step) {
		refused := Refuse("factory done: %s is a review step: it closes with factory review submit", step)
		if c.actor.role == reviewer {
			refused = RefuseNext("factory review submit", "%v", refused)
		}
		return scope{}, "", refused
	}
	if named != "" && named != step {
		return scope{}, "", Refuse("factory %s: the step you hold of %s is %s, not %s", command, s.name(), step, named)
	}
	return s, step, nil
}

var doneCommand = Command{
	Path:    []string{"done"},
	Usage:   "done [<item>] --step <step> [--commit [<repo>=]<sha>]... [--text <text> | --file <path>] [--factory <folder>]",
	Help:    "Close the step that you hold.",
	Args:    [2]int{0, 1},
	Roles:   []string{holder},
	Example: `factory done A --step design --commit 66fed9d --text "The design, ready for round 0."`,
	ByRole: map[string]RoleExample{
		tester: {Usage: "done --step test [--text <text> | --file <path>]", Call: `factory done --step test --text "3/0/1"`},
	},
	Order: 70,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "step", "the step that you hold")
		fs.Var(&list{}, "commit", "a commit of the scope, as [<repo>=]<sha>; may be repeated")
		textOptions(fs)
	},
	Run: command(func(c *Context) error {
		if err := c.stepScope(); err != nil {
			return err
		}
		if c.option("step") == "" {
			return Wrong("give --step")
		}
		values, err := c.commitOptions()
		if err != nil {
			return err
		}
		text, _, err := c.text()
		if err != nil {
			return err
		}
		s, step, err := c.held("done")
		if err != nil {
			return err
		}
		commits, err := c.commits(s, values)
		if err != nil {
			return err
		}
		data := map[string]any{"step": step}
		if commits != nil {
			data["commits"] = commits
		}
		_, err = c.write("step.done", s.id(), data, text)
		return err
	}),
}

var blockedCommand = Command{
	Path:    []string{"blocked"},
	Usage:   "blocked [<item>] --reason <reason> [--step <step>] [--text <text> | --file <path>] [--factory <folder>]",
	Help:    "Say why you cannot go on with the step that you hold.",
	Args:    [2]int{0, 1},
	Roles:   []string{holder},
	Example: `factory blocked A --reason "the proof of a criterion cannot run"`,
	ByRole: map[string]RoleExample{
		tester: {
			Usage: "blocked --step test --reason <reason> [--text <text> | --file <path>]",
			Call:  `factory blocked --step test --reason "the build does not start"`,
		},
	},
	Order: 80,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "step", "the step that you hold", "reason", "why, in a line")
		textOptions(fs)
	},
	Run: command(func(c *Context) error {
		if err := c.stepScope(); err != nil {
			return err
		}
		reason := c.option("reason")
		if reason == "" {
			return Wrong("give --reason")
		}
		text, _, err := c.text()
		if err != nil {
			return err
		}
		s, step, err := c.held("blocked")
		if err != nil {
			return err
		}
		_, err = c.write("step.blocked", s.id(), map[string]any{"step": step, "reason": reason}, text)
		return err
	}),
}

var pausedCommand = Command{
	Path:    []string{"paused"},
	Usage:   "paused [<item>] (--text <handover> | --file <path>) [--step <step>] [--commit [<repo>=]<sha>]... [--factory <folder>]",
	Help:    "Put the step that you hold on hold, with a handover.",
	Args:    [2]int{0, 1},
	Roles:   []string{holder},
	Example: `factory paused A --commit 66fed9d --file handover.md`,
	ByRole: map[string]RoleExample{
		reviewer: {
			Usage: "paused <item> (--text <handover> | --file <path>)",
			Call:  `factory paused A --text "Read to the third section; the fourth is next."`,
		},
		tester: {
			Usage: "paused --step test (--text <handover> | --file <path>)",
			Call:  `factory paused --step test --text "Checks 1 to 3 pass; check 4 is next."`,
		},
	},
	Order: 90,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "step", "the step that you hold")
		fs.Var(&list{}, "commit", "the commit to go on from, as [<repo>=]<sha> (default: the HEAD of each worktree)")
		textOptions(fs)
	},
	Run: command(func(c *Context) error {
		if err := c.stepScope(); err != nil {
			return err
		}
		values, err := c.commitOptions()
		if err != nil {
			return err
		}
		text, err := c.required()
		if err != nil {
			return err
		}
		s, step, err := c.held("paused")
		if err != nil {
			return err
		}
		commits, err := c.commits(s, values)
		if err == nil && commits == nil {
			commits, err = c.heads(s, step)
		}
		if err != nil {
			return err
		}
		data := map[string]any{"step": step}
		if commits != nil {
			data["commits"] = commits
		}
		_, err = c.write("step.paused", s.id(), data, text)
		return err
	}),
}
