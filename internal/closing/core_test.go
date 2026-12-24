package closing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/agents"
	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

type closeRound struct {
	*testFixture
	folder       *round.Folder
	reg          *round.Register
	core         *herdrtest.Core
	checkout, wt string
	opts         Options
	out, stderr  bytes.Buffer
}

func listedRound(t *testing.T) *closeRound {
	t.Helper()
	f, checkout, wt := setupDeliveredWorktree(t, "wf-guard", "app", "feature")
	folder, err := round.Open(f.dir)
	if err != nil {
		t.Fatal(err)
	}
	c := &closeRound{testFixture: f, folder: folder, core: herdrtest.NewCore("one"), wt: wt, checkout: checkout}
	c.opts = f.defaultOpts(&c.out, &c.stderr)
	c.opts.Herdr = c.core
	result, err := Run(context.Background(), f.dir, c.opts)
	if err != nil || result.Removed != 0 || result.Unneeded != 1 || len(c.core.Calls()) != 0 || !strings.Contains(c.out.String(), "operator") {
		t.Fatalf("first list: %+v %v %s", result, err, c.out.String())
	}
	lk, err := folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	c.reg, err = lk.Load("one")
	if err != nil {
		t.Fatal(err)
	}
	c.opts.RemoveMerged = true
	return c
}

func (c *closeRound) save() {
	c.t.Helper()
	lk, err := c.folder.LockLaunches()
	if err != nil {
		c.t.Fatal(err)
	}
	defer lk.Close()
	if err := lk.Save(c.reg); err != nil {
		c.t.Fatal(err)
	}
}

func (c *closeRound) register(phase round.LaunchPhase) herdr.Terminal {
	c.t.Helper()
	l, err := c.reg.Reserve("wf-impl", "implementer", "claude", "/tools/claude")
	if err != nil {
		c.t.Fatal(err)
	}
	if phase != round.Reserved {
		l.Phase, l.Address, l.PID, l.CreatedMS, l.VerifiedMS = phase, "t1", 18, 10, 11
		c.reg.Members["wf-impl"] = l
	}
	c.save()
	return herdr.Terminal{Name: "wf-impl", State: "live", Status: "idle", Address: "t1", PID: 18, CWD: c.folder.RealDir, Program: l.Program, CreatedMS: 10, Labels: map[string]string{herdr.RoundLabel: c.reg.RoundID, herdr.LaunchLabel: l.ID}}
}

func (c *closeRound) close(wantRemoved int, reason string) {
	t := c.t
	t.Helper()
	c.out.Reset()
	c.stderr.Reset()
	result, err := Run(context.Background(), c.dir, c.opts)
	if err != nil || result.Removed != wantRemoved || !strings.Contains(c.out.String(), reason) {
		t.Fatalf("close: %+v %v, want %d removed and %q\n%s\n%s", result, err, wantRemoved, reason, c.out.String(), c.stderr.String())
	}
	_, err = os.Stat(c.wt)
	if (wantRemoved == 0 && err != nil) || (wantRemoved == 1 && !os.IsNotExist(err)) {
		t.Fatalf("worktree, want %d removed: %v", wantRemoved, err)
	}
}

func (c *closeRound) checked(calls int) {
	c.t.Helper()
	got := c.core.Calls()
	if len(got) != calls || calls >= 1 && (got[0].Method != "hello" || got[0].Open.CoreID != "one") || calls == 2 && (got[1].Method != "terminal.list" || !got[1].All) {
		c.t.Fatalf("expected one pinned live check, got %+v", got)
	}
}

