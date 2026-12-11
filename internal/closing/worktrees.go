package closing

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	fetchTimeout = 60 * time.Second
	herdrTimeout = 20 * time.Second

	accessX = 0x1
	accessW = 0x2
	accessR = 0x4
)

type agentsState struct {
	known    bool
	running  []string
	recorded []string
}

type worktreeSummary struct {
	needed   int
	unneeded int // total unneeded minus removed (still there)
	removed  int
	nextList []string
}

type wtEntry struct {
	shown string
	repo  string
	name  string
	path  string
}

type wtFacts struct {
	tip     string
	ahead   int
	base    string
	ignored string
	what    string
}

type openItem struct {
	id    string
	where string
}

type ownershipIndex struct {
	declaredByAny map[string]bool
	openItems     []openItem
	openOwner     map[string]openItem
	lostOpenItems []openItem
}

func phaseWhere(phase string) string {
	p := strings.TrimSpace(phase)
	if p == "" {
		return "without a phase"
	}
	return "at " + p
}

func checkAgents(ctx context.Context, f *round.Folder, opts Options) agentsState {
	panes, err := f.Panes()
	if err != nil || len(panes) == 0 {
		return agentsState{known: true}
	}
	recorded := make([]string, 0, len(panes))
	for name := range panes {
		recorded = append(recorded, name)
	}
	sort.Strings(recorded)

	if !opts.HerdrEnv {
		return agentsState{known: false, recorded: recorded}
	}
	client := opts.Herdr
	if client == nil {
		client = herdr.CLI{}
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}

	herdrCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type agentsResult struct {
		agents []herdr.Agent
		err    error
	}
	ch := make(chan agentsResult, 1)
	go func() {
		a, e := client.Agents(herdrCtx)
		ch <- agentsResult{agents: a, err: e}
	}()

	var live []herdr.Agent
	select {
	case r := <-ch:
		if r.err != nil {
			return agentsState{known: false, recorded: recorded}
		}
		live = r.agents
	case <-afterFn(herdrTimeout):
		cancel()
		return agentsState{known: false, recorded: recorded}
	case <-ctx.Done():
		cancel()
		return agentsState{known: false, recorded: recorded}
	}

	seen := make(map[string]bool)
	var running []string
	for _, a := range live {
		if a.Name == "" || seen[a.Name] {
			continue
		}
		if pane, ok := panes[a.Name]; ok && pane == a.PaneID {
			seen[a.Name] = true
			running = append(running, a.Name)
		}
	}
	sort.Strings(running)
	return agentsState{known: true, running: running, recorded: recorded}
}

func readLockHolders(f *round.Folder) map[string]string {
	out := make(map[string]string)
	lockDir := f.LockDir()
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		return out
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	sort.Strings(names)
	for _, entry := range names {
		resName, ok := strings.CutSuffix(entry, ".lock")
		if !ok || resName == "" {
			continue
		}
		_, wt, _, pid, valid := round.ReadLockHead(lockDir, resName)
		if valid && round.ProcessAlive(pid) {
			out[evalOrClean(wt)] = resName
		}
	}
	return out
}

func scanWorktrees(root string) []wtEntry {
	wtBase := filepath.Join(root, "wt")
	repos, err := os.ReadDir(wtBase)
	if err != nil {
		return nil
	}
	repoNames := make([]string, 0, len(repos))
	for _, e := range repos {
		repoNames = append(repoNames, e.Name())
	}
	sort.Strings(repoNames)

	var out []wtEntry
	for _, repo := range repoNames {
		repoDir := filepath.Join(wtBase, repo)
		if info, err := os.Stat(repoDir); err != nil || !info.IsDir() {
			continue
		}
		entries, err := os.ReadDir(repoDir)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, name := range names {
			p := filepath.Join(repoDir, name)
			lInfo, lErr := os.Lstat(p)
			sInfo, sErr := os.Stat(p)
			if (sErr == nil && sInfo.IsDir()) || (lErr == nil && lInfo.Mode()&os.ModeSymlink != 0) {
				out = append(out, wtEntry{
					shown: "wt/" + repo + "/" + name,
					repo:  repo,
					name:  name,
					path:  p,
				})
			}
		}
	}
	return out
}

