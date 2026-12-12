package closing

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/spool"
)

var reClaudeEncode = regexp.MustCompile(`[^A-Za-z0-9-]`)

func parseOTLPTimeout(raw string) time.Duration {
	s := strings.TrimSpace(raw)
	if s != "" {
		allDigits := true
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			if ms, err := strconv.Atoi(s); err == nil && ms > 0 {
				return time.Duration(ms) * time.Millisecond
			}
		}
	}
	return 10000 * time.Millisecond
}

func daemonHoldsLock(root string) bool {
	lockPath := filepath.Join(root, "state", "telemetry", "daemon.lock")
	f, err := os.OpenFile(lockPath, os.O_RDONLY, 0)
	if err != nil {
		return false
	}
	defer f.Close()

	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
		return true
	}
	if err == nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	}
	return false
}

func expandHome(p string) string {
	home := os.Getenv("HOME")
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func claudeAgents(f *round.Folder) []string {
	members, err := f.Team()
	if err != nil {
		return nil
	}
	var names []string
	for _, m := range members {
		if len(m.Columns) >= 3 && m.Kind == "claude" && m.Name != "" {
			names = append(names, m.Name)
		}
	}
	return names
}

func claudeFolders(f *round.Folder) []string {
	config := os.Getenv("CLAUDE_CONFIG_DIR")
	if config != "" {
		config = expandHome(config)
	} else {
		config = filepath.Join(os.Getenv("HOME"), ".claude")
	}
	projects := filepath.Join(config, "projects")
	paths := []string{f.Dir}
	if f.RealDir != f.Dir {
		paths = append(paths, f.RealDir)
	}
	var folders []string
	for _, p := range paths {
		encoded := reClaudeEncode.ReplaceAllString(p, "-")
		if len(encoded) <= 200 {
			folders = append(folders, filepath.Join(projects, encoded))
			continue
		}
		entries, err := os.ReadDir(projects)
		if err != nil {
			continue
		}
		var matched []string
		prefix := encoded[:200]
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), prefix) {
				matched = append(matched, e.Name())
			}
		}
		sort.Strings(matched)
		for _, name := range matched {
			folders = append(folders, filepath.Join(projects, name))
		}
	}
	return folders
}

type sessionRecord struct {
	modNano int64
	path    string
	ended   bool
}

func openSessions(f *round.Folder, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	want := make(map[string]bool, len(names))
	for _, n := range names {
		want[n] = true
	}
	newest := make(map[string]sessionRecord)

	for _, folder := range claudeFolders(f) {
		entries, err := os.ReadDir(folder)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".jsonl") {
				continue
			}
			p := filepath.Join(folder, entry.Name())
			agent, ended, ok := scanSessionFile(p)
			if !ok || !want[agent] {
				continue
			}
			info, err := os.Stat(p)
			if err != nil {
				continue
			}
			rec := sessionRecord{
				modNano: info.ModTime().UnixNano(),
				path:    p,
				ended:   ended,
			}
			prev, exists := newest[agent]
			if !exists || rec.modNano > prev.modNano || (rec.modNano == prev.modNano && rec.path > prev.path) {
				newest[agent] = rec
			}
		}
	}

	var open []string
	for _, n := range names {
		if rec, ok := newest[n]; ok && !rec.ended {
			open = append(open, n)
		}
	}
	return open
}

