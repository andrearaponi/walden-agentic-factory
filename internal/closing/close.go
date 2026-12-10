// Package closing implements `factory close`: archiving scrubbed round
// artifacts into the product folder, inspecting wt/ worktrees against
// board/events.jsonl, git state, and live locks, safely removing operator-
// confirmed worktrees, recording close state, and running post-close telemetry.
package closing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// Options configures a Run of factory close.
type Options struct {
	Product        string                                                // from --product; empty falls back to state/origin
	RemoveMerged   bool                                                  // from --remove-merged
	Now            func() time.Time                                      // nil: time.Now
	After          func(time.Duration) <-chan time.Time                  // nil: time.After
	Zone           *time.Location                                        // nil: view.MachineZone()
	Herdr          herdr.Client                                          // nil: herdr.CLI{}
	HerdrEnv       bool                                                  // true only when HERDR_ENV == "1"
	Metrics        func(ctx context.Context, dir string) (string, error) // nil: returns error
	Fetch          func(ctx context.Context, dir, remote string) error   // nil: git.Fetch
	WorktreeRemove func(checkout, path string) error                     // nil: git.WorktreeRemove
	Stdout         io.Writer                                             // nil: io.Discard
	Stderr         io.Writer                                             // nil: io.Discard
}

// Result reports the summary of a completed close.
type Result struct {
	Round    string
	Product  string
	KeptDir  string
	Needed   int // still needed
	Unneeded int // not needed and still there (total unneeded minus Removed)
	Removed  int // removed in this run
}

var (
	reNonSlug       = regexp.MustCompile(`[^a-z0-9._-]+`)
	reOriginProduct = regexp.MustCompile(`(?m)^product: (.+)$`)
	reFactoryFolder = regexp.MustCompile("(?m)^Factory folder: `([^`\\n]+)`")
	reBacktick      = regexp.MustCompile("`([^`]+)`")
)

// SlugOf turns a round name into a safe folder slug, or returns "" if the
// result is empty or does not start with an ASCII letter or digit.
func SlugOf(name string) string {
	slug := strings.Trim(reNonSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
	if len(slug) == 0 {
		return ""
	}
	c := slug[0]
	if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
		return slug
	}
	return ""
}

// HasAction reports whether the `## Actions` table in RETRO.md has at least
// one non-empty data row beyond its `Action` header and separator rows.
func HasAction(retro string) bool {
	inside := false
	for _, line := range strings.Split(retro, "\n") {
		if strings.HasPrefix(line, "## ") {
			inside = strings.HasPrefix(line, "## Actions")
			continue
		}
		trimmed := strings.TrimSpace(line)
		if !inside || !strings.HasPrefix(trimmed, "|") {
			continue
		}
		rawCells := strings.Split(strings.Trim(trimmed, "|"), "|")
		cells := make([]string, len(rawCells))
		for i, c := range rawCells {
			cells[i] = strings.TrimSpace(c)
		}
		if len(cells) > 0 && strings.EqualFold(cells[0], "action") {
			continue
		}
		for _, cell := range cells {
			if strings.Trim(cell, "-: ") != "" {
				return true
			}
		}
	}
	return false
}

