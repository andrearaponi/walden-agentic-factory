package checks

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

const tokenNameClass = "A-Za-z0-9_.-"

var (
	failFeatureRe  = regexp.MustCompile(`^- ([^:]+): .*=FAIL`)
	worktreeFailRe = regexp.MustCompile(`^- worktree: [0-9]`)
)

// PreflightOptions configures a delivery preflight check.
type PreflightOptions struct {
	Factory  string           // factory folder path (normalized via filepath.Abs)
	Worktree string           // target worktree directory
	Features []string         // validated feature names (mutually exclusive with All)
	All      bool             // --all
	Walden   walden.Client    // nil: walden.CLI{}
	Home     string           // empty: os.Getenv("HOME")
	User     string           // empty: os.Getenv("USER"), fallback user.Current().Username
	Now      func() time.Time // nil: time.Now
	Stdout   io.Writer
	Stderr   io.Writer
}

// Preflight checks clean worktree, forbidden local paths, Walden release
// evidence, and factory checks/*.delivery.sh scripts. It appends one
// delivery.preflight spool span when telemetry is enabled and returns
// 0 (pass), 1 (refused), or 2 (could not check).
func Preflight(ctx context.Context, opts PreflightOptions) (exitCode int) {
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
	waldenClient := opts.Walden
	if waldenClient == nil {
		waldenClient = walden.CLI{}
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	// Step 1: entry validation BEFORE arming telemetry (rejected args emit zero spans).
	if opts.Worktree == "" {
		fmt.Fprintln(stderr, "factory preflight: missing worktree path")
		return 2
	}
	if opts.All && len(opts.Features) > 0 {
		fmt.Fprintln(stderr, "factory preflight: name the features, or give --all for the whole repository")
		return 2
	}
	for _, feat := range opts.Features {
		if !ValidFeatureName(feat) {
			fmt.Fprintf(stderr, "factory preflight: invalid feature name %q\n", feat)
			return 2
		}
	}

	absFactory, err := filepath.Abs(opts.Factory)
	if err != nil {
		absFactory = opts.Factory
	}
	realFactory, err := filepath.EvalSymlinks(absFactory)
	if err != nil {
		realFactory = absFactory
	}

	// Arm delivery.preflight telemetry span.
	start := nowFn()
	var (
		top      string
		fullHead string
		findings int
	)
	featuresAttr := ""
	if opts.All {
		featuresAttr = "--all"
	} else if len(opts.Features) > 0 {
		featuresAttr = strings.Join(opts.Features, " ")
	}
	defer func() {
		status := "error"
		outcome := "unchecked"
		switch exitCode {
		case 0:
			status = "ok"
			outcome = "passed"
		case 1:
			outcome = "refused"
		}
		item := ItemOfWorktree(absFactory, realFactory, top)
		attrs := map[string]any{
			"exit_code":         exitCode,
			"delivery.outcome":  outcome,
			"delivery.findings": findings,
			"delivery.features": featuresAttr,
			"worktree":          top,
			"commit_sha":        fullHead,
		}
		EmitSpan(absFactory, Span{
			Name:   "delivery.preflight",
			Start:  start,
			End:    nowFn(),
			Status: status,
			Item:   item,
			Attrs:  attrs,
		}, stderr)
	}()

	// Step 2: worktree validation.
	info, err := os.Stat(opts.Worktree)
	if err != nil || !info.IsDir() {
		fmt.Fprintf(stderr, "factory preflight: no directory %s\n", opts.Worktree)
		return 2
	}
	top, err = git.TopLevel(opts.Worktree)
	if err != nil {
		fmt.Fprintf(stderr, "factory preflight: %s is not in a git worktree\n", opts.Worktree)
		return 2
	}
	headShort, err := git.ShortHead(top)
	if err != nil {
		fmt.Fprintf(stderr, "factory preflight: %s has no commit\n", top)
		return 2
	}
	fullHead, err = git.Head(top)
	if err != nil {
		fmt.Fprintf(stderr, "factory preflight: %s has no commit\n", top)
		return 2
	}

	refuse := func(msg string) {
		findings++
		fmt.Fprintf(stdout, "REFUSED %s\n", msg)
	}

	// Step 3: clean worktree check.
	dirty, err := git.StatusPorcelain(top)
	if err != nil {
		fmt.Fprintf(stderr, "factory preflight: git status failed: %v\n", err)
		return 2
	}
	if len(dirty) > 0 {
		refuse(fmt.Sprintf("uncommitted: %d path(s) differ from the head. Commit them or remove them: Walden counts each as a change", len(dirty)))
		limit := len(dirty)
		if limit > 8 {
			limit = 8
		}
		for _, line := range dirty[:limit] {
			writeDetail(stdout, line)
		}
	}

	// Step 4: local-path scan in tracked files.
	tracked, err := git.TrackedFiles(top)
	if err != nil {
		fmt.Fprintf(stderr, "factory preflight: git ls-files failed: %v\n", err)
		return 2
	}
	hits := scanLocalPaths(top, tracked, absFactory, realFactory, opts.Home, opts.User)
	if len(hits) > 0 {
		refuse(fmt.Sprintf("local paths: %d line(s) of tracked files name this machine or this factory. Write what a reader on another machine can run: the repository's own command, a variable, a relative path", len(hits)))
		limit := len(hits)
		if limit > 20 {
			limit = 20
		}
		for _, hit := range hits[:limit] {
			writeDetail(stdout, hit)
		}
		if len(hits) > 20 {
			fmt.Fprintln(stdout, "  …")
		}
	}

	// Step 5: Walden evidence.
	checked := "the evidence was not checked: no feature named"
	hasSpecs := hasSpecFeatureDir(top)
	if opts.All && !hasSpecs {
		checked = "no Walden feature in this repository"
	} else if opts.All || len(opts.Features) > 0 {
		if _, err := waldenClient.LookPath(); err != nil {
			fmt.Fprintln(stderr, "factory preflight: no walden in PATH: the evidence cannot be checked")
			return 2
		}
		targets := opts.Features
		if opts.All {
			targets = []string{""}
		}
		var good []string
		for _, feat := range targets {
			out, ok, rcErr := waldenClient.ReleaseCheck(ctx, top, feat)
			if rcErr != nil {
				fmt.Fprintf(stderr, "factory preflight: walden release check failed: %v\n", rcErr)
				return 2
			}
			if ok {
				if feat == "" {
					good = append(good, "the repository")
				} else {
					good = append(good, feat)
				}
				continue
			}
			label := feat
			if label == "" {
				label = "of the repository"
			}
			summary := extractSummaryLine(out)
			refuse(fmt.Sprintf("evidence: walden release check %s: %s", label, summary))
			outLines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			var stale []string
			hasList := false
			for _, line := range outLines {
				if strings.HasPrefix(line, "- ") {
					hasList = true
				}
				if m := failFeatureRe.FindStringSubmatch(line); len(m) == 2 {
					stale = append(stale, m[1])
					writeDetail(stdout, line)
				} else if worktreeFailRe.MatchString(line) {
					writeDetail(stdout, line)
				}
			}
			if !hasList {
				limit := len(outLines)
				if limit > 6 {
					limit = 6
				}
				for _, line := range outLines[:limit] {
					writeDetail(stdout, line)
				}
			}
			for _, name := range stale {
				writeAfterEvidence(stdout, top, name)
			}
			fmt.Fprintln(stdout, "  Evidence is the last commit of a head: commit everything else, then `walden verify <feature>` through the lock, and commit what it writes.")
		}
		if len(good) > 0 {
			checked = "walden release check: RELEASABLE for " + strings.Join(good, " ")
		} else {
			checked = "walden release check: RELEASABLE for nothing"
		}
	}

	// Step 6: factory delivery checks (checks/*.delivery.sh).
	posArgs := opts.Features
	if opts.All {
		posArgs = []string{"--all"}
	}
	passedChecks, uncheckedChecks, delivFindings := runDeliveryChecks(ctx, absFactory, top, posArgs, stdout, stderr)
	findings += delivFindings

	// Step 7: final summary and exit-code precedence (refusal 1 > unchecked 2 > pass 0).
	if findings > 0 {
		fmt.Fprintf(stdout, "factory preflight: %s @ %s: REFUSED, %d finding(s)\n", top, headShort, findings)
		return 1
	}
	if len(uncheckedChecks) > 0 {
		fmt.Fprintf(stdout, "factory preflight: %s @ %s: not checked. Fix in checks/ of the factory: %s\n",
			top, headShort, strings.Join(uncheckedChecks, " "))
		return 2
	}
	extra := ""
	if len(passedChecks) > 0 {
		extra = "; checks of this factory: " + strings.Join(passedChecks, " ")
	}
	fmt.Fprintf(stdout, "factory preflight: %s @ %s: no local path in %d tracked files; %s%s\n",
		top, headShort, len(tracked), checked, extra)
	return 0
}

func scanLocalPaths(top string, tracked []string, absFactory, realFactory, homeOpt, userOpt string) []string {
	trackedSet := make(map[string]bool, len(tracked))
	hasCmdFactory := false
	for _, rel := range tracked {
		trackedSet[rel] = true
		if rel == "cmd/factory" || strings.HasPrefix(rel, "cmd/factory/") {
			hasCmdFactory = true
		}
	}
	isSkill := trackedSet["scripts/factory-init.sh"] || (trackedSet["SKILL.md"] && hasCmdFactory)

	home := homeOpt
	if home == "" {
		home = os.Getenv("HOME")
	}
	curUser := userOpt
	if curUser == "" {
		curUser = os.Getenv("USER")
	}
	if curUser == "" {
		if u, err := user.Current(); err == nil {
			curUser = u.Username
		}
	}

	var needles [][]byte
	seenNeedle := make(map[string]bool)
	for _, p := range []string{home, absFactory, realFactory} {
		if p != "" && p != "/" && !seenNeedle[p] {
			seenNeedle[p] = true
			needles = append(needles, []byte(p))
		}
	}

	var patterns []*regexp.Regexp
	if absFactory != "" && absFactory != "/" {
		base := filepath.Base(absFactory)
		if base != "" && base != "." && base != "/" {
			patterns = append(patterns, regexp.MustCompile(`(^|[^`+tokenNameClass+`])`+regexp.QuoteMeta(base)+`/`))
		}
	}
	if curUser != "" {
		patterns = append(patterns, regexp.MustCompile(`/(Users|home)/`+regexp.QuoteMeta(curUser)+`([^`+tokenNameClass+`]|$)`))
	}

	if entries, err := os.ReadDir(filepath.Join(absFactory, "bin")); err == nil {
		var escaped []string
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			info, statErr := os.Stat(filepath.Join(absFactory, "bin", name))
			if statErr != nil || !info.Mode().IsRegular() {
				continue
			}
			if trackedSet["bin/"+name] {
				continue
			}
			if isSkill && trackedSet["scripts/"+name] {
				continue
			}
			if isSkill && name == "factory" && hasCmdFactory {
				continue
			}
			escaped = append(escaped, regexp.QuoteMeta(name))
		}
		if len(escaped) > 0 {
			sort.Strings(escaped)
			patterns = append(patterns, regexp.MustCompile(`(^|[^`+tokenNameClass+`])bin/(`+strings.Join(escaped, "|")+`)([^`+tokenNameClass+`]|$)`))
		}
	}

	var hits []string
	for _, rel := range tracked {
		full := filepath.Join(top, filepath.FromSlash(rel))
		info, err := os.Lstat(full)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		data, err := os.ReadFile(full)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		lines := bytes.Split(data, []byte{'\n'})
		if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
			lines = lines[:len(lines)-1]
		}
		for idx, rawLine := range lines {
			lineBytes := bytes.TrimSuffix(rawLine, []byte{'\r'})
			matched := false
			for _, needle := range needles {
				if bytes.Contains(lineBytes, needle) {
					matched = true
					break
				}
			}
			if !matched {
				for _, pat := range patterns {
					if pat.Match(lineBytes) {
						matched = true
						break
					}
				}
			}
			if matched {
				hits = append(hits, fmt.Sprintf("%s:%d:%s", rel, idx+1, string(lineBytes)))
			}
		}
	}
	sort.Strings(hits)
	return hits
}