func scanSessionFile(path string) (agent string, ended bool, ok bool) {
	file, err := os.Open(path)
	if err != nil {
		return "", false, false
	}
	defer file.Close()

	br := bufio.NewReader(file)
	for {
		line, readErr := br.ReadString('\n')
		if len(line) > 0 {
			if strings.Contains(line, `"agentName"`) || strings.Contains(line, `"cost-state"`) {
				var obj map[string]any
				if json.Unmarshal([]byte(line), &obj) == nil && obj != nil {
					if an, ok := obj["agentName"].(string); ok && an != "" {
						agent = an
					}
					if typ, ok := obj["type"].(string); ok && typ == "cost-state" {
						ended = true
					}
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	return agent, ended, true
}

func nameOpenSessions(f *round.Folder, agState agentsState, stderr io.Writer) {
	claude := claudeAgents(f)
	if len(claude) == 0 {
		return
	}
	if !agState.known {
		recSet := make(map[string]bool, len(agState.recorded))
		for _, n := range agState.recorded {
			recSet[n] = true
		}
		for _, n := range claude {
			if recSet[n] {
				fmt.Fprintf(stderr, "close: Herdr could not be asked which agents run: the cost of sessions still running may be missing from the export\n")
				return
			}
		}
		return
	}

	runSet := make(map[string]bool, len(agState.running))
	for _, n := range agState.running {
		runSet[n] = true
	}
	var runningClaude []string
	for _, n := range claude {
		if runSet[n] {
			runningClaude = append(runningClaude, n)
		}
	}
	for _, name := range openSessions(f, runningClaude) {
		fmt.Fprintf(stderr, "close: %s has a Claude Code session still open: its cost reaches the export after the agent is stopped (bin/factory agents remove %s) and factory close runs again with --remove-merged\n",
			name, name)
	}
}

func runBoundedCommand(ctx context.Context, afterFn func(time.Duration) <-chan time.Time, timeout time.Duration, program string, args ...string) string {
	cmd := exec.Command(program, args...)
	cmd.Stdin = nil
	cmd.Stdout = io.Discard
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	rErr, wErr, err := os.Pipe()
	if err != nil {
		return err.Error()
	}
	cmd.Stderr = wErr

	if err := cmd.Start(); err != nil {
		_ = rErr.Close()
		_ = wErr.Close()
		return "no bin/factory"
	}
	_ = wErr.Close()

	var errBuf bytes.Buffer
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = io.Copy(&errBuf, io.LimitReader(rErr, 65536))
	}()

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	select {
	case waitErr := <-waitDone:
		_ = rErr.SetReadDeadline(time.Now().Add(50 * time.Millisecond))
		wg.Wait()
		_ = rErr.Close()
		if waitErr == nil {
			return ""
		}
		if why := lastNonEmptyLine(errBuf.String()); why != "" {
			return why
		}
		var exitErr *exec.ExitError
		if errors.As(waitErr, &exitErr) {
			return fmt.Sprintf("status %d", exitErr.ExitCode())
		}
		return waitErr.Error()
	case <-afterFn(timeout):
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = rErr.Close()
		wg.Wait()
		<-waitDone
		return fmt.Sprintf("no answer in %g s", timeout.Seconds())
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		_ = rErr.Close()
		wg.Wait()
		<-waitDone
		return ctx.Err().Error()
	}
}

func closeTelemetry(ctx context.Context, f *round.Folder, res *Result, agState agentsState, opts Options) {
	program := filepath.Join(f.Dir, "bin", "factory")
	enabled := f.TelemetryEnabled()
	otlpTimeout := parseOTLPTimeout(f.TelemetrySetting("OTEL_EXPORTER_OTLP_TIMEOUT"))
	afterFn := opts.After
	if afterFn == nil {
		afterFn = time.After
	}

	if enabled {
		nowFn := opts.Now
		if nowFn == nil {
			nowFn = time.Now
		}
		spool.EmitLog(f.Dir, spool.Log{
			EventName: "round.closed",
			Time:      nowFn(),
			Body:      "round closed",
			Severity:  "INFO",
			Attrs: map[string]any{
				"close.worktrees.needed":   res.Needed,
				"close.worktrees.unneeded": res.Unneeded,
				"close.worktrees.removed":  res.Removed,
			},
		}, opts.Stderr)
	}

	if serve.ProbeServe(filepath.Join(f.Dir, "state")) {
		if _, err := serve.Stop(ctx, f.Dir, serve.StopOptions{
			Now:   opts.Now,
			After: afterFn,
		}); err != nil {
			fmt.Fprintf(opts.Stderr, "close: factory serve did not stop (%s)\n", err)
		}
	}

	if daemonHoldsLock(f.Dir) {
		if why := runBoundedCommand(ctx, afterFn, otlpTimeout+15*time.Second, program, "telemetry", "stop"); why != "" {
			fmt.Fprintf(opts.Stderr, "close: the telemetry daemon did not stop (%s)\n", why)
		}
	}

	if !enabled {
		return
	}

	nameOpenSessions(f, agState, opts.Stderr)

	if why := runBoundedCommand(ctx, afterFn, otlpTimeout+5*time.Second, program, "telemetry", "export", "--final"); why != "" {
		fmt.Fprintf(opts.Stderr, "close: the telemetry of the round was not all exported (%s); bin/factory telemetry export sends the rest\n", why)
	}
}
