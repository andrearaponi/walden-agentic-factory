package agents

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	StartAttempts = 4
	RetryDelay    = 3 * time.Second
	StartTimeout  = 180 * time.Second
	DaemonTimeout = 30 * time.Second
)

// Options configures a `factory agents` operation.
type Options struct {
	Factory string
	Stdout  io.Writer
	Stderr  io.Writer

	// Optional seams (nil defaults to production implementations).
	Now         func() time.Time
	After       func(time.Duration) <-chan time.Time
	Herdr       herdr.Client
	StartDaemon func(ctx context.Context, factoryDir string) (stdout, why string)
}

func (o Options) stdout() io.Writer {
	if o.Stdout != nil {
		return o.Stdout
	}
	return io.Discard
}

func (o Options) stderr() io.Writer {
	if o.Stderr != nil {
		return o.Stderr
	}
	return io.Discard
}

func (o Options) client() herdr.Client {
	if o.Herdr != nil {
		return o.Herdr
	}
	return herdr.CLI{}
}

func (o Options) now() func() time.Time {
	if o.Now != nil {
		return o.Now
	}
	return time.Now
}

func (o Options) after() func(time.Duration) <-chan time.Time {
	if o.After != nil {
		return o.After
	}
	return time.After
}

func inHerdr() bool {
	return os.Getenv("HERDR_ENV") == "1"
}

func requireHerdr() error {
	if !inHerdr() {
		return errors.New("run this from a pane inside Herdr (HERDR_ENV is not 1)")
	}
	return nil
}

func tabLabel(absFactory string) string {
	f := &round.Folder{Dir: absFactory}
	if v := f.Setting("TAB_LABEL"); v != "" {
		return v
	}
	if v := f.Setting("ROUND"); v != "" {
		return v
	}
	return filepath.Base(absFactory)
}

func fullName(name string, known map[string]bool, prefix string) string {
	if known[name] || prefix == "" || strings.HasPrefix(name, prefix) {
		return name
	}
	return prefix + name
}

func liveAgents(ctx context.Context, client herdr.Client) (map[string]herdr.Agent, error) {
	list, err := client.Agents(ctx)
	if err != nil {
		if isHerdrNotFound(err) {
			return nil, errors.New("herdr is not installed or not in PATH")
		}
		return map[string]herdr.Agent{}, nil
	}
	out := make(map[string]herdr.Agent, len(list))
	for _, a := range list {
		if a.Name != "" {
			out[a.Name] = a
		}
	}
	return out, nil
}

func ours(name string, alive map[string]herdr.Agent, panes map[string]PaneRecord) (herdr.Agent, bool) {
	a, ok := alive[name]
	if !ok {
		return herdr.Agent{}, false
	}
	rec, hasPane := panes[name]
	if !hasPane || a.PaneID != rec.Pane {
		return herdr.Agent{}, false
	}
	return a, true
}

func foreign(name string, alive map[string]herdr.Agent, panes map[string]PaneRecord) (herdr.Agent, bool) {
	a, ok := alive[name]
	if !ok {
		return herdr.Agent{}, false
	}
	if _, isOurs := ours(name, alive, panes); isOurs {
		return herdr.Agent{}, false
	}
	return a, true
}

func nameTakenErr(names []string, alive map[string]herdr.Agent) error {
	parts := make([]string, len(names))
	for i, name := range names {
		pid := alive[name].PaneID
		if pid == "" {
			pid = "?"
		}
		parts[i] = fmt.Sprintf("%s in pane %s", name, pid)
	}
	return fmt.Errorf(
		"already used by other agents of this Herdr session: %s. Agent names are unique in a session, and this factory needs its own: choose another prefix (AGENT_PREFIX in factory.env, and the names in team.tsv).",
		strings.Join(parts, ", "),
	)
}

func formatQuotedCommand(cmd []string) string {
	quoted := make([]string, len(cmd))
	for i, part := range cmd {
		quoted[i] = ShellQuote(part)
	}
	return "  " + strings.Join(quoted, " ")
}

