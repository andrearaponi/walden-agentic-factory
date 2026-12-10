package checks

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/walden"
)

// ErrGoUnavailable reports that the go binary could not be found to install a pinned Walden version.
var ErrGoUnavailable = errors.New("go is not installed")

var workflowPinRe = regexp.MustCompile(`[A-Za-z0-9._/-]+/cmd/walden@[A-Za-z0-9._-]+`)

// Installer installs a pinned Walden module into gobin, writing installer stderr to logPath.
type Installer interface {
	Install(ctx context.Context, pkg, gobin, logPath string) error
}

// GoInstaller installs Walden via `go install` with GOBIN and GOFLAGS=-mod=mod.
type GoInstaller struct {
	GoPath string    // empty: exec.LookPath("go")
	Notice io.Writer // optional: prints install notice to stderr once go is found
}

// Install resolves go, creates gobin, runs `go install <pkg>`, and verifies <gobin>/walden.
func (g GoInstaller) Install(ctx context.Context, pkg, gobin, logPath string) error {
	goBin := g.GoPath
	if goBin == "" {
		found, err := exec.LookPath("go")
		if err != nil {
			return ErrGoUnavailable
		}
		goBin = found
	} else if !isExecutableFile(goBin) {
		return ErrGoUnavailable
	}

	if err := os.MkdirAll(gobin, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return err
	}
	if g.Notice != nil {
		fmt.Fprintf(g.Notice, "factory validate-ci: installing %s in %s\n", pkg, gobin)
	}
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	defer logFile.Close()

	cmd := exec.CommandContext(ctx, goBin, "install", pkg)
	env := withEnvVar(os.Environ(), "GOBIN", gobin)
	env = withEnvVar(env, "GOFLAGS", "-mod=mod")
	cmd.Env = env
	cmd.Stdout = io.Discard
	cmd.Stderr = logFile
	if err := cmd.Run(); err != nil {
		return err
	}
	if !isExecutableFile(filepath.Join(gobin, "walden")) {
		return fmt.Errorf("walden binary not created in %s", gobin)
	}
	return nil
}

// ValidateCIOptions configures a CI-version Walden validation run.
type ValidateCIOptions struct {
	Factory   string        // factory folder path (normalized via filepath.Abs)
	Worktree  string        // target worktree directory
	Version   string        // optional validated explicit version override
	Walden    walden.Client // nil: walden.CLI{}
	Installer Installer     // nil: GoInstaller{Notice: Stderr}
	Stdout    io.Writer
	Stderr    io.Writer
}