func buildOwnership(snap *round.Snapshot, entries []wtEntry) ownershipIndex {
	idx := ownershipIndex{
		declaredByAny: make(map[string]bool),
		openOwner:     make(map[string]openItem),
	}
	if snap == nil || snap.State == nil {
		return idx
	}
	for _, it := range snap.State.Items {
		isOpen := !round.IsOver(it.Phase)
		oi := openItem{id: it.ID, where: phaseWhere(it.Phase)}
		if isOpen {
			idx.openItems = append(idx.openItems, oi)
		}

		missingAny := len(it.Worktrees) == 0
		for _, w := range it.Worktrees {
			clean := filepath.ToSlash(filepath.Clean(w.Path))
			baseName := filepath.Base(clean)
			matchedThis := false
			for _, e := range entries {
				if clean == e.shown || (w.Repo == e.repo && baseName == e.name) {
					matchedThis = true
					idx.declaredByAny[e.shown] = true
					if isOpen {
						if _, exists := idx.openOwner[e.shown]; !exists {
							idx.openOwner[e.shown] = oi
						}
					}
				}
			}
			if !matchedThis {
				missingAny = true
			}
		}
		if isOpen && missingAny {
			idx.lostOpenItems = append(idx.lostOpenItems, oi)
		}
	}
	return idx
}

func boundedFetch(ctx context.Context, fetchFn func(context.Context, string, string) error, afterFn func(time.Duration) <-chan time.Time, dir, remote string) error {
	fetchCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan error, 1)
	go func() {
		ch <- fetchFn(fetchCtx, dir, remote)
	}()

	select {
	case err := <-ch:
		return err
	case <-afterFn(fetchTimeout):
		cancel()
		<-ch
		return fmt.Errorf("no answer in %d seconds", int(fetchTimeout/time.Second))
	case <-ctx.Done():
		cancel()
		<-ch
		return ctx.Err()
	}
}

func inspectWorktree(
	ctx context.Context,
	f *round.Folder,
	e wtEntry,
	remote string,
	fetched map[string]bool,
	own ownershipIndex,
	locks map[string]string,
	fetchFn func(context.Context, string, string) error,
	afterFn func(time.Duration) <-chan time.Time,
	opts Options,
) (string, *wtFacts) {
	realPath, err := filepath.EvalSymlinks(e.path)
	wantReal := filepath.Join(f.RealDir, "wt", e.repo, e.name)
	if err != nil || realPath != wantReal {
		return "It is reached through a link, and this command follows none", nil
	}
	top, err := git.TopLevel(e.path)
	if err != nil || evalOrClean(top) != realPath {
		return "It is not a git worktree", nil
	}
	if gInfo, err := os.Stat(filepath.Join(e.path, ".git")); err == nil && gInfo.IsDir() {
		return "It is a repository of its own, not a worktree of a checkout: this command removes none", nil
	}

	if !fetched[e.repo] {
		fetched[e.repo] = true
		if err := boundedFetch(ctx, fetchFn, afterFn, e.path, remote); err != nil {
			msg := lastNonEmptyLine(err.Error())
			if msg == "" {
				msg = err.Error()
			}
			fmt.Fprintf(opts.Stdout, "  %s: %s did not answer (%s): its base is as the last fetch left it\n", e.repo, remote, msg)
		}
	}

	base, err := git.SymbolicRefShort(e.path, "refs/remotes/"+remote+"/HEAD")
	if err != nil || base == "" {
		return fmt.Sprintf("The default branch of %s is not known here", remote), nil
	}
	if _, err := git.Resolve(e.path, base); err != nil {
		return fmt.Sprintf("The default branch of %s is not known here", remote), nil
	}

	changed, err := git.StatusWithUntracked(e.path, false)
	if err != nil {
		return "git status failed in it", nil
	}
	tip, tipErr := git.Head(e.path)
	ahead, aheadErr := git.AheadCount(e.path, base)
	if tipErr != nil || aheadErr != nil {
		return "Its commits could not be counted", nil
	}
	overlooked, err := git.OverlookedCount(e.path)
	if err != nil {
		return "git could not list its files", nil
	}

	squashed := false
	if ahead > 0 {
		mergedTree, conflicts, mErr := git.MergeTree(e.path, base, "HEAD")
		baseTree, tErr := git.Tree(e.path, base)
		squashed = mErr == nil && len(conflicts) == 0 && tErr == nil && baseTree != "" && mergedTree == baseTree
	}

	var has []string
	if ahead > 0 && !squashed {
		has = append(has, fmt.Sprintf("%d commit(s) that %s does not have", ahead, base))
	}
	if len(changed) > 0 {
		has = append(has, fmt.Sprintf("%d path(s) that are not committed", len(changed)))
	}
	if overlooked > 0 {
		has = append(has, fmt.Sprintf("%d file(s) that git was told to overlook", overlooked))
	}

	var why []string
	if len(has) > 0 {
		why = append(why, "It has "+strings.Join(has, ", and "))
	}
	if strings.HasPrefix(e.name, "_") {
		if len(own.openItems) > 0 {
			why = append(why, fmt.Sprintf("The log has %d item(s) that are not over", len(own.openItems)))
		}
	} else {
		if oi, ok := own.openOwner[e.shown]; ok {
			why = append(why, fmt.Sprintf("In the log its item, %s %s, is not over", oi.id, oi.where))
		} else if !own.declaredByAny[e.shown] && len(own.lostOpenItems) > 0 {
			oi := own.lostOpenItems[0]
			why = append(why, fmt.Sprintf("No item of the log names it, and the item %s %s is not over and has no worktree on disk: this may be its worktree", oi.id, oi.where))
		}
	}
	if resName, ok := locks[realPath]; ok {
		why = append(why, fmt.Sprintf("A command that holds the lock %s was started in it and still runs", resName))
	}
	if len(why) > 0 {
		return strings.Join(why, ". "), nil
	}

	ignored := ""
	ignLines, err := git.StatusWithUntracked(e.path, true)
	if err != nil {
		ignored = "?"
	} else {
		var ign []string
		for _, line := range ignLines {
			if p, ok := strings.CutPrefix(line, "!! "); ok {
				ign = append(ign, strings.TrimRight(p, "/"))
			}
		}
		if len(ign) > 6 {
			ignored = strings.Join(ign[:6], ", ") + fmt.Sprintf(", and %d more", len(ign)-6)
		} else {
			ignored = strings.Join(ign, ", ")
		}
	}

	what := fmt.Sprintf("Everything in it is in %s", base)
	if ahead > 0 {
		what = fmt.Sprintf("Its %d commit(s) are not in %s, which has their work: merging them into it changes nothing", ahead, base)
	}
	return "", &wtFacts{
		tip:     tip,
		ahead:   ahead,
		base:    base,
		ignored: ignored,
		what:    what,
	}
}