func startAgent(ctx context.Context, absFactory string, opts Options, client herdr.Client, row Row, pane string) error {
	_, extra, roleFile, hasRole, err := buildCommand(absFactory, row, pane, true)
	if err != nil {
		return err
	}
	afterFn := opts.after()
	var startErr error
	started := false
	for attempt := 0; attempt < StartAttempts; attempt++ {
		startErr = client.AgentStart(ctx, row.Name, row.Kind, pane, StartTimeout, extra)
		if startErr == nil {
			started = true
			break
		}
		if isHerdrNotFound(startErr) {
			return errors.New("herdr is not installed or not in PATH")
		}
		alive, listErr := liveAgents(ctx, client)
		if listErr != nil {
			return listErr
		}
		if _, isLive := alive[row.Name]; isLive {
			started = true
			break
		}
		if attempt+1 < StartAttempts {
			select {
			case <-afterFn(RetryDelay):
			case <-ctx.Done():
				return ctx.Err()
			}
		}
	}
	if !started {
		emitLifecycle(absFactory, opts, "start-failed", "ERROR", row.Name, &row, pane)
		return fmt.Errorf("could not start %s in %s: %s", row.Name, pane, formatHerdrDetail(startErr))
	}
	if startErr != nil {
		fmt.Fprintf(opts.stderr(), "agents: %s started but is not ready yet: read its pane (%s)\n", row.Name, pane)
	}
	if !hasRole {
		_ = client.Prompt(ctx, row.Name, fmt.Sprintf("Read %s now: it is your role in this factory. Then wait for work.", roleFile))
	}
	fmt.Fprintf(opts.stdout(), "started  %-26s %-13s %s\n", row.Name, row.Role, pane)
	emitLifecycle(absFactory, opts, "start", "INFO", row.Name, &row, pane)
	return nil
}

// Up starts every enabled row of team.tsv (or prints the plan when dryRun is true).
func Up(ctx context.Context, opts Options, dryRun bool) error {
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	team, err := LoadTeam(absFactory)
	if err != nil {
		return err
	}
	var enabled []Row
	for _, r := range team.Rows {
		if !r.Off {
			enabled = append(enabled, r)
		}
	}
	if len(enabled) == 0 {
		return errors.New("team.tsv has no enabled agent")
	}

	dryCmds := make([][]string, len(enabled))
	for i, row := range enabled {
		cmd, _, _, _, cmdErr := buildCommand(absFactory, row, "<pane>", false)
		if cmdErr != nil {
			return cmdErr
		}
		dryCmds[i] = cmd
	}

	client := opts.client()
	alive := map[string]herdr.Agent{}
	panes := map[string]PaneRecord{}
	if inHerdr() {
		alive, err = liveAgents(ctx, client)
		if err != nil {
			return err
		}
		panes, err = LoadPanes(absFactory)
		if err != nil {
			return err
		}
		var taken []string
		for _, row := range enabled {
			if _, isForeign := foreign(row.Name, alive, panes); isForeign {
				taken = append(taken, row.Name)
			}
		}
		if len(taken) > 0 {
			return nameTakenErr(taken, alive)
		}
	}

	label := tabLabel(absFactory)
	if dryRun {
		fmt.Fprintf(opts.stdout(), "would create a Herdr tab '%s' with cwd %s, then:\n", label, absFactory)
		for i, cmd := range dryCmds {
			if i > 0 {
				fmt.Fprintln(opts.stdout(), "  (split the largest pane)")
			}
			fmt.Fprintln(opts.stdout(), formatQuotedCommand(cmd))
		}
		if inHerdr() {
			fmt.Fprintln(opts.stdout(), "names: free in this Herdr session")
		} else {
			fmt.Fprintln(opts.stdout(), "names: not checked, this is not a pane inside Herdr")
		}
		return nil
	}

	if err := requireHerdr(); err != nil {
		return err
	}
	var running []string
	for _, row := range enabled {
		if _, isOurs := ours(row.Name, alive, panes); isOurs {
			running = append(running, row.Name)
		}
	}
	if len(running) > 0 {
		return fmt.Errorf("already running: %s. Use `factory agents add NAME` for the others.", strings.Join(running, ", "))
	}

	// Prune dead stale entries from panes while keeping any still-live agent (e.g. an #off monitor).
	pruned := make(map[string]PaneRecord)
	for name, rec := range panes {
		if _, isOurs := ours(name, alive, panes); isOurs {
			pruned[name] = rec
		}
	}
	panes = pruned

	tab, err := client.TabCreate(ctx, os.Getenv("HERDR_WORKSPACE_ID"), absFactory, label, true)
	if err != nil {
		return formatHerdrSubcmdErr("tab create", err)
	}
	for i, row := range enabled {
		paneID, tabID := tab.RootPaneID, tab.TabID
		if i > 0 {
			paneID, tabID, err = allocatePane(ctx, client, absFactory, label, panes)
			if err != nil {
				return err
			}
		}
		panes[row.Name] = PaneRecord{Pane: paneID, Tab: tabID}
		if err := SavePanes(absFactory, panes); err != nil {
			return err
		}
		if err := startAgent(ctx, absFactory, opts, client, row, paneID); err != nil {
			return err
		}
	}
	if err := List(ctx, opts); err != nil {
		return err
	}
	launchTelemetryDaemon(ctx, absFactory, opts)
	return nil
}