func hasSpecFeatureDir(top string) bool {
	entries, err := os.ReadDir(filepath.Join(top, ".walden", "specs"))
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.IsDir() {
			return true
		}
		if info, statErr := os.Stat(filepath.Join(top, ".walden", "specs", e.Name())); statErr == nil && info.IsDir() {
			return true
		}
	}
	return false
}

func extractSummaryLine(out string) string {
	for _, line := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(line, "Summary: "); ok {
			return rest
		}
	}
	return ""
}

func writeAfterEvidence(w io.Writer, top, feature string) {
	evRel := ".walden/evidence/" + feature + ".json"
	last, err := git.LastCommitForPath(top, evRel)
	if err != nil || last == "" {
		return
	}
	count, err := git.RevListCount(top, last, "HEAD")
	if err != nil {
		count = 0
	}
	changed, err := git.DiffNamesExcluding(top, last, "HEAD", ".walden/evidence")
	if err != nil || len(changed) == 0 {
		return
	}
	shown := changed
	if len(shown) > 5 {
		shown = shown[:5]
	}
	line := fmt.Sprintf("  %s: its evidence is of %s; %d commit(s) after it changed %d file(s): %s",
		feature, last, count, len(changed), strings.Join(shown, " "))
	fmt.Fprintln(w, cutBytes(line, 260))
}

func writeDetail(w io.Writer, line string) {
	fmt.Fprintln(w, cutBytes("  "+line, 220))
}

func cutBytes(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	return s[:maxBytes]
}
