package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func (f *coreRound) refuse(code int, argv ...string) {
	f.t.Helper()
	r := f.invoke(argv...)
	if r.code != code || r.stderr == "" || r.stdout != "" {
		f.t.Fatalf("%s: wanted exit %d, got %+v", argv, code, r)
	}
}

func TestCoreDirectCommandContract(t *testing.T) {
	f := asCore(newFixture(t))
	// One reporter on pi and one on Claude Code, with a reporting sender.
	l := f.reg.Members["wf-spec"]
	l.Kind = "pi"
	l.Program = "/tools/pi"
	f.reg.Members["wf-spec"] = l
	f.save()
	f.write(f.at("team.tsv"), strings.Replace(fixtureTeam, "wf-spec\tspec\tclaude", "wf-spec\tspec\tpi", 1))
	pi := f.records["wf-spec"]
	pi.Program = l.Program
	f.core.Set(pi)
	f.as("")
	for _, role := range roles {
		out := f.success("help", role).stdout
		for _, verb := range []string{"agents send", "agents read"} {
			if strings.Contains(out, "factory "+verb+" ") != (role == assistant || role == orchestrator) {
				t.Fatalf("%s: %s", role, out)
			}
		}
	}
	for _, verb := range []string{"send", "read"} {
		if !strings.Contains(f.success("agents", verb, "--help").stdout, "usage: factory agents "+verb) {
			t.Fatal("missing command help")
		}
	}
	for _, argv := range [][]string{
		{"read"}, {"read", "spec", "more"}, {"send", "spec"},
		{"send", "spec", "--text", "go", "--control", "/new"},
		{"send", "spec", "--text", "a", "--text", "b"},
		{"send", "spec", "--control", "  "},
	} {
		f.refuse(2, append([]string{"agents"}, argv...)...)
	}
	if len(f.core.Calls()) != 0 {
		t.Fatal("help or syntax checked Core")
	}
	before := snapshot(t, f.dir)
	f.success("agents", "send", "orchestrator", "--text", "Read PLAN.md and start.")
	f.as("wf-orchestrator")
	for _, argv := range [][]string{
		{"send", "spec", "--text", " /new"},
		{"send", "spec", "--control", "/clear"},
		{"send", "spec", "--control", "/name wrong"},
		{"send", "spec", "--control", "/new\n/other"},
		{"send", "reviewer", "--control", "/new"},
		{"send", "t2", "--text", "go"},
		{"read", "peer/t2"}, {"read", "t2"}, {"read", "nobody"},
	} {
		f.refuse(1, append([]string{"agents"}, argv...)...)
	}
	no := false
	f.core.SendResult = herdr.Submission{Started: &no}
	f.core.Report("t2", "done", 42)
	for _, q := range [][2]string{{"spec", "/new"}, {"wf-spec", "/name wf-spec"}, {"reviewer", "/clear"}, {"wf-reviewer", "/usage"}} {
		f.success("agents", "send", q[0], "--control", q[1])
	}
	f.refuse(1, "agents", "send", "spec", "--text", "work without confirmation")
	f.core.Report("t2", "working", 43)
	f.refuse(1, "agents", "send", "spec", "--control", "/new")
	f.core.Screen = herdr.Screen{Text: "test screen", Complete: false}
	got := f.invoke("agents", "read", "spec")
	if got.code != 0 || got.stdout != "test screen\n" || !strings.Contains(got.stderr, "incomplete") {
		t.Fatalf("screen: %+v", got)
	}
	f.core.Report("t2", "blocked", 44)
	f.core.Screen.Complete = true
	if f.success("agents", "read", "spec").stdout != "test screen\n" {
		t.Fatal("blocked screen missing")
	}
	f.refuse(1, "agents", "send", "spec", "--control", "/new")
	f.as("wf-spec")
	f.refuse(1, "agents", "send", "reviewer", "--text", "go")
	f.refuse(1, "agents", "read", "reviewer")
	f.as("")
	yes := true
	f.core.SendResult = herdr.Submission{Started: &yes}
	f.core.Report("t1", "working", 45)
	f.success("agents", "send", "wf-orchestrator", "--text", "Hold now")
	if snapshot(t, f.dir) != before {
		t.Fatal("a direct command changed the round")
	}

	// Pause one command after name resolution. A launch replaced during
	// hello must get no input until a new invocation selects it.
	opening, resume := make(chan struct{}, 1), make(chan struct{}, 1)
	defer close(resume)
	f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
		if q.Method == "hello" {
			opening <- struct{}{}
			select {
			case <-resume:
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return nil
	}
	done := make(chan result, 1)
	go func() { done <- f.invoke("agents", "send", "orchestrator", "--text", "stale dispatch") }()
	select {
	case <-opening:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatal("no target lookup")
	}
	old := f.records["wf-orchestrator"]
	old.State = "finished"
	f.core.Set(old)
	if err := f.reg.Retire(old.Name, 200); err != nil {
		t.Fatal(err)
	}
	rev, err := f.reg.Reserve(old.Name, "orchestrator", "claude", old.Program)
	if err != nil {
		t.Fatal(err)
	}
	rev.Address, rev.Phase, rev.PID, rev.CreatedMS, rev.VerifiedMS = "t8", roundpkg.Ready, 108, 210, 211
	f.reg.Members[old.Name] = rev
	f.save()
	newWorker := old
	newWorker.Address, newWorker.PID, newWorker.State, newWorker.CreatedMS = "t8", 108, "live", 210
	newWorker.Labels = map[string]string{herdr.RoundLabel: f.reg.RoundID, herdr.LaunchLabel: rev.ID}
	f.core.Set(newWorker)
	resume <- struct{}{}
	if got := <-done; got.code != 1 || !strings.Contains(got.stderr, "unverified") {
		t.Fatalf("dispatch followed a replacement: %+v", got)
	}
	f.core.Before = nil
	before = snapshot(t, f.dir)
	f.success("agents", "send", "orchestrator", "--text", "Resume now")
	newWorker.PID++
	f.core.Set(newWorker)
	f.refuse(1, "agents", "send", "orchestrator", "--text", "wrong launch")
	f.refuse(1, "agents", "read", "orchestrator")
	if snapshot(t, f.dir) != before {
		t.Fatal("a direct command created a cursor or event")
	}
	var effects []string
	for _, q := range f.core.Calls() {
		switch q.Method {
		case "hello", "terminal.get":
			continue
		case "terminal.read":
			effects = append(effects, "read "+q.Address)
		case "terminal.send":
			effects = append(effects, q.Address+":"+q.Condition+":"+q.Text)
		default:
			t.Errorf("unexpected side effect %+v", q)
		}
	}
	want := []string{
		"t1:idle:Read PLAN.md and start.", "t2::/new", "t2::/name wf-spec",
		"t4:idle:/clear", "t4:idle:/usage", "t2::work without confirmation",
		"read t2", "read t2", "t1:working:Hold now", "t8:idle:Resume now",
	}
	if strings.Join(effects, "|") != strings.Join(want, "|") {
		t.Fatalf("received %q, want %q", effects, want)
	}

	t.Run("caller and read share the budget", func(t *testing.T) {
		f := asCore(newFixture(t))
		f.as(orch)
		f.clock = clocktest.New(fixtureNow)
		f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
			// Two hello/get pairs, then the read. The last two seconds
			// expire before Core replies with the screen.
			f.clock.Advance(2 * time.Second) // clock-bound
			if q.Method == "terminal.read" {
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-time.After(5 * time.Second): // clock-bound
					return errors.New("read budget restarted")
				}
			}
			return nil
		}
		got := f.invoke("agents", "read", "reviewer")
		if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "time") ||
			len(f.core.Calls()) != 5 || f.clock.Count(10*time.Second) != 1 { // clock-bound
			t.Fatalf("read deadline: %+v, calls %v, clock %v", got, f.core.Calls(), f.clock.Asked())
		}
	})
}