// ValidateCI validates every spec directory under <Worktree>/.walden/specs
// using the Walden version pinned by <Worktree>/.github/workflows (or PATH fallback).
func ValidateCI(ctx context.Context, opts ValidateCIOptions) int {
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
	installer := opts.Installer
	if installer == nil {
		installer = GoInstaller{Notice: stderr}
	}

	// Step 1: entry validation before checking .walden/specs or workflows.
	if opts.Version != "" && !ValidVersion(opts.Version) {
		fmt.Fprintf(stderr, "factory validate-ci: invalid version %q\n", opts.Version)
		return 2
	}
	if opts.Worktree == "" {
		fmt.Fprintln(stderr, "factory validate-ci: missing worktree path")
		return 2
	}
	wtInfo, err := os.Stat(opts.Worktree)
	if err != nil || !wtInfo.IsDir() {
		fmt.Fprintf(stderr, "factory validate-ci: no directory %s\n", opts.Worktree)
		return 2
	}
	specsDir := filepath.Join(opts.Worktree, ".walden", "specs")
	specsInfo, err := os.Stat(specsDir)
	if err != nil || !specsInfo.IsDir() {
		fmt.Fprintf(stdout, "factory validate-ci: no .walden/specs in %s: nothing to validate\n", opts.Worktree)
		return 0
	}

	absFactory, err := filepath.Abs(opts.Factory)
	if err != nil {
		absFactory = opts.Factory
	}

	// Step 2: workflow pin discovery in sorted lexical relative-path order.
	module, pinnedVer := discoverWorkflowPin(filepath.Join(opts.Worktree, ".github", "workflows"))
	ver := ""
	if module != "" {
		ver = pinnedVer
		if opts.Version != "" {
			ver = opts.Version
		}
	}

	// Step 3: binary resolution (cached tools/walden-<ver>/walden -> install -> PATH fallback).
	bin := ""
	if module != "" && ver != "" {
		toolsDir := filepath.Join(absFactory, "tools", "walden-"+ver)
		candidate := filepath.Join(toolsDir, "walden")
		logPath := filepath.Join(absFactory, "tools", "walden-"+ver+".log")
		if isExecutableFile(candidate) {
			bin = candidate
		} else {
			instErr := installer.Install(ctx, module+"@"+ver, toolsDir, logPath)
			if instErr == nil && isExecutableFile(candidate) {
				bin = candidate
			} else if errors.Is(instErr, ErrGoUnavailable) {
				fmt.Fprintln(stderr, "factory validate-ci: go is not installed, cannot install the CI's version")
			} else {
				fmt.Fprintf(stderr, "factory validate-ci: go install failed, see tools/walden-%s.log\n", ver)
			}
		}
	}

	if bin == "" {
		pathBin, err := waldenClient.LookPath()
		if err != nil {
			fmt.Fprintln(stderr, "factory validate-ci: no walden binary available")
			return 2
		}
		bin = pathBin
		verLine, _ := waldenClient.Version(ctx, bin)
		fmt.Fprintf(stderr, "factory validate-ci: NOT the CI's version: using %s (%s)\n", bin, verLine)
	}

	// Step 4: validate every non-dot directory in .walden/specs/ in sorted lexical order.
	entries, err := os.ReadDir(specsDir)
	if err != nil {
		fmt.Fprintf(stderr, "factory validate-ci: cannot read %s: %v\n", specsDir, err)
		return 2
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	okCount := 0
	badCount := 0
	var failed []string
	for _, name := range names {
		if strings.HasPrefix(name, ".") {
			continue
		}
		info, statErr := os.Stat(filepath.Join(specsDir, name))
		if statErr != nil || !info.IsDir() {
			continue
		}
		if strings.HasPrefix(name, "-") {
			badCount++
			failed = append(failed, name)
			fmt.Fprintf(stdout, "--- %s:\ninvalid feature directory name %q\n", name, name)
			continue
		}
		out, ok, valErr := waldenClient.Validate(ctx, bin, opts.Worktree, name)
		if valErr != nil {
			badCount++
			failed = append(failed, name)
			fmt.Fprintf(stdout, "--- %s:\n%v\n", name, valErr)
			continue
		}
		if !ok {
			badCount++
			failed = append(failed, name)
			fmt.Fprintf(stdout, "--- %s:\n%s\n", name, firstLines(out, 12))
			continue
		}
		okCount++
	}

	// Step 5: summary.
	shortHead, err := git.ShortHead(opts.Worktree)
	if err != nil || shortHead == "" {
		shortHead = "?"
	}
	verLine, _ := waldenClient.Version(ctx, bin)
	failedNote := ""
	if len(failed) > 0 {
		failedNote = " (" + strings.Join(failed, " ") + ")"
	}
	fmt.Fprintf(stdout, "factory validate-ci: %s @ %s with %s: %d valid, %d invalid%s\n",
		opts.Worktree, shortHead, verLine, okCount, badCount, failedNote)
	if badCount > 0 {
		return 1
	}
	return 0
}

func discoverWorkflowPin(workflowsDir string) (module, ver string) {
	info, err := os.Stat(workflowsDir)
	if err != nil || !info.IsDir() {
		return "", ""
	}
	var relPaths []string
	_ = filepath.WalkDir(workflowsDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		fi, statErr := os.Stat(p)
		if statErr != nil || !fi.Mode().IsRegular() {
			return nil
		}
		rel, relErr := filepath.Rel(workflowsDir, p)
		if relErr != nil {
			return nil
		}
		relPaths = append(relPaths, filepath.ToSlash(rel))
		return nil
	})
	sort.Strings(relPaths)

	for _, rel := range relPaths {
		data, readErr := os.ReadFile(filepath.Join(workflowsDir, filepath.FromSlash(rel)))
		if readErr != nil {
			continue
		}
		match := workflowPinRe.Find(data)
		if len(match) == 0 {
			continue
		}
		mod, pinned, ok := strings.Cut(string(match), "@")
		if !ok || strings.HasPrefix(mod, "-") || !ValidVersion(pinned) {
			return "", ""
		}
		return mod, pinned
	}
	return "", ""
}

func isExecutableFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0o111 != 0
}

func firstLines(s string, maxLines int) string {
	trimmed := strings.TrimSuffix(s, "\n")
	if trimmed == "" {
		return ""
	}
	lines := strings.Split(trimmed, "\n")
	if len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return strings.Join(lines, "\n")
}