// List prints every row of team.tsv with its recorded pane and live Herdr state.
func List(ctx context.Context, opts Options) error {
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	team, err := LoadTeam(absFactory)
	if err != nil {
		return err
	}
	panes, err := LoadPanes(absFactory)
	if err != nil {
		return err
	}
	client := opts.client()
	alive := map[string]herdr.Agent{}
	if inHerdr() {
		alive, err = liveAgents(ctx, client)
		if err != nil {
			return err
		}
	}
	fmt.Fprintf(opts.stdout(), "%-26s %-13s %-9s %-8s %s\n", "NAME", "ROLE", "KIND", "PANE", "STATE")
	for _, row := range team.Rows {
		pane := "-"
		if rec, ok := panes[row.Name]; ok && rec.Pane != "" {
			pane = rec.Pane
		}
		var state string
		if mine, ok := ours(row.Name, alive, panes); ok {
			state = mine.Status
			if state == "" {
				state = "unknown"
			}
		} else if other, ok := foreign(row.Name, alive, panes); ok {
			pid := other.PaneID
			if pid == "" {
				pid = "?"
			}
			state = fmt.Sprintf("NAME TAKEN by another agent, in pane %s", pid)
		} else if row.Off {
			state = "off"
		} else {
			state = "not running"
		}
		fmt.Fprintf(opts.stdout(), "%-26s %-13s %-9s %-8s %s\n", row.Name, row.Role, row.Kind, pane, state)
	}
	if !inHerdr() {
		fmt.Fprintln(opts.stdout(), "(not inside Herdr: states and name clashes are not checked)")
	}
	return nil
}