// Run executes the round-close workflow on the factory folder at dir.
func Run(ctx context.Context, dir string, opts Options) (*Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	stdout := opts.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := opts.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	zone := opts.Zone
	if zone == nil {
		zone = view.MachineZone()
	}
	opts.Stdout = stdout
	opts.Stderr = stderr
	opts.Now = nowFn
	opts.Zone = zone

	// Step 1: validate factory folder (regular team.tsv and board/ directory).
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve factory folder %q: %w", dir, err)
	}
	teamInfo, err := os.Stat(filepath.Join(absDir, "team.tsv"))
	if err != nil || !teamInfo.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a factory folder: it has no team.tsv", absDir)
	}
	boardInfo, err := os.Stat(filepath.Join(absDir, "board"))
	if err != nil || !boardInfo.IsDir() {
		return nil, fmt.Errorf("%s is not a factory folder: it has no board/ directory", absDir)
	}
	f, err := round.Open(absDir)
	if err != nil {
		return nil, err
	}

	// Step 2: read board/events.jsonl once without taking state/events.lock.
	var snap *round.Snapshot
	logReadable := false
	logReason := ""
	logPath := filepath.Join(f.Dir, "board", "events.jsonl")
	logInfo, statErr := os.Stat(logPath)
	if statErr != nil || !logInfo.Mode().IsRegular() {
		logReason = "board/events.jsonl could not be read, so no item is known to be over"
	} else {
		var logErr error
		snap, logErr = f.ReadLog()
		switch {
		case logErr != nil:
			logReason = "board/events.jsonl could not be read, so no item is known to be over"
		case len(snap.Report.Problems) > 0:
			logReason = "board/events.jsonl has invalid events (run factory log verify), so no item is known to be over"
		case len(snap.Events) == 0:
			logReason = "board/events.jsonl is empty, so no item is known to be over"
		default:
			logReadable = true
		}
	}
	var state *board.State
	if snap != nil {
		state = snap.State
	}
	roundName := f.Round(state)

	// Step 3: resolve product folder and validate round slug.
	product := strings.TrimSpace(opts.Product)
	if product == "" {
		if origin, err := os.ReadFile(filepath.Join(f.Dir, "state", "origin")); err == nil {
			if m := reOriginProduct.FindStringSubmatch(string(origin)); len(m) == 2 {
				product = strings.TrimSpace(m[1])
			}
		}
	}
	if product == "" {
		return nil, errors.New("this folder was not made from the factory of a product: name one with --product, and what stays of the round goes there")
	}
	if pInfo, err := os.Stat(filepath.Join(product, "factory")); err != nil || !pInfo.IsDir() {
		return nil, fmt.Errorf("%s is not the factory of a product: it has no factory/", product)
	}
	product, err = filepath.Abs(product)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve product folder %q: %w", product, err)
	}
	slug := SlugOf(roundName)
	if slug == "" {
		return nil, fmt.Errorf("the name of the round, %q, has no letter from a to z or digit to start the name of a folder with: give it one, ROUND in factory.env", roundName)
	}

	// Step 4: round mark (state/id) and conflict guard on <product>/rounds/<slug>.
	stateDir := filepath.Join(f.Dir, "state")
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil, fmt.Errorf("state/ of this folder cannot be written (%v): nothing was kept, and the round is not closed", err)
	}
	idPath := filepath.Join(stateDir, "id")
	mark := ""
	if rawID, err := os.ReadFile(idPath); err == nil {
		mark = strings.TrimSpace(string(rawID))
	}
	if mark == "" {
		var buf [8]byte
		if _, err := rand.Read(buf[:]); err != nil {
			return nil, fmt.Errorf("state/id of this folder cannot be generated (%v): nothing was kept, and the round is not closed", err)
		}
		mark = hex.EncodeToString(buf[:])
		if err := atomicWrite(idPath, mark+"\n"); err != nil {
			return nil, fmt.Errorf("state/id of this folder cannot be written (%v): nothing was kept, and the round is not closed", err)
		}
	}

	kept := filepath.Join(product, "rounds", slug)
	if kInfo, err := os.Stat(kept); err == nil && kInfo.IsDir() {
		entries, err := os.ReadDir(kept)
		if err != nil {
			return nil, fmt.Errorf("%s could not be read (%v): the round is not closed", kept, err)
		}
		if len(entries) > 0 {
			existingMark := ""
			if raw, err := os.ReadFile(filepath.Join(kept, ".round")); err == nil {
				existingMark = strings.TrimSpace(string(raw))
			}
			if existingMark != mark {
				return nil, fmt.Errorf("%s is already there, and this folder did not make it: another round of the product has the name %q. Give this round a name of its own, ROUND in factory.env, and run this again", kept, roundName)
			}
		}
	}

	// Step 5: checkout discovery and atomic state/close.checkouts write.
	planBytes, planErr := os.ReadFile(filepath.Join(f.Dir, "PLAN.md"))
	planText := ""
	if planErr == nil {
		planText = string(planBytes)
	}
	knownCheckouts := collectCheckouts(f.Dir, planText)
	var checkoutsBuf strings.Builder
	for _, pair := range knownCheckouts {
		checkoutsBuf.WriteString(pair.repo)
		checkoutsBuf.WriteByte('\t')
		checkoutsBuf.WriteString(pair.path)
		checkoutsBuf.WriteByte('\n')
	}
	checkoutsPath := filepath.Join(stateDir, "close.checkouts")
	if err := atomicWrite(checkoutsPath, checkoutsBuf.String()); err != nil {
		return nil, fmt.Errorf("state/close.checkouts of this folder could not be written (%v): the round is not closed", err)
	}

	// Step 6: scrub and keep artifacts in <product>/rounds/<slug>.
	if err := os.MkdirAll(kept, 0o755); err != nil {
		return nil, fmt.Errorf("what stays of the round could not be written in %s (%v): the round is not closed", kept, err)
	}
	if err := atomicWrite(filepath.Join(kept, ".round"), mark+"\n"); err != nil {
		return nil, fmt.Errorf("what stays of the round could not be written in %s (%v): the round is not closed", kept, err)
	}
	scrub := buildScrubber(f, knownCheckouts, planText)
	keptNames, notes, err := keepArtifacts(ctx, f.Dir, kept, scrub, opts)
	if err != nil {
		return nil, fmt.Errorf("what stays of the round could not be written in %s (%v): the round is not closed", kept, err)
	}
	fmt.Fprintf(stdout, "close: %s\n", roundName)
	fmt.Fprintf(stdout, "  kept in %s: %s\n", kept, strings.Join(keptNames, " "))
	for _, note := range notes {
		fmt.Fprintf(stdout, "  %s\n", note)
	}

	// Steps 7-8: inspect wt/ worktrees and optionally remove confirmed ones.
	agState := checkAgents(ctx, f, opts)
	wtSummary := inspectAndRemoveWorktrees(ctx, f, snap, logReadable, logReason, agState, opts)

	// Step 9: atomically record state/close.list, state/closed, and update <product>/.open-rounds.
	var listBuf strings.Builder
	for _, line := range wtSummary.nextList {
		listBuf.WriteString(line)
		listBuf.WriteByte('\n')
	}
	if err := atomicWrite(filepath.Join(stateDir, "close.list"), listBuf.String()); err != nil {
		return nil, fmt.Errorf("state/close.list of this folder could not be written (%v): the round is not closed", err)
	}
	closedText := fmt.Sprintf("closed: %s\nproduct: %s\nkept: %s\n",
		nowFn().In(zone).Format("2006-01-02 15:04"), product, kept)
	if err := atomicWrite(filepath.Join(stateDir, "closed"), closedText); err != nil {
		return nil, fmt.Errorf("state/closed of this folder could not be written (%v): the round is not closed", err)
	}

	openRoundsPath := filepath.Join(product, ".open-rounds")
	rawOpen, err := os.ReadFile(openRoundsPath)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s could not be read (%v): the product still has this round as open", openRoundsPath, err)
	}
	if err == nil {
		here := map[string]bool{f.Dir: true, f.RealDir: true}
		var keptLines []string
		for _, line := range strings.Split(strings.TrimSuffix(string(rawOpen), "\n"), "\n") {
			if line == "" && len(rawOpen) == 0 {
				continue
			}
			first, _, _ := strings.Cut(line, "\t")
			if here[first] || here[evalOrClean(first)] {
				continue
			}
			keptLines = append(keptLines, line)
		}
		var outOpen strings.Builder
		for _, line := range keptLines {
			outOpen.WriteString(line)
			outOpen.WriteByte('\n')
		}
		if err := atomicWrite(openRoundsPath, outOpen.String()); err != nil {
			return nil, fmt.Errorf("%s could not be written (%v): the product still has this round as open", openRoundsPath, err)
		}
	}

	fmt.Fprintf(stdout, "The factory of the product has changes that are not committed: read them in %s, and commit with the operator's OK.\n", product)

	res := &Result{
		Round:    roundName,
		Product:  product,
		KeptDir:  kept,
		Needed:   wtSummary.needed,
		Unneeded: wtSummary.unneeded,
		Removed:  wtSummary.removed,
	}

	// Step 10: post-close telemetry lifecycle (stderr only, never changes exit 0).
	closeTelemetry(ctx, f, res, agState, opts)

	return res, nil
}

