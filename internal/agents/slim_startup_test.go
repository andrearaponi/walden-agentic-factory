package agents_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cli"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const startupLimit = 10 * time.Second // clock-bound

type startupBatch struct {
	*round.Folder
	core     *herdrtest.Core
	client   herdr.Client
	onReturn func()
}

func newStartupBatch(t *testing.T, withThird bool) *startupBatch {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"bin", "roles", "state"} {
		if err := os.Mkdir(filepath.Join(dir, d), 0700); err != nil {
			t.Fatal(err)
		}
	}
	team := "alpha\tspec\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
		"beta\treviewer\tpi\tnone\t--name {name}\n"
	if withThird {
		team += "gamma\ttester\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"
	}
	for file, text := range map[string]string{
		"roles/spec.md": "spec", "roles/reviewer.md": "reviewer", "roles/tester.md": "tester",
		"team.tsv": team, "bin/factory": "#!/bin/sh\necho invoked >> \"${0%/*}/watcher\"\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	folder, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := herdrtest.NewCore("selected")
	c.InitialStatus = ""
	return &startupBatch{Folder: folder, core: c, client: c}
}

func (b *startupBatch) command(t *testing.T, want int, args ...string) (string, string) {
	t.Helper()
	var out, stderr strings.Builder
	code := cli.Main(cli.Env{Exe: filepath.Join(b.Dir, "bin", "factory"), Herdr: b.client,
		Args: append([]string{"agents"}, args...), Stdout: &out, Stderr: &stderr,
		After: func(d time.Duration) <-chan time.Time { return time.After(min(d, startupLimit)) }})
	if b.onReturn != nil {
		b.onReturn()
	}
	if code != want {
		t.Fatalf("agents %v: exit %d, want %d: %s %s", args, code, want, out.String(), stderr.String())
	}
	watch, err := os.ReadFile(filepath.Join(b.Dir, "bin", "watcher"))
	if args[0] == "up" && want == 0 {
		if err != nil || string(watch) != "invoked\n" {
			t.Fatalf("watcher: %q %v", watch, err)
		}
	} else if !os.IsNotExist(err) {
		t.Fatalf("unexpected watcher: %q %v", watch, err)
	}
	return out.String(), stderr.String()
}

func (b *startupBatch) register(t *testing.T) *round.Register {
	t.Helper()
	r, err := b.Terminals()
	if err != nil || r == nil || r.CoreID != "selected" || r.RoundID == "" {
		t.Fatalf("missing or foreign registration: %v", err)
	}
	return r
}