// Start a real CLI wait. The tick barrier proves identity resolution and
// registration of the running wait have finished before we change callers.
func (f *coreRound) coreWait() *running { return f.startCoreWait(nil) }

func (f *coreRound) startCoreWait(stdout io.Writer) *running {
	t := f.t
	t.Helper()
	f.clock = clocktest.New(fixtureNow)
	w := &running{t: t, clock: f.clock, stdout: &buffer{}, stderr: &buffer{}, signals: make(chan os.Signal, 1), done: make(chan struct{})}
	env := f.env([]string{"wait", "--limit", "60"}, w.stdout, w.stderr)
	env.Herdr = f.core
	if stdout != nil {
		env.Stdout = stdout
	}
	env.Signals = w.signals
	go func() { w.code = Main(env); close(w.done) }()
	t.Cleanup(func() {
		if !w.ended() {
			w.signals <- syscall.SIGTERM
			w.result()
		}
	})
	w.ticked(0)
	return w
}

func TestCoreRecipientCursorOrdering(t *testing.T) {
	t.Run("prompt before wait", func(t *testing.T) {
		f := asCore(newFixture(t))
		f.itemA()
		f.as(orch)
		f.core.Before = func(_ context.Context, q herdrtest.Request) error {
			if q.Method != "terminal.send" {
				return nil
			}
			file, err := os.OpenFile(f.at("state", "events.lock"), os.O_WRONLY, 0)
			if err != nil {
				return err
			}
			defer file.Close()
			if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				return fmt.Errorf("log still locked: %w", err)
			}
			locked, err := (&cursors.Store{Dir: f.at("state", "cursors")}).Lock("wf-spec", -1, nil)
			if locked != nil {
				locked.Unlock()
			}
			if !errors.Is(err, cursors.ErrBusy) {
				return errors.New("recipient lock not held")
			}
			data, err := os.ReadFile(f.at("board", "events.jsonl"))
			if err != nil || !strings.Contains(string(data), `"type":"item.assigned"`) {
				return errors.New("missing append")
			}
			return nil
		}
		f.success("assign", "A", "--to", "wf-spec", "--step", "design")
		if got := f.core.Accepted(); len(got) != 1 || got[0].Address != "t2" || got[0].Text != "factory: A design is assigned to you by wf-orchestrator. Read it with: factory show A" {
			t.Fatalf("assignment: %v", got)
		}
		if f.record("wf-spec") != fmt.Sprintf("%d\n", f.seq()) {
			t.Fatal("missing prompted record")
		}
		f.as("wf-spec")
		w := f.coreWait()
		w.goesOn()
		w.advance(time.Minute) // clock-bound
		if got := w.result(); got.code != 0 || !strings.Contains(got.stdout, "nothing new") {
			t.Fatalf("redelivered prompt: %+v", got)
		}
		if got := f.success("inbox", "--since", "0"); !strings.Contains(got.stdout, "item.assigned") {
			t.Fatal("lost replay")
		}
	})
	t.Run("wait before answer", func(t *testing.T) {
		f := asCore(asking(t))
		f.as(orch)
		w := f.coreWait()
		w.goesOn()
		f.as("")
		f.success(answerThree...)
		if len(f.core.Accepted()) != 0 || f.record(orch) != "(no file)" {
			t.Fatal("sent to a running wait")
		}
		w.advance(tick)
		if got := w.result(); got.code != 0 || !strings.Contains(got.stdout, answeredLine) {
			t.Fatalf("lost answer: %+v", got)
		}
	})
	t.Run("prompt before inbox", func(t *testing.T) {
		f := asCore(asking(t))
		f.as("")
		f.success(answerThree...)
		if got := f.core.Accepted(); len(got) != 1 || got[0].Address != "t1" || got[0].Text != "factory: question 3 is answered by assistant. The answer: yes" {
			t.Fatalf("answer: %v", got)
		}
		f.as(orch)
		if f.success("inbox").stdout != "nothing new\n" {
			t.Fatal("inbox repeated the answer")
		}
	})
	t.Run("approval and its answer", func(t *testing.T) {
		base, dir := approvable(t)
		f := asCore(base)
		f.readRound("design", at(f.head(dir)))
		f.as(orch)
		f.success("inbox")
		f.success("ask", "--approval", "A", "design")
		f.as("")
		start := f.seq()
		f.success("approve", "A", "design")
		if got := f.core.Accepted(); len(got) != 1 || got[0].Address != "t1" || !strings.Contains(got[0].Text, "design of A is approved") {
			t.Fatalf("approval: %v", got)
		}
		if f.record(orch) != fmt.Sprintf("%d\n%d\n", start+1, start+2) {
			t.Fatal("partial prompt record")
		}
		f.as(orch)
		if f.success("inbox").stdout != "nothing new\n" {
			t.Fatal("approval repeated")
		}
	})
	t.Run("no self prompt", func(t *testing.T) {
		f := asCore(newFixture(t))
		f.as(orch)
		f.addItem("A", "event-log", "event-log", "demo")
		f.success("assign", "A", "--to", orch, "--step", "preparation")
		if len(f.core.Accepted()) != 0 {
			t.Fatal("sent to self")
		}
	})
	t.Run("cursor storage failure", func(t *testing.T) {
		f := asCore(asking(t))
		f.as("")
		f.write(f.at("state", "cursors"), "")
		r := f.invoke(answerThree...)
		if r.code != 0 || !strings.Contains(r.stderr, ".lock") || !strings.Contains(r.stderr, ".prompted") || len(f.core.Accepted()) != 1 {
			t.Fatalf("fallback: %+v", r)
		}
	})
}

