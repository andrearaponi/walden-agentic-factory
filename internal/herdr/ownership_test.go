package herdr_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func registered(t *testing.T) (*round.Folder, *round.Register, herdr.Terminal) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte("wf-spec\tspec\tpi\tnone\n"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lock, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	r, err := lock.Load("a")
	if err != nil {
		t.Fatal(err)
	}
	l, err := r.Reserve("wf-spec", "spec", "pi", "/cli/pi")
	if err != nil {
		t.Fatal(err)
	}
	l.Phase, l.Address, l.PID, l.CreatedMS, l.VerifiedMS = round.Ready, "t1", 123, 10, 15
	r.Members["wf-spec"] = l
	if err := lock.Save(r); err != nil {
		t.Fatal(err)
	}
	return f, r, herdr.Terminal{Name: "wf-spec", Address: "t1", Program: "/cli/pi", CWD: f.RealDir, State: "live", Status: "idle", PID: 123, CreatedMS: 10,
		Labels: map[string]string{"factory.round": r.RoundID, "factory.launch": l.ID}}
}

func TestCoreLocalTerminalProjection(t *testing.T) {
	_, r, original := registered(t)
	if _, err := r.Reserve("pending", "spec", "pi", "/cli/pi"); err != nil {
		t.Fatal(err)
	}
	old := original
	old.State = "finished"
	old.Reason = "exited"
	other := original
	other.Address = "t2"
	other.Status = "working"
	other.Labels = map[string]string{}
	remote := other
	remote.Address = "peer/t1"
	silent := original
	silent.Status = ""
	changed := original
	changed.PID++
	var unavailable herdr.Projection
	if unavailable.Available() || unavailable.Member("wf-spec").Presence != herdr.Unavailable {
		t.Fatal("an unavailable listing is not an empty set")
	}
	for _, tc := range []struct {
		name string
		rows []herdr.Terminal
		want herdr.Member
	}{
		{"empty", []herdr.Terminal{}, herdr.Member{Presence: herdr.Absent, Address: "t1"}},
		{"normal", []herdr.Terminal{original, remote}, herdr.Member{Presence: herdr.Live, Address: "t1", Status: "idle"}},
		{"silent", []herdr.Terminal{silent}, herdr.Member{Presence: herdr.Live, Address: "t1", Status: "unknown"}},
		{"finished", []herdr.Terminal{old}, herdr.Member{Presence: herdr.Finished, Address: "t1"}},
		{"finished-and-reused", []herdr.Terminal{other, old}, herdr.Member{Presence: herdr.Finished, Address: "t1", TakenBy: "t2"}},
		{"reused", []herdr.Terminal{other}, herdr.Member{Presence: herdr.Absent, Address: "t1", TakenBy: "t2"}},
		{"replacement", []herdr.Terminal{changed}, herdr.Member{Presence: herdr.Mismatch, Address: "t1", TakenBy: "t1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view, err := herdr.Project("a", r, herdr.Snapshot{Terminals: tc.rows})
			if err != nil {
				t.Fatal(err)
			}
			tc.want.LaunchID = r.Members["wf-spec"].ID
			if m := view.Member("wf-spec"); m != tc.want {
				t.Fatalf("got %+v, want %+v", m, tc.want)
			}
			if m := view.Member("pending"); m.Presence != herdr.Pending {
				t.Fatalf("missing reservation: %+v", m)
			}
		})
	}
	for _, rows := range [][]herdr.Terminal{nil, {original, original}, {original, other}} {
		if p, err := herdr.Project("a", r, herdr.Snapshot{Terminals: rows}); !errors.Is(err, herdr.ErrProtocol) || p.Available() {
			t.Fatalf("ambiguous list: %+v %v", p, err)
		}
	}
	if p, err := herdr.Project("b", r, herdr.Snapshot{Terminals: []herdr.Terminal{original}}); !errors.Is(err, herdr.ErrWrongCore) || p.Available() {
		t.Fatalf("wrong instance: %+v %v", p, err)
	}
	if p, err := herdr.Project("a", nil, herdr.Snapshot{Terminals: []herdr.Terminal{original}}); err != nil || p.Member("wf-spec").TakenBy != "t1" {
		t.Fatal("unregistered name claimed")
	}
}