func startupSession(t *testing.T, ctx context.Context, c *herdrtest.Core) herdr.Session {
	t.Helper()
	s, err := c.Open(ctx, herdr.OpenOptions{CoreID: "selected"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

// Apply the latest-subscription check from TestCoreOrderedLaunchAndBinding
// to unedited call histories, including any rejected attempts.
func startupHistory(t *testing.T, calls []herdrtest.Request, r *round.Register, shared bool) (string, []herdr.RunRequest) {
	t.Helper()
	var steps []string
	var runs []herdr.RunRequest
	var latest herdr.Filter
	var matches []bool
	opens := 0
	for _, q := range calls {
		switch q.Method {
		case "hello":
			if slices.Equal(q.Open.Required, []string{"events.subscribe"}) {
				opens++
				if q.Open.CoreID != r.CoreID {
					t.Fatal("unpinned startup connection")
				}
			}
		case "events.subscribe":
			latest = q.Filter
			label := "unknown"
			if latest == (herdr.Filter{RoundID: r.RoundID}) {
				label = "round"
			}
			for name, l := range r.Members {
				if latest == (herdr.Filter{LaunchID: l.ID}) {
					label = name
				}
			}
			steps = append(steps, "subscribe "+label)
		case "terminal.run":
			run := q.Run
			if run.LaunchID == "" || run.LaunchID != r.Members[run.Name].ID || run.RoundID != r.RoundID {
				t.Fatalf("wrong identity for %s", run.Name)
			}
			matches = append(matches, latest.LaunchID == run.LaunchID)
			runs = append(runs, run)
			steps = append(steps, "run "+run.Name)
		}
	}
	trace := strings.Join(steps, ", ")
	want := "subscribe alpha, run alpha, subscribe beta, run beta"
	if shared {
		want = "subscribe round, run alpha, run beta"
	} else if opens != 2 {
		t.Fatalf("startup opens: %d", opens)
	}
	if trace != want || !slices.Equal(matches, []bool{!shared, !shared}) || runs[0].LaunchID == runs[1].LaunchID {
		t.Fatalf("trace %q, latest filter matches %v", trace, matches)
	}
	return fmt.Sprintf("%s; matches %v", trace, matches), runs
}

func captureStartup(t *testing.T) (*round.Register, string, []herdr.RunRequest) {
	t.Helper()
	b := newStartupBatch(t, false)
	var mu sync.Mutex
	var installed herdr.Filter
	b.core.After = func(_ context.Context, q herdrtest.Request) error {
		switch q.Method {
		case "events.subscribe":
			mu.Lock()
			installed = q.Filter
			mu.Unlock()
		case "terminal.run":
			if q.Run.Name == "alpha" {
				b.core.Report("t1", "idle", 10)
			} else {
				b.core.Report("t2", "idle", 11)
			}
		}
		return nil
	}
	b.core.Before = func(_ context.Context, q herdrtest.Request) error {
		if q.Method != "terminal.run" {
			return nil
		}
		mu.Lock()
		defer mu.Unlock()
		r, err := b.Terminals()
		if err != nil || r == nil || r.RoundID != q.Run.RoundID || r.CoreID != "selected" {
			return fmt.Errorf("round not reserved: %v", err)
		}
		l := r.Members[q.Run.Name]
		if l.Phase != round.Reserved || l.ID != q.Run.LaunchID || installed != (herdr.Filter{LaunchID: l.ID}) {
			return fmt.Errorf("run %s without matching reservation and completed subscription", q.Run.Name)
		}
		return nil
	}
	b.command(t, 0, "up")
	r := b.register(t)
	actual, runs := startupHistory(t, b.core.Calls(), r, false)
	ctx, cancel := context.WithTimeout(context.Background(), startupLimit)
	defer cancel()
	peer := startupSession(t, ctx, b.core)
	for _, run := range runs {
		l := r.Members[run.Name]
		rec, err := peer.Get(ctx, l.Address)
		if err != nil || l.Phase != round.Ready || rec.Name != run.Name || rec.Address != l.Address || rec.Labels["factory.launch"] != l.ID || rec.Labels["factory.round"] != r.RoundID {
			t.Fatalf("wrong binding for %s at %s: %v", run.Name, l.Address, err)
		}
	}

	return r, actual, runs
}

func TestSlimStartupComparison(t *testing.T) {
	r, actual, runs := captureStartup(t)
	ctx, cancel := context.WithTimeout(context.Background(), startupLimit)
	defer cancel()
	var report strings.Builder
	fmt.Fprintln(&report, "command:", actual)
	observe := func(c *herdrtest.Core, label string, filter herdr.Filter, want ...string) herdr.Session {
		s := startupSession(t, ctx, c)
		snap, err := s.Subscribe(ctx, filter)
		var addresses []string
		for _, rec := range snap.Terminals {
			addresses = append(addresses, rec.Address)
		}
		if err != nil || len(snap.Invalid) != 0 || !slices.Equal(addresses, want) {
			t.Fatalf("%s snapshot %v: %v", label, addresses, err)
		}
		fmt.Fprintf(&report, "%s snapshot %v\n", label, addresses)
		return s
	}
	// Read through the last common event; never infer exclusion from silence.
	events := func(s herdr.Session, label string, want ...string) {
		var got []string
		for range want {
			e, err := s.Next(ctx)
			if err != nil {
				t.Fatalf("%s after %v: %v", label, got, err)
			}
			got = append(got, strings.TrimSpace(e.Address+" "+e.Kind+" "+e.Status))
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s: %v, want %v", label, got, want)
		}
		fmt.Fprintf(&report, "%s events: %s\n", label, strings.Join(got, ", "))
	}
	team := herdr.Filter{RoundID: r.RoundID}
	alpha := herdr.Filter{LaunchID: runs[0].LaunchID}
	beta := herdr.Filter{LaunchID: runs[1].LaunchID}
	c := herdrtest.NewCore("selected")
	c.InitialStatus = ""
	control := startupSession(t, ctx, c)
	all := observe(c, "round", team)
	a := observe(c, "alpha", alpha)
	if _, err := control.Run(ctx, runs[0]); err != nil {
		t.Fatal(err)
	}
	c.Report("t1", "idle", 10)
	events(all, "round", "t1 created", "t1 status idle")
	events(a, "alpha", "t1 created", "t1 status idle")
	a.Close()
	second := observe(c, "beta", beta)
	if _, err := control.Run(ctx, runs[1]); err != nil {
		t.Fatal(err)
	}
	c.Report("t1", "done", 11)
	c.Report("t2", "blocked", 12)
	c.Report("t2", "idle", 13)
	events(all, "round", "t2 created", "t1 status done", "t2 status blocked", "t2 status idle")
	events(second, "beta", "t2 created", "t2 status blocked", "t2 status idle")

	only := herdrtest.NewCore("selected")
	only.InitialStatus = ""
	replay := startupSession(t, ctx, only)
	observe(only, "round-only", team)
	for _, req := range runs {
		if _, err := replay.Run(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	shared, _ := startupHistory(t, only.Calls(), r, true)
	fmt.Fprintln(&report, "round-only:", shared)
	collision := herdrtest.NewCore("selected", foreignLaunch(beta.LaunchID))
	observe(collision, "collision round", team)
	observe(collision, "collision beta", beta, "t9")
	report.WriteString(`NO-GO: two launch subscriptions versus one round subscription; one avoided connection is hypothetical.
The round filter fails both runs in factory-herdr-core design, Preflight and startup, task 8 (TestCoreOrderedLaunchAndBinding), even if readiness arrives.
Core 0.1.23 schema/README.md, Events: after subscription a plain connection carries only notifications and cannot change filters.
Sharing would need to separate prior members' events, preserve early event order until binding, restore the foreign collision check and decide which starts to abandon on disconnect.
Reconsider only with explicit operator approval to revise the design and proof plan and evidence of equivalent isolation and recovery.`)
	for _, part := range []string{
		"matches [true true]", "matches [false false]", "t1 status done", "collision round snapshot []", "collision beta snapshot [t9]",
		"NO-GO", "one avoided connection is hypothetical", "factory-herdr-core", "Preflight and startup", "task 8", "TestCoreOrderedLaunchAndBinding",
		"Core 0.1.23 schema/README.md, Events", "only notifications", "prior members", "early event order", "foreign collision", "disconnect",
		"operator approval", "proof plan", "isolation and recovery",
	} {
		if !strings.Contains(report.String(), part) {
			t.Fatalf("missing decision evidence %q", part)
		}
	}
	t.Log("\n" + report.String())
}

func foreignLaunch(id string) herdr.Terminal {
	return herdr.Terminal{Name: "foreign", Address: "t9", State: "live", Status: "idle",
		Labels: map[string]string{"factory.launch": id, "factory.round": "other"}}
}

// Only alpha is automatically made ready. In particular, no initial idle
// may precede beta's first report.
func (b *startupBatch) afterRun(beta func()) {
	b.core.After = func(_ context.Context, q herdrtest.Request) error {
		if q.Method == "terminal.run" {
			switch q.Run.Name {
			case "alpha":
				b.core.Report("t1", "idle", 10)
			case "beta":
				if beta != nil {
					beta()
				}
			}
		}
		return nil
	}
}

func (b *startupBatch) checkInputs(t *testing.T, want int) {
	t.Helper()
	attempts := 0
	for _, q := range b.core.Calls() {
		switch q.Method {
		case "terminal.send":
			attempts++
		case "terminal.kill", "terminal.rm":
			t.Fatalf("unexpected %s to %s", q.Method, q.Address)
		}
	}
	sent := b.core.Accepted()
	if attempts != want || len(sent) != want {
		t.Fatalf("want %d inputs, attempted %d, accepted %d", want, attempts, len(sent))
	}
	if want == 1 && (sent[0].Address != "t2" || !strings.Contains(sent[0].Text, filepath.Join(b.RealDir, "roles", "reviewer.md"))) {
		t.Fatal("wrong fallback target or role")
	}
}

func TestSlimStartupCollision(t *testing.T) {
	b := newStartupBatch(t, true)
	b.afterRun(nil)
	var ids, runs []string
	var mu sync.Mutex
	b.core.Before = func(_ context.Context, q herdrtest.Request) error {
		mu.Lock()
		defer mu.Unlock()
		switch q.Method {
		case "events.subscribe":
			ids = append(ids, q.Filter.LaunchID)
			if len(ids) == 2 {
				b.core.Set(foreignLaunch(q.Filter.LaunchID))
			}
		case "terminal.run":
			runs = append(runs, q.Run.Name)
		}
		return nil
	}
	_, stderr := b.command(t, 1, "up")
	a := b.register(t).Members["alpha"]
	if !strings.Contains(stderr, "could not start beta") || !strings.Contains(stderr, "launch label already in use") ||
		!slices.Equal(runs, []string{"alpha"}) || a.Phase != round.Ready || len(ids) != 2 || ids[0] != a.ID || ids[1] == "" || ids[1] == a.ID {
		t.Fatalf("subscriptions %v runs %v: %s", ids, runs, stderr)
	}
	b.checkInputs(t, 0)
}

// The observer records results, not just calls. A peer used by the test to
// check the live store does not go through this wrapper.
type startupObserver struct {
	herdr.Client
	mu               sync.Mutex
	lastGet          herdr.Terminal
	injected         bool
	closedAfterError []herdr.Filter
}

type startupConnection struct {
	herdr.Session
	observer *startupObserver
	filter   herdr.Filter
}

func (o *startupObserver) Open(ctx context.Context, opts herdr.OpenOptions) (herdr.Session, error) {
	s, err := o.Client.Open(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &startupConnection{Session: s, observer: o}, nil
}

func (s *startupConnection) Get(ctx context.Context, addr string) (herdr.Terminal, error) {
	rec, err := s.Session.Get(ctx, addr)
	s.observer.mu.Lock()
	s.observer.lastGet = rec
	s.observer.mu.Unlock()
	return rec, err
}

func (s *startupConnection) Subscribe(ctx context.Context, f herdr.Filter) (herdr.Snapshot, error) {
	snap, err := s.Session.Subscribe(ctx, f)
	if err == nil {
		s.observer.mu.Lock()
		s.filter = f
		s.observer.mu.Unlock()
	}
	return snap, err
}

func (s *startupConnection) Close() {
	s.Session.Close()
	o := s.observer
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.injected {
		o.closedAfterError = append(o.closedAfterError, s.filter)
	}
}

// The published binding, not elapsed time or a run call, releases the report.
func (b *startupBatch) idleWhenBound(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), startupLimit)
	done := make(chan struct{})
	t.Cleanup(func() { cancel(); <-done })
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Millisecond) // clock-bound
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				r, err := b.Terminals()
				if err == nil && r != nil && r.Members["beta"].Phase == round.Bound {
					b.core.Report("t2", "idle", 12)
					return
				}
			}
		}
	}()
}

