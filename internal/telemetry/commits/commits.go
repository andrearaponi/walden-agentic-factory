// Package commits implements the git commit discovery telemetry Source
// (Order=15) for factory.git.commit logs, derived factory.code.* counters,
// and state/telemetry/commits.txt persistence.
package commits

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const (
	// CommitLimit caps rev-list and log per worktree, matching 0.6.0 COMMIT_LIMIT.
	CommitLimit       = 1000
	defaultGitTimeout = 30 * time.Second
	maxCommitUnixSec  = math.MaxUint64 / 1_000_000_000
)

func init() {
	telemetry.RegisterSource(NewSource())
}

// Source scans factory worktrees for unpushed commits and exports
// factory.git.commit logs and derived factory.code.* counters.
type Source struct {
	runGit     func(ctx context.Context, folder string, options, args []string) ([]byte, error)
	gitTimeout time.Duration
}

// NewSource creates a commits Source with the default 30-second git timeout.
func NewSource() *Source {
	return &Source{
		gitTimeout: defaultGitTimeout,
	}
}

// Name returns the unique registered Source name.
func (s *Source) Name() string { return "commits" }

// Order returns 15 (after lifecycle Order=10, before sessions Order=20).
func (s *Source) Order() int { return 15 }

func (s *Source) timeout() time.Duration {
	if s.gitTimeout > 0 {
		return s.gitTimeout
	}
	return defaultGitTimeout
}

func (s *Source) execGit(ctx context.Context, folder string, options, args []string) ([]byte, error) {
	gctx, cancel := context.WithTimeout(ctx, s.timeout())
	defer cancel()
	fn := s.runGit
	if fn == nil {
		fn = defaultRunGit
	}
	return fn(gctx, folder, options, args)
}

func defaultRunGit(ctx context.Context, folder string, options, args []string) ([]byte, error) {
	fullArgs := make([]string, 0, len(options)+2+len(args))
	fullArgs = append(fullArgs, options...)
	fullArgs = append(fullArgs, "-C", folder)
	fullArgs = append(fullArgs, args...)

	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Stdin = nil
	cmd.Stderr = io.Discard
	cmd.Env = cleanGitEnv(os.Environ())
	return cmd.Output()
}

func cleanGitEnv(base []string) []string {
	strip := map[string]bool{
		"GIT_DIR":              true,
		"GIT_WORK_TREE":        true,
		"GIT_INDEX_FILE":       true,
		"GIT_COMMON_DIR":       true,
		"GIT_OBJECT_DIRECTORY": true,
	}
	env := make([]string, 0, len(base)+1)
	for _, kv := range base {
		k, _, _ := strings.Cut(kv, "=")
		if strip[k] {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "GIT_OPTIONAL_LOCKS=0")
}

type gitCommit struct {
	id      string
	merge   bool
	sec     uint64
	subject string
	files   int
	added   int
	deleted int
}

type worktreeData struct {
	folder  string
	top     string
	branch  string
	commits []gitCommit
	own     map[string]bool
}

func evalPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

func worktreeFolders(factoryDir string) []string {
	inside := func(dir string) []string {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return nil
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			n := e.Name()
			if n == "_main" || strings.HasPrefix(n, ".") {
				continue
			}
			names = append(names, n)
		}
		sort.Strings(names)
		out := make([]string, 0, len(names))
		for _, n := range names {
			p := filepath.Join(dir, n)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				out = append(out, p)
			}
		}
		return out
	}

	var folders []string
	for _, repoDir := range inside(filepath.Join(factoryDir, "wt")) {
		folders = append(folders, inside(repoDir)...)
	}
	return folders
}