// Add starts an existing row of team.tsv (enabled or #off) or clones --like
// under a new name, or prints the dry-run plan when dryRun is true.
func Add(ctx context.Context, opts Options, name, like string, dryRun bool) error {
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	team, err := LoadTeam(absFactory)
	if err != nil {
		return err
	}
	byName := make(map[string]Row, len(team.Rows))
	known := make(map[string]bool, len(team.Rows))
	for _, r := range team.Rows {
		byName[r.Name] = r
		known[r.Name] = true
	}
	prefix := (&round.Folder{Dir: absFactory}).Setting("AGENT_PREFIX")
	name = fullName(name, known, prefix)

	lines := append([]string(nil), team.Lines...)
	var row Row
	if existing, ok := byName[name]; ok {
		row = existing
		if row.Off {
			row.Off = false
			lines[row.Line] = RowText(row)
		}
	} else {
		if like == "" {
			return fmt.Errorf("no agent %s in team.tsv: add a row for it, or copy one with --like OTHER", name)
		}
		like = fullName(like, known, prefix)
		src, ok := byName[like]
		if !ok {
			return fmt.Errorf("no agent %s in team.tsv to copy", like)
		}
		if !ValidName(name) {
			return fmt.Errorf("bad agent name '%s' (use [a-z][a-z0-9_-]*, 32 characters at most)", name)
		}
		var skillsCopy *string
		if src.Skills != nil {
			s := *src.Skills
			skillsCopy = &s
		}
		row = Row{
			Name:   name,
			Role:   src.Role,
			Kind:   src.Kind,
			Skills: skillsCopy,
			Args:   src.Args,
			Off:    false,
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, RowText(row), "")
	}

	cmd, _, _, _, err := buildCommand(absFactory, row, "<pane>", false)
	if err != nil {
		return err
	}

	client := opts.client()
	alive := map[string]herdr.Agent{}
	panes := map[string]PaneRecord{}
	if inHerdr() {
		alive, err = liveAgents(ctx, client)
		if err != nil {
			return err
		}
		panes, err = LoadPanes(absFactory)
		if err != nil {
			return err
		}
		if _, isForeign := foreign(name, alive, panes); isForeign {
			return nameTakenErr([]string{name}, alive)
		}
		if _, isOurs := ours(name, alive, panes); isOurs {
			return fmt.Errorf("the agent %s is already running", name)
		}
	}

	if dryRun {
		fmt.Fprintln(opts.stdout(), "would split the largest pane of the factory and run:")
		fmt.Fprintln(opts.stdout(), formatQuotedCommand(cmd))
		return nil
	}

	if err := requireHerdr(); err != nil {
		return err
	}
	paneID, tabID, err := allocatePane(ctx, client, absFactory, tabLabel(absFactory), panes)
	if err != nil {
		return err
	}
	panes[name] = PaneRecord{Pane: paneID, Tab: tabID}
	if err := SavePanes(absFactory, panes); err != nil {
		return err
	}
	if err := startAgent(ctx, absFactory, opts, client, row, paneID); err != nil {
		return err
	}
	return WriteTeam(absFactory, lines)
}

// Remove closes the recorded pane of an idle agent (or working agent with
// force), removes it from state/panes.tsv, and disables its row in team.tsv.
func Remove(ctx context.Context, opts Options, name string, force bool) error {
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	team, err := LoadTeam(absFactory)
	if err != nil {
		return err
	}
	if err := requireHerdr(); err != nil {
		return err
	}
	panes, err := LoadPanes(absFactory)
	if err != nil {
		return err
	}
	knownPanes := make(map[string]bool, len(panes))
	for k := range panes {
		knownPanes[k] = true
	}
	prefix := (&round.Folder{Dir: absFactory}).Setting("AGENT_PREFIX")
	name = fullName(name, knownPanes, prefix)

	rec, ok := panes[name]
	if !ok {
		return fmt.Errorf("%s is not in state/panes.tsv: this command closes only the panes it created", name)
	}
	client := opts.client()
	alive, err := liveAgents(ctx, client)
	if err != nil {
		return err
	}
	agent, isOurs := ours(name, alive, panes)
	if isOurs && agent.Status == "working" && !force {
		return fmt.Errorf("%s is working: wait until it is free, or use --force", name)
	}
	other, isAlive := alive[name]
	if !isOurs && isAlive {
		otherPane := other.PaneID
		if otherPane == "" {
			otherPane = "?"
		}
		fmt.Fprintf(opts.stderr(), "agents: the name %s now belongs to another agent (pane %s): nothing is closed\n", name, otherPane)
	} else {
		_ = client.PaneClose(ctx, rec.Pane)
	}

	pane := rec.Pane
	delete(panes, name)
	if err := SavePanes(absFactory, panes); err != nil {
		return err
	}

	lines := append([]string(nil), team.Lines...)
	for _, row := range team.Rows {
		if row.Name == name && !row.Off {
			lines[row.Line] = offPrefix + RowText(row)
		}
	}
	if err := WriteTeam(absFactory, lines); err != nil {
		return err
	}
	fmt.Fprintf(opts.stdout(), "removed  %s (its row in team.tsv is off; `factory agents add %s` brings it back)\n", name, name)
	emitLifecycle(absFactory, opts, "remove", "INFO", name, nil, pane)
	return nil
}