func (b *startupBatch) guardFallback(t *testing.T) {
	observer := &startupObserver{Client: b.core}
	b.client = observer
	peer := startupSession(t, context.Background(), b.core)
	b.core.Before = func(ctx context.Context, q herdrtest.Request) error {
		if q.Method != "terminal.send" {
			return nil
		}
		observer.mu.Lock()
		fresh := observer.lastGet
		observer.mu.Unlock()
		r, err := b.Terminals()
		if err != nil || r == nil {
			return fmt.Errorf("no register before send: %v", err)
		}
		l := r.Members["beta"]
		live, err := peer.Get(ctx, q.Address)
		if err != nil || q.Address != "t2" || l.Address != q.Address || l.Phase != round.Bound ||
			live.Name != "beta" || live.Status != "idle" || live.Labels["factory.launch"] != l.ID || live.Labels["factory.round"] != r.RoundID ||
			fresh.Address != q.Address || fresh.Status != "idle" || fresh.Labels["factory.launch"] != l.ID {
			return fmt.Errorf("send without fresh idle inspection and durable binding")
		}
		return nil
	}
}

func TestSlimStartupReadiness(t *testing.T) {
	for _, order := range []string{"before reply", "after binding"} {
		for _, confirmed := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/confirmed=%t", order, confirmed), func(t *testing.T) {
				b := newStartupBatch(t, !confirmed)
				b.guardFallback(t)
				b.core.SendResult = herdr.Submission{Started: &confirmed}
				b.afterRun(func() {
					b.core.Report("t1", "done", 11)
					if order == "before reply" {
						b.core.Report("t2", "idle", 12)
					}
				})
				if order == "after binding" {
					b.idleWhenBound(t)
				}
				code, phase := 0, round.Ready
				if !confirmed {
					code, phase = 1, round.Bound
				}
				_, stderr := b.command(t, code, "up")
				r := b.register(t)
				startupHistory(t, b.core.Calls(), r, false)
				b.checkInputs(t, 1)
				if r.Members["beta"].Phase != phase || !confirmed && !strings.Contains(stderr, "role prompt unconfirmed") {
					t.Fatalf("beta phase %s: %s", r.Members["beta"].Phase, stderr)
				}
			})
		}
	}
	t.Run("idle then blocked at recheck", func(t *testing.T) {
		// Alpha has a role argument: no fallback send can mask a missing recheck.
		b := newStartupBatch(t, true)
		b.afterRun(func() { b.core.Report("t2", "blocked", 12) })
		var block sync.Once
		b.core.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method == "terminal.get" && q.Address == "t1" {
				block.Do(func() { b.core.Report("t1", "blocked", 11) })
			}
			return nil
		}
		_, stderr := b.command(t, 1, "up")
		r := b.register(t)
		a := r.Members["alpha"]
		if len(r.Members) != 1 || a.Address != "t1" || a.Phase != round.Bound ||
			!strings.Contains(stderr, "could not start alpha in t1: agent blocked before readiness") {
			t.Fatalf("alpha %s %s, members %d: %s", a.Address, a.Phase, len(r.Members), stderr)
		}
		b.checkInputs(t, 0)
	})
	t.Run("only alpha ready", func(t *testing.T) {
		b := newStartupBatch(t, true)
		b.afterRun(func() {
			b.core.Report("t1", "done", 11)
			b.core.Report("t2", "blocked", 12)
		})
		b.failedBeta(t, "agent blocked before readiness")
	})
}