func dirClosed(folder string) bool {
	if syscall.Access(folder, accessR|accessX) != nil {
		return true
	}
	if syscall.Access(folder, accessW) != nil {
		entries, err := os.ReadDir(folder)
		if err != nil || len(entries) > 0 {
			return true
		}
	}
	return false
}

func stuck(path string) string {
	if dirClosed(path) {
		return filepath.Base(path)
	}
	parent := filepath.Dir(path)
	queue := []string{path}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(cur)
		if err != nil {
			continue
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, n := range names {
			sub := filepath.Join(cur, n)
			lInfo, lErr := os.Lstat(sub)
			if lErr != nil || lInfo.Mode()&os.ModeSymlink != 0 || !lInfo.IsDir() {
				continue
			}
			if dirClosed(sub) {
				if rel, err := filepath.Rel(parent, sub); err == nil {
					return filepath.ToSlash(rel)
				}
				return sub
			}
			queue = append(queue, sub)
		}
	}
	return ""
}

func removeWorktree(e wtEntry, facts *wtFacts, prefix string, removeFn func(checkout, path string) error) (bool, string) {
	listed, err := git.WorktreeList(e.path)
	if err != nil || len(listed) == 0 {
		return false, "git did not say which checkout it belongs to: nothing of it was removed"
	}
	checkout := listed[0]
	branch, _ := git.SymbolicRefShort(e.path, "HEAD")

	if inTheWay := stuck(e.path); inTheWay != "" {
		return false, fmt.Sprintf("the folder %s cannot be emptied by this user: nothing of it was removed", inTheWay)
	}

	if err := removeFn(checkout, e.path); err != nil {
		errText := lastNonEmptyLine(err.Error())
		if errText == "" {
			errText = err.Error()
		}
		afterList, listErr := git.WorktreeList(checkout)
		if listErr == nil {
			target := evalOrClean(e.path)
			stillRegistered := false
			for _, p := range afterList {
				if evalOrClean(p) == target {
					stillRegistered = true
					break
				}
			}
			if !stillRegistered {
				return false, fmt.Sprintf("git took it off its list of worktrees and then could not delete its files (%s): the folder is no worktree any more, and what is in it is still there. Remove it by hand", errText)
			}
		}
		return false, fmt.Sprintf("git did not remove it (%s): nothing of it was removed", errText)
	}

	went := ""
	if facts.ignored != "" {
		went = ". What git ignored in it went with it: " + facts.ignored
	}
	if branch == "" {
		return true, "removed" + went
	}

	made := e.name
	if prefix != "" {
		made = prefix + "/" + e.name
	}
	if strings.HasPrefix(e.name, "_") || branch != made {
		return true, fmt.Sprintf("removed. Its branch %s stays: factory close deletes only the branch that bin/factory worktree made for an item%s", branch, went)
	}
	if facts.ahead > 0 {
		return true, fmt.Sprintf("removed. Its branch %s stays: %s does not have its commits, only their work%s", branch, facts.base, went)
	}
	refTip, rErr := git.Resolve(checkout, "refs/heads/"+branch)
	anc, aErr := git.IsAncestor(checkout, facts.tip, facts.base)
	if rErr == nil && refTip == facts.tip && aErr == nil && anc && git.DeleteBranch(checkout, branch) == nil {
		return true, fmt.Sprintf("removed, with its branch %s%s", branch, went)
	}
	return true, fmt.Sprintf("removed. Its branch %s stays: git did not delete it%s", branch, went)
}