func isCommitHex(b []byte) bool {
	if len(b) != 40 && len(b) != 64 {
		return false
	}
	for _, c := range b {
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func parseCommitTimestamp(b []byte) (uint64, bool) {
	if len(b) == 0 {
		return 0, false
	}
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	sec, err := strconv.ParseUint(string(b), 10, 64)
	if err != nil || sec > maxCommitUnixSec {
		return 0, false
	}
	return sec, true
}

func parseASCIIDigitsInt(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	for _, c := range b {
		if c < '0' || c > '9' {
			return 0
		}
	}
	n, err := strconv.Atoi(string(b))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func isChunkBoundary(out []byte, idx int) bool {
	if out[idx] != 0x1e {
		return false
	}
	rem := out[idx+1:]
	if len(rem) >= 41 && rem[40] == 0x1f && isCommitHex(rem[:40]) {
		return true
	}
	if len(rem) >= 65 && rem[64] == 0x1f && isCommitHex(rem[:64]) {
		return true
	}
	return false
}

func parseCommits(out []byte) ([]gitCommit, bool) {
	var starts []int
	for i := 0; i < len(out); i++ {
		if isChunkBoundary(out, i) {
			starts = append(starts, i+1)
		}
	}
	commits := make([]gitCommit, 0, len(starts))
	for idx, start := range starts {
		end := len(out)
		if idx+1 < len(starts) {
			end = starts[idx+1] - 1
		}
		chunk := out[start:end]
		lines := bytes.Split(chunk, []byte{'\n'})
		header := bytes.SplitN(lines[0], []byte{0x1f}, 4)
		if len(header) != 4 || !isCommitHex(header[0]) {
			return nil, false
		}
		sec, ok := parseCommitTimestamp(header[2])
		if !ok {
			return nil, false
		}
		files, added, deleted := 0, 0, 0
		for _, line := range lines[1:] {
			parts := bytes.SplitN(line, []byte{'\t'}, 3)
			if len(parts) != 3 {
				continue
			}
			files++
			added += parseASCIIDigitsInt(parts[0])
			deleted += parseASCIIDigitsInt(parts[1])
		}
		commits = append(commits, gitCommit{
			id:      string(header[0]),
			merge:   len(bytes.Fields(header[1])) > 1,
			sec:     sec,
			subject: strings.ToValidUTF8(string(header[3]), "\ufffd"),
			files:   files,
			added:   added,
			deleted: deleted,
		})
	}
	return commits, true
}

func (s *Source) readWorktree(ctx context.Context, folder string) *worktreeData {
	out, err := s.execGit(ctx, folder, nil, []string{"rev-parse", "--show-toplevel", "--symbolic-full-name", "HEAD"})
	if err != nil {
		return nil
	}
	lines := strings.Split(string(out), "\n")
	if len(lines) < 2 {
		return nil
	}
	top := strings.TrimSuffix(lines[0], "\r")
	ref := strings.TrimSuffix(lines[1], "\r")
	if evalPath(top) != evalPath(folder) {
		return nil
	}

	limitArg := fmt.Sprintf("--max-count=%d", CommitLimit)
	ownOut, err := s.execGit(ctx, folder, nil, []string{"rev-list", "--first-parent", limitArg, "HEAD", "--not", "--remotes"})
	if err != nil {
		return nil
	}
	logOut, err := s.execGit(ctx, folder, []string{"-c", "log.showSignature=false"},
		[]string{"log", "--no-color", "--no-renames", limitArg, "--format=%x1e%H%x1f%P%x1f%ct%x1f%s", "--numstat", "HEAD", "--not", "--remotes"})
	if err != nil {
		return nil
	}
	commits, ok := parseCommits(logOut)
	if !ok {
		return nil
	}

	own := map[string]bool{}
	for _, field := range strings.Fields(string(ownOut)) {
		own[field] = true
	}
	branch := ""
	if strings.HasPrefix(ref, "refs/heads/") {
		branch = strings.TrimPrefix(ref, "refs/heads/")
	}
	return &worktreeData{
		folder:  folder,
		top:     top,
		branch:  branch,
		commits: commits,
		own:     own,
	}
}

func loadRecordedCommits(stateDir string) (map[string]bool, bool) {
	raw, err := os.ReadFile(filepath.Join(stateDir, "commits.txt"))
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]bool{}, true
	}
	if err != nil {
		return nil, false
	}
	recorded := map[string]bool{}
	for _, line := range bytes.Split(raw, []byte{'\n'}) {
		if isCommitHex(line) {
			recorded[string(line)] = true
		}
	}
	return recorded, true
}

func appendRecordedCommits(stateDir string, ids []string) error {
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(id)
		b.WriteByte('\n')
	}
	f, err := os.OpenFile(filepath.Join(stateDir, "commits.txt"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, writeErr := f.WriteString(b.String())
	closeErr := f.Close()
	if writeErr != nil {
		return writeErr
	}
	return closeErr
}

func resolveItemAndAgent(realFactory, wtTop string, state *board.State) (itemID, agent string) {
	if state == nil {
		return "", ""
	}
	rel, err := filepath.Rel(realFactory, evalPath(wtTop))
	if err != nil {
		return "", ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 3 || parts[0] != "wt" || parts[1] == "" || parts[2] == "" || strings.HasPrefix(parts[2], "_") {
		return "", ""
	}
	repo := parts[1]
	wantPath := "wt/" + repo + "/" + parts[2]

	for _, it := range state.Items {
		for _, wt := range it.Worktrees {
			if wt.Repo == repo && path.Clean(filepath.ToSlash(wt.Path)) == wantPath {
				itemID = it.ID
				if it.Step != nil {
					tokens := strings.Fields(strings.ReplaceAll(it.Step.Holder, ",", " "))
					if len(tokens) == 1 {
						agent = tokens[0]
					}
				}
				return itemID, agent
			}
		}
	}
	return "", ""
}

func buildCommitRecord(c gitCommit, wt *worktreeData, item, agent string) telemetry.Record {
	attrs := map[string]any{
		"event.name":            "factory.git.commit",
		"vcs.ref.head.revision": c.id,
		"worktree":              wt.top,
		"factory.git.merge":     c.merge,
	}
	if wt.branch != "" {
		attrs["vcs.ref.head.name"] = wt.branch
	}
	if !c.merge {
		attrs["factory.git.files_changed"] = c.files
		attrs["factory.git.lines_added"] = c.added
		attrs["factory.git.lines_deleted"] = c.deleted
	}
	if item != "" {
		attrs["factory.item.id"] = item
	}
	if agent != "" {
		attrs["agent.name"] = agent
	}

	var content map[string]any
	if c.subject != "" {
		content = map[string]any{"factory.git.subject": c.subject}
	}

	return telemetry.Record{
		Kind:     "log",
		TimeNano: c.sec * 1_000_000_000,
		Severity: "INFO",
		Body:     "commit " + c.id[:12],
		Item:     item,
		Attrs:    attrs,
		Content:  content,
	}
}

// Export scans <factory>/wt/<repo>/<name> for new unpushed commits and exports
// them as factory.git.commit logs plus derived factory.code.* counters.
func (s *Source) Export(ctx context.Context, pass *telemetry.ExportContext, final bool) error {
	folders := worktreeFolders(pass.Config.Factory)
	if len(folders) == 0 {
		return nil
	}
	recorded, ok := loadRecordedCommits(pass.StateDir)
	if !ok {
		return nil
	}

	worktrees := make([]*worktreeData, 0, len(folders))
	for _, folder := range folders {
		if wt := s.readWorktree(ctx, folder); wt != nil {
			worktrees = append(worktrees, wt)
		}
	}
	if len(worktrees) == 0 {
		return nil
	}

	owner := map[string]*worktreeData{}
	for _, ownOnly := range []bool{true, false} {
		for _, wt := range worktrees {
			for _, c := range wt.commits {
				if ownOnly && !wt.own[c.id] {
					continue
				}
				if _, exists := owner[c.id]; !exists {
					owner[c.id] = wt
				}
			}
		}
	}

	var state *board.State
	if snap, err := (&round.Folder{Dir: pass.Config.Factory, RealDir: pass.Config.RealFactory}).ReadLog(); err == nil && snap != nil {
		state = snap.State
	}

	var records []telemetry.Record
	var ids []string
	for _, wt := range worktrees {
		item, agent := resolveItemAndAgent(pass.Config.RealFactory, wt.top, state)
		for i := len(wt.commits) - 1; i >= 0; i-- {
			c := wt.commits[i]
			if owner[c.id] != wt || recorded[c.id] {
				continue
			}
			records = append(records, buildCommitRecord(c, wt, item, agent))
			ids = append(ids, c.id)
		}
	}
	if len(records) == 0 {
		return nil
	}

	// Chunk by both BatchRecords (500) and BatchBytes (4 MiB UTF-8 subject weight capped at MaxText).
	type batch struct {
		recs []telemetry.Record
		ids  []string
	}
	var batches []batch
	curBytes := 0
	for i, rec := range records {
		weight := 0
		if subj, ok := rec.Content["factory.git.subject"].(string); ok {
			weight = len(subj)
			if weight > telemetry.MaxText {
				weight = telemetry.MaxText
			}
		}
		if len(batches) == 0 ||
			len(batches[len(batches)-1].recs) >= telemetry.BatchRecords ||
			(len(batches[len(batches)-1].recs) > 0 && curBytes+weight > telemetry.BatchBytes) {
			batches = append(batches, batch{})
			curBytes = 0
		}
		last := &batches[len(batches)-1]
		last.recs = append(last.recs, rec)
		last.ids = append(last.ids, ids[i])
		curBytes += weight
	}

	for _, b := range batches {
		otlpLogs := make([]telemetry.OTLPLogRecord, 0, len(b.recs))
		for _, rec := range b.recs {
			otlpLogs = append(otlpLogs, telemetry.ToLog(rec, pass.Config))
		}
		if detail := telemetry.Post(ctx, "logs", telemetry.Payload("logs", otlpLogs, pass.Config), pass.Config); detail != "" {
			return errors.New(detail)
		}
		if err := pass.PostDerivedMetrics(ctx, b.recs); err != nil {
			return err
		}
		if err := pass.SaveCursors(); err != nil {
			return err
		}
		if err := appendRecordedCommits(pass.StateDir, b.ids); err != nil {
			return err
		}
		for _, id := range b.ids {
			recorded[id] = true
		}
	}
	return nil
}