func (b *startupBatch) failedBeta(t *testing.T, cause string) *round.Register {
	t.Helper()
	_, stderr := b.command(t, 1, "up")
	r := b.register(t)
	startupHistory(t, b.core.Calls(), r, false)
	b.checkInputs(t, 0)
	a, beta := r.Members["alpha"], r.Members["beta"]
	if len(r.Members) != 2 || a.Address != "t1" || a.Phase != round.Ready || beta.Address != "t2" || beta.Phase != round.Bound {
		t.Fatalf("partial start: alpha %s %s, beta %s %s", a.Address, a.Phase, beta.Address, beta.Phase)
	}
	_, detail, found := strings.Cut(stderr, "could not start beta in "+beta.Address+": ")
	if !found || !strings.HasPrefix(detail, cause) || strings.Contains(detail, "180") {
		t.Fatalf("expected %q: %s", cause, stderr)
	}
	return r
}

func TestSlimStartupEarlyBlock(t *testing.T) {
	b := newStartupBatch(t, true)
	b.afterRun(func() {
		b.core.Report("t2", "blocked", 11)
		b.core.Report("t2", "idle", 12)
	})
	r := b.failedBeta(t, "agent blocked before readiness")
	ctx := context.Background()
	peer := startupSession(t, ctx, b.core)
	out, _ := b.command(t, 0, "list")
	for name, l := range r.Members {
		rec, err := peer.Get(ctx, l.Address)
		if err != nil || rec.Name != name || rec.Status != "idle" || rec.State != "live" || rec.Labels["factory.launch"] != l.ID || rec.Labels["factory.round"] != r.RoundID {
			t.Fatalf("expected live idle %s in %s: %v", name, l.Address, err)
		}
		if !slices.ContainsFunc(strings.Split(out, "\n"), func(line string) bool {
			fields := strings.Fields(line)
			return len(fields) >= 5 && fields[0] == name && fields[3] == l.Address
		}) {
			t.Fatalf("missing %s at %s: %s", name, l.Address, out)
		}
	}
	_, stderr := b.command(t, 1, "add", "beta")
	after := b.register(t)
	if !strings.Contains(stderr, "beta is already running in "+r.Members["beta"].Address) || after.RoundID != r.RoundID || !maps.Equal(after.Members, r.Members) {
		t.Fatalf("live retry changed identity or wrong refusal: %s", stderr)
	}
	startupHistory(t, b.core.Calls(), r, false)
	b.checkInputs(t, 0)
}