func TestCoreUnconfirmedPrompt(t *testing.T) {
	t.Run("blocked assignment", func(t *testing.T) {
		f := asCore(newFixture(t))
		f.itemA()
		f.as(orch)
		f.core.Report("t2", "blocked", 101)
		got := f.invoke("assign", "A", "--to", "wf-spec", "--step", "design")
		if got.code != 0 || !strings.Contains(got.stderr, "wf-spec") ||
			!strings.Contains(got.stderr, "factory: A design is assigned to you") ||
			!strings.Contains(got.stderr, "factory inbox") || len(f.core.Accepted()) != 0 {
			t.Fatalf("missing local warning or unexpected input: %+v", got)
		}
		f.as("wf-spec")
		if got := f.success("inbox"); !strings.Contains(got.stdout, "item.assigned") {
			t.Fatalf("missing assignment: %+v", got)
		}
	})
	for _, mode := range []string{"blocked", "error", "unknown", "not ready", "refused", "lost reply", "false", "absent", "timeout"} {
		for _, reader := range []string{"inbox", "wait"} {
			t.Run(mode+"/"+reader, func(t *testing.T) {
				f := asCore(asking(t))
				f.as("")
				wantCalls := 1
				switch mode {
				case "blocked", "error", "unknown":
					f.core.Report("t1", mode, 130)
					wantCalls = 0
				case "not ready":
					l := f.reg.Members[orch]
					l.Phase = roundpkg.Bound
					f.reg.Members[orch] = l
					f.save()
					wantCalls = 0
				case "refused":
					f.core.Before = func(_ context.Context, q herdrtest.Request) error {
						if q.Method == "terminal.send" {
							return &herdr.RPCError{Method: q.Method, Kind: "blocked"}
						}
						return nil
					}
				case "lost reply":
					f.core.After = func(_ context.Context, q herdrtest.Request) error {
						if q.Method == "terminal.send" {
							return herdr.ErrDisconnected
						}
						return nil
					}
				case "false":
					no := false
					f.core.SendResult = herdr.Submission{Started: &no}
				case "absent":
					f.core.SendResult = herdr.Submission{}
				case "timeout":
					clock := clocktest.New(fixtureNow)
					f.clock = clock
					f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
						switch q.Method {
						case "hello", "terminal.get":
							clock.Advance(3 * time.Second) // clock-bound
						case "terminal.send":
							clock.Advance(4 * time.Second) // clock-bound
							select {
							case <-ctx.Done():
								return ctx.Err()
							case <-time.After(5 * time.Second): // clock-bound
								return errors.New("budget restarted")
							}
						}
						return nil
					}
				}
				r := f.invoke(answerThree...)
				if r.code != 0 || !strings.Contains(r.stderr, "warning") || !strings.Contains(r.stderr, orch) || !strings.Contains(r.stderr, "inbox") || f.last().Type != "question.answered" || f.record(orch) != "(no file)" {
					t.Fatalf("unconfirmed delivery: %+v", r)
				}
				if mode == "timeout" && (!strings.Contains(r.stderr, "time") || f.clock.Count(10*time.Second) != 1) { // clock-bound
					t.Fatalf("expected a single deadline: %+v %v", r, f.clock.Asked())
				}
				n := 0
				for _, q := range f.core.Calls() {
					if q.Method == "terminal.send" {
						n++
					}
				}
				if n != wantCalls {
					t.Fatalf("got %d sends, want %d", n, wantCalls)
				}
				if mode == "lost reply" && len(f.core.Accepted()) != 1 {
					t.Fatal("lost reply did not follow input")
				}
				f.core.Before = nil
				f.core.After = nil
				f.clock = nil
				f.after = time.After
				if mode == "not ready" {
					l := f.reg.Members[orch]
					l.Phase = roundpkg.Ready
					f.reg.Members[orch] = l
					f.save()
				}
				f.as(orch)
				argv := []string{reader}
				if reader == "wait" {
					argv = append(argv, "--limit", "1")
				}
				if got := f.success(argv...); !strings.Contains(got.stdout, answeredLine) {
					t.Fatalf("unread answer lost: %+v", got)
				}
			})
		}
	}
}