type checkoutPair struct {
	repo string
	path string
}

func collectCheckouts(root, planText string) []checkoutPair {
	var out []checkoutPair
	seen := make(map[checkoutPair]bool)
	add := func(repo, p string) {
		repo = strings.TrimSpace(repo)
		if repo == "" {
			repo = "a repository"
		}
		p = strings.TrimRight(strings.TrimSpace(p), "/")
		if !filepath.IsAbs(p) {
			return
		}
		pair := checkoutPair{repo: repo, path: p}
		if !seen[pair] {
			seen[pair] = true
			out = append(out, pair)
		}
	}

	// (a) From wt/<repo>/<name> via git worktree list --porcelain.
	wtBase := filepath.Join(root, "wt")
	if repos, err := os.ReadDir(wtBase); err == nil {
		repoNames := make([]string, 0, len(repos))
		for _, e := range repos {
			repoNames = append(repoNames, e.Name())
		}
		sort.Strings(repoNames)
		for _, repo := range repoNames {
			entries, err := os.ReadDir(filepath.Join(wtBase, repo))
			if err != nil {
				continue
			}
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			sort.Strings(names)
			for _, name := range names {
				if listed, err := git.WorktreeList(filepath.Join(wtBase, repo, name)); err == nil && len(listed) > 0 {
					add(repo, listed[0])
				}
			}
		}
	}

	// (b) From prior state/close.checkouts.
	if raw, err := os.ReadFile(filepath.Join(root, "state", "close.checkouts")); err == nil {
		for _, line := range strings.Split(string(raw), "\n") {
			if line == "" {
				continue
			}
			repo, p, ok := strings.Cut(line, "\t")
			if ok {
				add(repo, p)
			}
		}
	}

	// (c) From Markdown tables in PLAN.md whose second header cell contains "checkout".
	inside := false
	for _, raw := range strings.Split(planText, "\n") {
		line := strings.TrimSpace(raw)
		if !strings.HasPrefix(line, "|") {
			inside = false
			continue
		}
		parts := strings.Split(strings.TrimPrefix(line, "|"), "|")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) < 2 {
			inside = false
			continue
		}
		if !inside {
			inside = strings.Contains(strings.ToLower(parts[1]), "checkout")
			continue
		}
		p := parts[1]
		if m := reBacktick.FindStringSubmatch(p); len(m) == 2 {
			p = m[1]
		}
		repo := strings.NewReplacer("*", "", "`", "").Replace(parts[0])
		add(repo, p)
	}

	return out
}