func TestSlimStartupSessionClose(t *testing.T) {
	b := newStartupBatch(t, true)
	o := &startupObserver{Client: b.core}
	b.client = o
	b.afterRun(nil)
	after := b.core.After
	b.core.After = func(ctx context.Context, q herdrtest.Request) error {
		if q.Method == "event" && q.Address == "t2" {
			o.mu.Lock()
			o.injected = true
			o.mu.Unlock()
			return herdr.ErrDisconnected
		}
		return after(ctx, q)
	}
	var injected bool
	var closed []herdr.Filter
	b.onReturn = func() {
		o.mu.Lock()
		defer o.mu.Unlock()
		injected, closed = o.injected, slices.Clone(o.closedAfterError)
	}
	r := b.failedBeta(t, "hc: connection closed")
	var startedBeta bool
	for _, q := range b.core.Calls() {
		if q.Method == "terminal.run" && q.Run.Name == "beta" {
			startedBeta = true
		}
		if startedBeta && q.Method == "hello" {
			t.Fatal("reconnected during beta startup")
		}
	}
	if !injected || !slices.Contains(closed, herdr.Filter{LaunchID: r.Members["beta"].ID}) {
		t.Fatalf("beta session not closed at command return: injected=%t closed=%v", injected, closed)
	}
}