func TestCoreCloseWorktreeFence(t *testing.T) {
	for _, mode := range []string{
		"missing file", "history only", "unreadable", "corrupt", "legacy", "unreadable legacy",
		"reserved", "bound", "live", "kept", "changed pid", "different Core", "bad list", "lost list",
		"timeout", "late empty reply", "finished", "absent", "foreign namesake",
	} {
		t.Run(mode, func(t *testing.T) {
			c := listedRound(t)
			removed, calls := 0, 2
			why := "wf-impl"
			state := filepath.Join(c.dir, "state")
			switch mode {
			case "missing file":
				removed, calls, why = 1, 0, "removed, with its branch feature"
			case "history only":
				c.register(round.Ready)
				if err := c.reg.Retire("wf-impl", 100); err != nil {
					t.Fatal(err)
				}
				c.save()
				removed, calls, why = 1, 0, "removed, with its branch feature"
			case "unreadable", "unreadable legacy":
				why = "terminals.json"
				if mode == "unreadable legacy" {
					why = "panes.tsv"
				}
				if err := os.Mkdir(filepath.Join(state, why), 0700); err != nil {
					t.Fatal(err)
				}
				calls = 0
			case "corrupt":
				writeTestFile(t, filepath.Join(state, "terminals.json"), "{")
				calls, why = 0, "terminals.json"
			case "legacy":
				writeTestFile(t, filepath.Join(state, "panes.tsv"), "wf-impl\tw1:p4\n")
				calls, why = 0, "original binary"
			case "reserved":
				c.register(round.Reserved)
				why = "unresolved"
			case "bound":
				c.core.Set(c.register(round.Bound))
			default:
				term := c.register(round.Ready)
				switch mode {
				case "live":
					term.Status = "working"
					c.core.Set(term)
					why = "bin/factory agents remove"
				case "kept":
					term.Keep = true
					c.core.Set(term)
				case "changed pid":
					term.PID++
					c.core.Set(term)
				case "different Core":
					c.core = herdrtest.NewCore("another", term)
					c.opts.Herdr = c.core
					calls, why = 1, "different Core"
				case "bad list", "lost list":
					c.core.Before = func(_ context.Context, q herdrtest.Request) error {
						if q.Method == "terminal.list" {
							if mode == "bad list" {
								return herdr.ErrProtocol
							}
							return herdr.ErrDisconnected
						}
						return nil
					}
				case "timeout", "late empty reply":
					clk := clocktest.New(c.opts.Now())
					c.opts.Now = clk.Now
					c.opts.After = clk.After
					c.core.Before = func(ctx context.Context, q herdrtest.Request) error {
						if q.Method == "hello" {
							clk.Advance(12 * time.Second) // clock-bound
							return nil
						}
						clk.Advance(8 * time.Second) // clock-bound
						if mode == "late empty reply" {
							return nil
						}
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(5 * time.Second): // clock-bound
							t.Error("deadline restarted")
							return errors.New("late")
						}
					}
					why = "20 s"
					t.Cleanup(func() {
						if clk.Count(20*time.Second) != 1 { // clock-bound
							t.Errorf("check budgets %v", clk.Asked())
						}
					})
				case "finished", "absent", "foreign namesake":
					removed, why = 1, "removed, with its branch feature"
					if mode != "absent" {
						term.State = "finished"
						term.FinishedMS = 52
						c.core.Set(term)
					}
					if mode == "foreign namesake" {
						c.core.Set(herdr.Terminal{Address: "t7", Name: "wf-impl", State: "live", Status: "working", PID: 777})
					}
				}
			}
			c.close(removed, why)
			c.checked(calls)
			if removed == 0 && !strings.Contains(c.out.String(), "nothing was removed") {
				t.Fatal("guard did not explain preservation")
			}
			branches := runGit(t, c.checkout, "branch", "--list", "feature")
			if (branches == "") != (removed == 1) {
				t.Fatalf("branch guard: %q", branches)
			}
		})
	}
	t.Run("resource lock and previous list still required", func(t *testing.T) {
		c := listedRound(t)
		c.register(round.Ready)
		lock := filepath.Join(c.locks, "product.lock")
		writeTestFile(t, filepath.Join(lock, "head"), c.wt+"\n")
		writeTestFile(t, filepath.Join(lock, "owner"), fmt.Sprintf("%d wf-impl\n", os.Getpid()))
		c.close(0, "lock product")
		if err := os.RemoveAll(lock); err != nil {
			t.Fatal(err)
		}
		c.close(0, "not on the list")
		runGit(t, c.wt, "branch", "-m", "operator-branch")
		c.close(1, "branch operator-branch stays")
		if runGit(t, c.checkout, "branch", "--list", "operator-branch") == "" {
			t.Fatal("operator branch removed")
		}
	})
	t.Run("open Claude cost uses the same check", func(t *testing.T) {
		c := listedRound(t)
		worker := c.register(round.Ready)
		c.core.Set(worker)
		config := t.TempDir()
		t.Setenv("CLAUDE_CONFIG_DIR", config)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
		telemetrytest.Yes(t, c.dir, "http://127.0.0.1:1", "metadata")
		installStandinTelemetry(t, c.dir, "exit 0\n")
		writeTestFile(t, filepath.Join(config, "projects", reClaudeEncode.ReplaceAllString(c.dir, "-"), "session.jsonl"), `{"agentName":"wf-impl","type":"assistant"}`+"\n")
		c.close(0, "wf-impl")
		c.checked(2)
		if strings.Count(c.stderr.String(), "wf-impl has a Claude Code session still open") != 1 {
			t.Fatal(c.stderr.String())
		}
		// A failed clone can be unresolved alongside a known live worker.
		// Report both risks without querying Core twice or inventing a row.
		if _, err := c.reg.Reserve("wf-extra", "reviewer", "claude", "/tools/claude"); err != nil {
			t.Fatal(err)
		}
		c.save()
		c.core = herdrtest.NewCore("one", worker)
		c.opts.Herdr = c.core
		c.close(0, "wf-extra")
		c.checked(2)
		if !strings.Contains(c.stderr.String(), "wf-impl has a Claude Code session still open") || !strings.Contains(c.stderr.String(), "cost of sessions still running may be missing") {
			t.Fatal(c.stderr.String())
		}
		c.core = herdrtest.NewCore("other")
		c.opts.Herdr = c.core
		c.close(0, "wf-impl")
		c.checked(1)
		if strings.Count(c.stderr.String(), "cost of sessions still running may be missing") != 1 {
			t.Fatal(c.stderr.String())
		}
	})
	t.Run("team edit holds the fence first", func(t *testing.T) {
		c := listedRound(t)
		writeTestFile(t, filepath.Join(c.dir, "roles", "orchestrator.md"), "stand by")
		started, release := make(chan struct{}), make(chan struct{})
		client := herdrtest.NewCore("one")
		client.Before = func(ctx context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.list" {
				close(started)
				select {
				case <-release:
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			return nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		done := make(chan error, 1)
		go func() {
			done <- agents.Add(ctx, agents.Options{Factory: c.dir, Herdr: client}, "wf-orchestrator", "", false)
		}()
		select {
		case <-started:
		case err := <-done:
			t.Fatalf("early add: %v", err)
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("no preflight")
		}
		c.close(0, "lock round")
		c.checked(0)
		close(release)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	})
	t.Run("close holds the fence through actual deletion", func(t *testing.T) {
		c := listedRound(t)
		c.register(round.Ready)
		writeTestFile(t, filepath.Join(c.dir, "roles", "orchestrator.md"), "stand by")
		c.core.Before = func(_ context.Context, q herdrtest.Request) error {
			if lk, err := c.folder.LockLaunches(); err == nil {
				lk.Close()
				return fmt.Errorf("no lock during %s", q.Method)
			}
			return nil
		}
		c.opts.WorktreeRemove = func(checkout, path string) error {
			err := agents.Add(context.Background(), agents.Options{Factory: c.dir, Herdr: c.core}, "wf-orchestrator", "", false)
			if err == nil || !strings.Contains(err.Error(), "lock round") {
				return fmt.Errorf("not fenced during removal: %v", err)
			}
			return git.WorktreeRemove(checkout, path)
		}
		c.close(1, "removed, with its branch feature")
		c.checked(2)
		lk, err := c.folder.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		lk.Close()
	})
}

func TestObserversEndedKeptClose(t *testing.T) {
	for _, keep := range []bool{true, false} {
		c := listedRound(t)
		term := c.register(round.Ready)
		term.State, term.Status, term.Keep, term.FinishedMS = "finished", "", keep, 52
		c.core.Set(term)
		removed, why := 0, "wf-impl"
		if !keep {
			// The control: the same ended record without keep protects nothing.
			removed, why = 1, "removed, with its branch feature"
		}
		c.close(removed, why)
		c.checked(2)
		if keep && !strings.Contains(c.out.String(), "nothing was removed") {
			t.Fatalf("guard did not explain preservation: %s", c.out.String())
		}
		if branches := runGit(t, c.checkout, "branch", "--list", "feature"); (branches == "") == keep {
			t.Fatalf("keep=%v: branch %q", keep, branches)
		}
	}
}

// unresolvedReason is the whole reason of version 0.10.0 for one unresolved
// registration. A search of the tests found none that held it.
const unresolvedReason = "unresolved Core registrations (wf-impl); inspect them with bin/factory agents list"

func TestObserversClose(t *testing.T) {
	const remove = "`bin/factory agents remove wf-impl`"
	for _, k := range []struct {
		name, cause string
		change      func(*herdr.Terminal)
	}{
		{"kept", "keep is set on the terminal t1 of wf-impl", func(r *herdr.Terminal) { r.Keep = true }},
		{"lost", "the program of wf-impl in its terminal t1 was lost, and Core may bring the terminal back", func(r *herdr.Terminal) { r.Reason = "signaled" }},
		{"replaced", "the program in the terminal t1 of wf-impl is not the one that was registered", func(r *herdr.Terminal) { r.PID = 99 }},
		{"unverified", "the terminal t1 of wf-impl could not be verified", func(r *herdr.Terminal) { r.PID = 0 }},
		{"ended and kept", "the program of wf-impl has ended, and the record of its terminal t1 is still there because keep is set", func(r *herdr.Terminal) {
			r.State, r.Status, r.Keep, r.FinishedMS = "finished", "", true, 52
		}},
	} {
		t.Run(k.name, func(t *testing.T) {
			ended := k.name == "ended and kept"
			c := listedRound(t)
			term := c.register(round.Ready)
			k.change(&term)
			c.core.Set(term)
			c.close(0, "  nothing was removed: "+unresolvedReason+". "+k.cause)
			c.checked(2)
			said := c.out.String()
			if strings.Contains(said, remove) != ended || !ended && strings.Contains(said, "agents remove") {
				t.Fatalf("the step of a removal: %s", said)
			}
			if runGit(t, c.checkout, "branch", "--list", "feature") == "" {
				t.Fatal("the branch is gone")
			}
			if !ended {
				return
			}
			var out, stderr bytes.Buffer
			team := agents.Options{Factory: c.dir, Herdr: c.core, Stdout: &out, Stderr: &stderr}
			if err := agents.Remove(context.Background(), team, "wf-impl", false); err != nil {
				t.Fatalf("remove: %v %s", err, stderr.String())
			}
			c.close(1, "removed, with its branch feature")
		})
	}
}