func readCloseList(root string) map[string][2]string {
	out := make(map[string][2]string)
	raw, err := os.ReadFile(filepath.Join(root, "state", "close.list"))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if line == "" {
			continue
		}
		cells := strings.Split(line, "\t")
		if len(cells) == 3 {
			out[cells[0]] = [2]string{cells[1], cells[2]}
		}
	}
	return out
}

func inspectAndRemoveWorktrees(
	ctx context.Context,
	f *round.Folder,
	snap *round.Snapshot,
	logReadable bool,
	logReason string,
	agState agentsState,
	opts Options,
) worktreeSummary {
	remote := f.Setting("REMOTE")
	if remote == "" {
		remote = "origin"
	}
	branchPrefix := f.Setting("BRANCH_PREFIX")

	fetchFn := opts.Fetch
	if fetchFn == nil {
		fetchFn = git.Fetch
	}
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}
	removeFn := opts.WorktreeRemove
	if removeFn == nil {
		removeFn = git.WorktreeRemove
	}

	entries := scanWorktrees(f.Dir)
	own := buildOwnership(snap, entries)
	locks := readLockHolders(f)
	listed := readCloseList(f.Dir)
	mayRemove := opts.RemoveMerged && logReadable && agState.known && len(agState.running) == 0

	fetched := make(map[string]bool)
	var nextList []string
	needed, totalUnneeded, removed := 0, 0, 0

	for _, e := range entries {
		why, facts := inspectWorktree(ctx, f, e, remote, fetched, own, locks, fetchFn, afterFn, opts)
		if why != "" {
			fmt.Fprintf(opts.Stdout, "  %s: stays. %s\n", e.shown, why)
			needed++
			continue
		}
		totalUnneeded++
		withIt := ""
		if facts.ignored != "" {
			withIt = ". What git ignored in it goes with it: " + facts.ignored
		}
		if mayRemove && listed[e.shown] == [2]string{facts.tip, facts.ignored} {
			ok, said := removeWorktree(e, facts, branchPrefix, removeFn)
			if ok {
				removed++
				fmt.Fprintf(opts.Stdout, "  %s: %s\n", e.shown, said)
				continue
			}
			fmt.Fprintf(opts.Stdout, "  %s: not needed any more, and %s. %s%s\n", e.shown, said, facts.what, withIt)
		} else if mayRemove {
			fmt.Fprintf(opts.Stdout, "  %s: not needed any more. %s%s. It was not on the list of the run before, or it changed since: it stays, and is on the list now\n",
				e.shown, facts.what, withIt)
		} else {
			fmt.Fprintf(opts.Stdout, "  %s: not needed any more. %s%s\n", e.shown, facts.what, withIt)
		}
		nextList = append(nextList, fmt.Sprintf("%s\t%s\t%s", e.shown, facts.tip, facts.ignored))
	}

	stillThere := totalUnneeded - removed
	fmt.Fprintf(opts.Stdout, "  worktrees of wt/: %d still needed, %d not needed and still there, %d removed\n", needed, stillThere, removed)

	switch {
	case !opts.RemoveMerged && totalUnneeded > 0:
		fmt.Fprintf(opts.Stdout, "  %d worktree(s) can go: show this list to the operator, and after their OK run factory close again with --remove-merged\n", totalUnneeded)
	case opts.RemoveMerged && !logReadable:
		fmt.Fprintf(opts.Stdout, "  nothing was removed: %s\n", logReason)
	case opts.RemoveMerged && !agState.known:
		fmt.Fprintf(opts.Stdout, "  nothing was removed: state/panes.tsv has agents of this factory (%s), and Herdr could not be asked whether they run. Run this in a pane inside Herdr\n",
			strings.Join(agState.recorded, ", "))
	case opts.RemoveMerged && len(agState.running) > 0:
		fmt.Fprintf(opts.Stdout, "  nothing was removed: agents of this factory are running (%s). Stop them, bin/factory agents remove <name>, and run this again\n",
			strings.Join(agState.running, ", "))
	}

	return worktreeSummary{
		needed:   needed,
		unneeded: stillThere,
		removed:  removed,
		nextList: nextList,
	}
}