func buildScrubber(f *round.Folder, known []checkoutPair, planText string) func(string) string {
	pairs := make(map[string]string)
	home := strings.TrimRight(os.Getenv("HOME"), "/")
	realHome := ""
	if home != "" {
		realHome = strings.TrimRight(evalOrKeep(home), "/")
	}

	madeAs := ""
	if m := reFactoryFolder.FindStringSubmatch(planText); len(m) == 2 {
		madeAs = strings.TrimRight(m[1], "/")
	}
	for _, folder := range []string{f.Dir, f.RealDir, madeAs} {
		if filepath.IsAbs(folder) {
			for _, spelling := range pathSpellings(folder, home, realHome) {
				pairs[spelling] = "<the folder of the round>"
			}
		}
	}
	for _, pair := range known {
		target := "<the checkout of " + pair.repo + ">"
		for _, spelling := range pathSpellings(pair.path, home, realHome) {
			if _, exists := pairs[spelling]; !exists {
				pairs[spelling] = target
			}
		}
	}
	if home != "" {
		for _, spelling := range pathSpellings(home, "", "") {
			if _, exists := pairs[spelling]; !exists {
				pairs[spelling] = "~"
			}
		}
	}

	ordered := make([]string, 0, len(pairs))
	for k := range pairs {
		if k != "" && k != "/" {
			ordered = append(ordered, k)
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		if len(ordered[i]) != len(ordered[j]) {
			return len(ordered[i]) > len(ordered[j])
		}
		return ordered[i] < ordered[j]
	})

	return func(text string) string {
		for _, k := range ordered {
			text = strings.ReplaceAll(text, k, pairs[k])
		}
		return text
	}
}

