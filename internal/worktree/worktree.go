// Package worktree creates, updates, and lists git worktrees under <factory>/wt.
package worktree

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// MainOptions configures creating or updating wt/<repo>/_main.
type MainOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Base     string // empty: remote HEAD, else <remote>/main
	Stdout   io.Writer
}

// AddOptions configures creating wt/<repo>/<feature>.
type AddOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Feature  string
	Base     string
	Branch   string // empty: [<BRANCH_PREFIX>/]<feature>
	Stdout   io.Writer
}

// IntegrationOptions configures creating wt/<repo>/_integration.
type IntegrationOptions struct {
	Factory  string
	Repo     string
	Checkout string
	Base     string
	Branch   string // empty: [<BRANCH_PREFIX>/]integration-<slug(ROUND)>
	Stdout   io.Writer
}

// ValidPathSegment reports whether s is a safe single path segment:
// non-empty, not "." or "..", not starting with "-", and containing no "/", "\", or NUL.
func ValidPathSegment(s string) bool {
	if s == "" || s == "." || s == ".." || strings.HasPrefix(s, "-") {
		return false
	}
	if strings.ContainsAny(s, "/\\\x00") {
		return false
	}
	return true
}

// ValidOptionValue reports whether s is a safe non-empty git option value:
// non-empty, not starting with "-", and containing no NUL byte.
func ValidOptionValue(s string) bool {
	if s == "" || strings.HasPrefix(s, "-") || strings.ContainsRune(s, 0) {
		return false
	}
	return true
}

// Slug converts s to ASCII lowercase, collapses each maximal run of bytes
// outside [a-z0-9._-] to '-', and strips leading and trailing '-'.
func Slug(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inBad := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-' {
			b.WriteByte(c)
			inBad = false
		} else if !inBad {
			b.WriteByte('-')
			inBad = true
		}
	}
	return strings.Trim(b.String(), "-")
}

type settings struct {
	remote       string
	branchPrefix string
	roundName    string
}

func validateFactory(factoryDir string) (string, error) {
	if factoryDir == "" {
		return "", fmt.Errorf("factory folder is empty")
	}
	info, err := os.Stat(factoryDir)
	if err != nil {
		return "", fmt.Errorf("factory folder %s does not exist: %w", factoryDir, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("factory folder %s is not a directory", factoryDir)
	}
	abs, err := filepath.Abs(factoryDir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve factory folder %s: %w", factoryDir, err)
	}
	return abs, nil
}

func readSettings(absFactory string) (settings, error) {
	f := &round.Folder{Dir: absFactory}
	remote := f.Setting("REMOTE")
	if remote == "" {
		remote = "origin"
	}
	if strings.HasPrefix(remote, "-") || strings.ContainsRune(remote, 0) {
		return settings{}, fmt.Errorf("invalid REMOTE %q in factory.env", remote)
	}
	prefix := f.Setting("BRANCH_PREFIX")
	if prefix != "" && (strings.HasPrefix(prefix, "-") || strings.ContainsRune(prefix, 0)) {
		return settings{}, fmt.Errorf("invalid BRANCH_PREFIX %q in factory.env", prefix)
	}
	roundName := f.Setting("ROUND")
	if roundName == "" {
		roundName = "round"
	}
	return settings{
		remote:       remote,
		branchPrefix: prefix,
		roundName:    roundName,
	}, nil
}

func prepareCheckout(ctx context.Context, checkout, remote, explicitBase string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !git.IsGitDir(checkout) {
		return "", fmt.Errorf("%s is not a git checkout", checkout)
	}
	if err := git.Fetch(ctx, checkout, remote); err != nil {
		return "", fmt.Errorf("could not fetch %s in %s: %w", remote, checkout, err)
	}
	base := explicitBase
	if base == "" {
		ref, err := git.SymbolicRefShort(checkout, "refs/remotes/"+remote+"/HEAD")
		if err == nil && ref != "" {
			base = ref
		} else if err == nil || errors.Is(err, git.ErrNotFound) {
			base = remote + "/main"
		} else {
			return "", fmt.Errorf("could not determine base ref in %s: %w", checkout, err)
		}
	}
	if _, err := git.Resolve(checkout, base); err != nil {
		return "", fmt.Errorf("cannot resolve base %s in %s: %w", base, checkout, err)
	}
	return base, nil
}

func isWorktreeTop(dir string) bool {
	top, err := git.TopLevelNoLocks(dir)
	if err != nil {
		return false
	}
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	realTop, err := filepath.EvalSymlinks(top)
	if err != nil {
		return false
	}
	return realDir == realTop
}

func newBranchWorktree(ctx context.Context, checkout, remote, dst, branch, base string) (string, error) {
	if _, err := os.Lstat(dst); err == nil {
		return "", fmt.Errorf("%s already exists", dst)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("cannot inspect %s: %w", dst, err)
	}
	localExists, err := git.RefExists(checkout, "refs/heads/"+branch)
	if err != nil {
		return "", fmt.Errorf("could not check branch %s in %s: %w", branch, checkout, err)
	}
	if localExists {
		return "", fmt.Errorf("branch %s already exists in %s: choose another name with --branch", branch, checkout)
	}
	remoteExists, err := git.RemoteBranchExists(ctx, checkout, remote, branch)
	if err != nil {
		return "", fmt.Errorf("could not check branch %s on %s: %w", branch, remote, err)
	}
	if remoteExists {
		return "", fmt.Errorf("branch %s already exists on %s: choose another name with --branch", branch, remote)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", fmt.Errorf("cannot create directory for %s: %w", dst, err)
	}
	if err := git.WorktreeAddBranch(checkout, branch, dst, base); err != nil {
		return "", err
	}
	short, err := git.ShortHead(dst)
	if err != nil {
		return "", err
	}
	return short, nil
}

// Main creates or updates the detached worktree at <factory>/wt/<repo>/_main.
func Main(ctx context.Context, opts MainOptions) error {
	if !ValidPathSegment(opts.Repo) {
		return fmt.Errorf("invalid repo name %q", opts.Repo)
	}
	if opts.Base != "" && !ValidOptionValue(opts.Base) {
		return fmt.Errorf("invalid --base %q", opts.Base)
	}
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	cfg, err := readSettings(absFactory)
	if err != nil {
		return err
	}
	base, err := prepareCheckout(ctx, opts.Checkout, cfg.remote, opts.Base)
	if err != nil {
		return err
	}
	dst := filepath.Join(absFactory, "wt", opts.Repo, "_main")
	info, err := os.Lstat(dst)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fmt.Errorf("cannot create directory for %s: %w", dst, err)
		}
		if err := git.WorktreeAddDetached(opts.Checkout, dst, base); err != nil {
			return err
		}
	} else if err != nil {
		return fmt.Errorf("cannot inspect %s: %w", dst, err)
	} else {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink, not a git worktree", dst)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a directory", dst)
		}
		if !isWorktreeTop(dst) {
			return fmt.Errorf("%s is not a git worktree", dst)
		}
		if err := git.CheckoutDetached(dst, base); err != nil {
			return err
		}
	}
	short, err := git.ShortHead(dst)
	if err != nil {
		return err
	}
	out := opts.Stdout
	if out == nil {
		out = io.Discard
	}
	_, err = fmt.Fprintf(out, "worktree: %s at %s (%s, detached; nobody works here)\n", dst, short, base)
	return err
}