func TestCoreControlTargetFence(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	for _, tc := range []string{"address", "core", "round", "launch", "program", "root-pid", "cwd", "created", "name", "kept", "recovery", "copied", "changed-during-get", "missing", "remote"} {
		t.Run(tc, func(t *testing.T) {
			f, r, term := registered(t)
			id := "a"
			switch tc {
			case "core":
				id = "b"
			case "round":
				term.Labels["factory.round"] = "elsewhere"
			case "launch":
				term.Labels["factory.launch"] = "new"
			case "address":
				term.Address = "t8"
			case "remote":
				term.Address = "peer/t1"
			case "root-pid":
				term.PID++
			case "created":
				term.CreatedMS++
			case "program":
				term.Program = "/bin/sh"
			case "cwd":
				term.CWD = "/another"
			case "name":
				term.Name = "wf-reviewer"
			case "kept":
				term.Keep = true
			case "recovery":
				term.Reason = "holder_lost"
			case "copied":
				data, err := os.ReadFile(filepath.Join(f.Dir, "state/terminals.json"))
				if err != nil {
					t.Fatal(err)
				}
				f, _, _ = registered(t)
				if err := os.WriteFile(filepath.Join(f.Dir, "state/terminals.json"), data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			core := herdrtest.NewCore(id, term)
			if tc == "missing" {
				core = herdrtest.NewCore(id)
			}
			if tc == "changed-during-get" {
				var once sync.Once
				core.After = func(_ context.Context, q herdrtest.Request) error {
					if q.Method == "terminal.get" {
						once.Do(func() {
							lock, err := f.LockLaunches()
							if err != nil {
								t.Fatal(err)
							}
							defer lock.Close()
							if err := r.Retire("wf-spec", 18); err != nil {
								t.Fatal(err)
							}
							if err := lock.Save(r); err != nil {
								t.Fatal(err)
							}
						})
					}
					return nil
				}
			}
			s, err := core.Open(ctx, herdr.OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			p, err := herdr.PinTarget(s, f, "wf-spec")
			if tc == "copied" || tc == "core" {
				if err == nil {
					t.Fatal("wrong folder or instance accepted")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				_, read := p.Read(ctx)
				_, send := p.Send(ctx, "text", herdr.Work)
				_, kill := p.Kill(ctx, true)
				remove := p.Remove(ctx)
				for _, refusal := range []error{read, send, kill, remove} {
					if !errors.Is(refusal, herdr.ErrUnverified) && !errors.Is(refusal, herdr.ErrNotFound) {
						t.Fatalf("not a target refusal: %v", refusal)
					}
				}
			}
			for _, q := range core.Calls() {
				if q.Method != "hello" && (q.Method != "terminal.get" || q.Address != "t1") {
					t.Fatalf("unverified call: %+v", q)
				}
			}
		})
	}
	t.Run("active target", func(t *testing.T) {
		f, _, term := registered(t)
		c := herdrtest.NewCore("a", term)
		s, err := c.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		p, err := herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Read(ctx); err != nil {
			t.Fatal(err)
		}
		if a, err := p.Send(ctx, "go", herdr.Work); err != nil || !a.Confirmed() {
			t.Fatalf("send: %+v %v", a, err)
		}
		for _, word := range []string{"blocked", "error", "unknown"} {
			c.Report("t1", word, 20)
			if _, err := p.Send(ctx, "go", herdr.Work); !errors.Is(err, herdr.ErrNotReady) {
				t.Fatalf("%s: %v", word, err)
			}
		}
		c.Report("t1", "working", 21)
		if _, err := p.Kill(ctx, false); !errors.Is(err, herdr.ErrWorking) {
			t.Fatalf("unforced kill: %v", err)
		}
		if _, err := p.Kill(ctx, true); err != nil {
			t.Fatal(err)
		}
		if err := p.Remove(ctx); err != nil {
			t.Fatal(err)
		}
		var calls []string
		for _, q := range c.Calls() {
			if q.Method != "terminal.get" {
				calls = append(calls, q.Method)
			}
		}
		if got := strings.Join(calls, ","); got != "hello,terminal.read,terminal.send,terminal.kill,terminal.rm" {
			t.Fatalf("calls: %s", got)
		}
	})
	t.Run("publication needs both files", func(t *testing.T) {
		f, r, term := registered(t)
		c := herdrtest.NewCore("a", term)
		s, err := c.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if err := os.WriteFile(filepath.Join(f.Dir, "team.tsv"), []byte("#off wf-spec\tspec\tpi\n"), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Send(ctx, "/new", herdr.Control); !errors.Is(err, herdr.ErrUnverified) {
			t.Fatalf("disabled role: %v", err)
		}
		lock, err := f.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Close()
		l := r.Members["wf-spec"]
		l.Phase = round.Bound
		r.Members["wf-spec"] = l
		if err := lock.Save(r); err != nil {
			t.Fatal(err)
		}
		p, err = herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Read(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Send(ctx, "go", herdr.Work); !errors.Is(err, herdr.ErrNotReady) {
			t.Fatalf("unready worker: %v", err)
		}
		if _, err := p.Send(ctx, "role", herdr.FallbackRole); err != nil {
			t.Fatal(err)
		}
		if sent := c.Accepted(); len(sent) != 1 || sent[0].Text != "role" || sent[0].Condition != "idle" {
			t.Fatalf("input: %+v", sent)
		}
	})
	t.Run("finished replacement", func(t *testing.T) {
		f, _, term := registered(t)
		term.State = "finished"
		term.PID++
		c := herdrtest.NewCore("a", term)
		s, err := c.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		p, err := herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		if err := p.Remove(ctx); !errors.Is(err, herdr.ErrUnverified) {
			t.Fatal("foreign finished record removed")
		}
		if got, err := s.Get(ctx, "t1"); err != nil || got.State != "finished" {
			t.Fatal("finished record gone")
		}
	})
	t.Run("foreground is not the root", func(t *testing.T) {
		f, r, term := registered(t)
		// Two real wire reads on one connector, with different foreground jobs.
		t.Setenv("PATH", t.TempDir())
		t.Setenv("ROOT", r.Root)
		t.Setenv("ROUND", r.RoundID)
		t.Setenv("LAUNCH", term.Labels["factory.launch"])
		body := `#!/bin/sh
set -eu
read -r hello
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"core":{"id":"a"},"version":"0.1.23","generation":1,"framed":false,"methods":["terminal.get","terminal.read"]}}'
for i in 2 4; do
 read -r get
 printf '%s\n' "{\"jsonrpc\":\"2.0\",\"id\":$i,\"result\":{\"name\":\"wf-spec\",\"address\":\"t1\",\"cwd\":\"$ROOT\",\"state\":\"live\",\"pid\":123,\"created_ms\":10,\"labels\":{\"factory.round\":\"$ROUND\",\"factory.launch\":\"$LAUNCH\"},\"argv\":[\"/cli/pi\"],\"foreground\":{\"pid\":$i}}}"
 read -r screen
 printf '{"jsonrpc":"2.0","id":%d,"result":{"text":"job %d","complete":true,"how":"screen"}}\n' "$((i+1))" "$i"
done
`
		if err := os.WriteFile(filepath.Join(os.Getenv("PATH"), "hc"), []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		client, err := herdr.FindCore()
		if err != nil {
			t.Fatal(err)
		}
		s, err := client.Open(ctx, herdr.OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		p, err := herdr.PinTarget(s, f, "wf-spec")
		if err != nil {
			t.Fatal(err)
		}
		for _, job := range []int{2, 4} {
			if got, err := p.Read(ctx); err != nil || got.Text != fmt.Sprintf("job %d", job) {
				t.Fatalf("foreground change: %+v %v", got, err)
			}
		}
	})
}