// pathSpellings returns known absolute spellings of p for scrubbing:
// p itself, any symlink targets reached directly from p before ancestor
// symlinks are resolved, p's fully resolved real path (evalOrKeep), and —
// when $HOME traverses a symlink (home != realHome) — the counterpart
// spellings with the home and realHome prefixes swapped at a path boundary.
func pathSpellings(p, home, realHome string) []string {
	var out []string
	seen := make(map[string]bool)
	add := func(s string) {
		s = strings.TrimRight(s, "/")
		if !filepath.IsAbs(s) || s == "/" || seen[s] {
			return
		}
		seen[s] = true
		out = append(out, s)
	}

	cur := strings.TrimRight(p, "/")
	for i := 0; i < 40 && cur != ""; i++ {
		add(cur)
		target, err := os.Readlink(cur)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(cur), target)
		}
		cur = filepath.Clean(target)
		if seen[cur] {
			break
		}
	}

	add(evalOrKeep(p))

	if home != "" && realHome != "" && home != realHome {
		snapshot := append([]string(nil), out...)
		for _, s := range snapshot {
			if alt, ok := swapPathPrefix(s, realHome, home); ok {
				add(alt)
			}
			if alt, ok := swapPathPrefix(s, home, realHome); ok {
				add(alt)
			}
		}
	}

	return out
}

func swapPathPrefix(p, from, to string) (string, bool) {
	if from == "" || to == "" || from == to || from == "/" || to == "/" {
		return "", false
	}
	if p == from {
		return to, true
	}
	if strings.HasPrefix(p, from+"/") {
		return to + p[len(from):], true
	}
	return "", false
}

func keepArtifacts(ctx context.Context, root, kept string, scrub func(string) string, opts Options) (names, notes []string, err error) {
	for _, file := range []string{"RETRO.md", "PLAN.md"} {
		raw, readErr := os.ReadFile(filepath.Join(root, file))
		if readErr != nil {
			if _, lerr := os.Lstat(filepath.Join(kept, file)); lerr == nil {
				if rmErr := os.Remove(filepath.Join(kept, file)); rmErr != nil {
					return nil, nil, rmErr
				}
			}
			notes = append(notes, fmt.Sprintf("%s is not in this folder: nothing of it is kept", file))
			continue
		}
		text := string(raw)
		if err := atomicWrite(filepath.Join(kept, file), scrub(text)); err != nil {
			return nil, nil, err
		}
		names = append(names, file)
		if file == "RETRO.md" && !HasAction(text) {
			notes = append(notes, "RETRO.md has no action: when the retrospective is run later, run this again and the copy is made anew")
		}
	}

	var metricsOut string
	var metricsErr error
	if opts.Metrics == nil {
		metricsErr = errors.New("factory metrics runner not configured")
	} else {
		metricsOut, metricsErr = opts.Metrics(ctx, root)
	}
	if metricsErr != nil {
		if _, lerr := os.Lstat(filepath.Join(kept, "numbers.txt")); lerr == nil {
			if rmErr := os.Remove(filepath.Join(kept, "numbers.txt")); rmErr != nil {
				return nil, nil, rmErr
			}
		}
		why := lastNonEmptyLine(metricsErr.Error())
		if why == "" {
			why = metricsErr.Error()
		}
		why = truncateRunes(why, 160)
		notes = append(notes, fmt.Sprintf("numbers.txt was not kept: factory metrics failed (%s)", why))
	} else {
		if err := atomicWrite(filepath.Join(kept, "numbers.txt"), scrub(metricsOut)); err != nil {
			return nil, nil, err
		}
		names = append(names, "numbers.txt")
	}

	return names, notes, nil
}

func atomicWrite(path, text string) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".new.*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.WriteString(text); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func evalOrKeep(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return p
}

func evalOrClean(p string) string {
	if resolved, err := filepath.EvalSymlinks(p); err == nil {
		return resolved
	}
	return filepath.Clean(p)
}

func lastNonEmptyLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if s := strings.TrimSpace(lines[i]); s != "" {
			return s
		}
	}
	return ""
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max])
}