// Add creates a worktree at <factory>/wt/<repo>/<feature> on a new untracked branch.
func Add(ctx context.Context, opts AddOptions) error {
	if !ValidPathSegment(opts.Repo) {
		return fmt.Errorf("invalid repo name %q", opts.Repo)
	}
	if !ValidPathSegment(opts.Feature) {
		return fmt.Errorf("invalid feature name %q", opts.Feature)
	}
	if opts.Base != "" && !ValidOptionValue(opts.Base) {
		return fmt.Errorf("invalid --base %q", opts.Base)
	}
	if opts.Branch != "" && !ValidOptionValue(opts.Branch) {
		return fmt.Errorf("invalid --branch %q", opts.Branch)
	}
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	cfg, err := readSettings(absFactory)
	if err != nil {
		return err
	}
	base, err := prepareCheckout(ctx, opts.Checkout, cfg.remote, opts.Base)
	if err != nil {
		return err
	}
	branch := opts.Branch
	if branch == "" {
		if cfg.branchPrefix != "" {
			branch = cfg.branchPrefix + "/" + opts.Feature
		} else {
			branch = opts.Feature
		}
	}
	dst := filepath.Join(absFactory, "wt", opts.Repo, opts.Feature)
	short, err := newBranchWorktree(ctx, opts.Checkout, cfg.remote, dst, branch, base)
	if err != nil {
		return err
	}
	out := opts.Stdout
	if out == nil {
		out = io.Discard
	}
	_, err = fmt.Fprintf(out, "worktree: %s on %s from %s (%s)\n", dst, branch, base, short)
	return err
}

// Integration creates a worktree at <factory>/wt/<repo>/_integration on a new untracked local branch.
func Integration(ctx context.Context, opts IntegrationOptions) error {
	if !ValidPathSegment(opts.Repo) {
		return fmt.Errorf("invalid repo name %q", opts.Repo)
	}
	if opts.Base != "" && !ValidOptionValue(opts.Base) {
		return fmt.Errorf("invalid --base %q", opts.Base)
	}
	if opts.Branch != "" && !ValidOptionValue(opts.Branch) {
		return fmt.Errorf("invalid --branch %q", opts.Branch)
	}
	absFactory, err := validateFactory(opts.Factory)
	if err != nil {
		return err
	}
	cfg, err := readSettings(absFactory)
	if err != nil {
		return err
	}
	branch := opts.Branch
	if branch == "" {
		s := Slug(cfg.roundName)
		if s == "" {
			return fmt.Errorf("ROUND %q in factory.env produces an empty slug: choose a branch name with --branch", cfg.roundName)
		}
		if cfg.branchPrefix != "" {
			branch = cfg.branchPrefix + "/integration-" + s
		} else {
			branch = "integration-" + s
		}
	}
	base, err := prepareCheckout(ctx, opts.Checkout, cfg.remote, opts.Base)
	if err != nil {
		return err
	}
	dst := filepath.Join(absFactory, "wt", opts.Repo, "_integration")
	short, err := newBranchWorktree(ctx, opts.Checkout, cfg.remote, dst, branch, base)
	if err != nil {
		return err
	}
	out := opts.Stdout
	if out == nil {
		out = io.Discard
	}
	_, err = fmt.Fprintf(out, "worktree: %s on %s from %s (%s); local only, never push it\n", dst, branch, base, short)
	return err
}
