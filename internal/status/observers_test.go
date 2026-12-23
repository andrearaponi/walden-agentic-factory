package status

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// observerStatus is a round with an orchestrator in t1, the holder of the open
// item in t2 and a free reviewer in t3.
type observerStatus struct {
	t    *testing.T
	f    *factoryBuilder
	team *herdrtest.Team
}

func newObserverStatus(t *testing.T) *observerStatus {
	t.Helper()
	f := newFactory(t, "t-orch\torchestrator\tpi\nt-impl\timplementer\tpi\nt-rev\treviewer\tpi\n")
	f.openLog("2026-12-09T10:00:00.000Z", "wf-r")
	f.addItem("2026-12-09T10:01:00.000Z", "A", "A", "feature", "a",
		map[string]any{"repo": "app", "path": "wt/app/a", "branch": "a", "base": "origin/main"})
	f.appendEvent("2026-12-09T10:02:00.000Z", "t-orch", "item.assigned", strPtr("A"), map[string]any{"to": "t-impl", "step": "design"}, "")
	return &observerStatus{t, f, herdrtest.RegisterTeam(t, f.dir, nil)}
}

// change edits the record of one worker in Core.
func (o *observerStatus) change(name string, edit func(*herdr.Terminal)) {
	record := o.team.Records[name]
	record.Labels = maps.Clone(record.Labels)
	edit(&record)
	o.team.Core.Set(record)
}

func (o *observerStatus) block() {
	o.f.appendEvent("2026-12-09T10:03:00.000Z", "t-orch", "question.asked", strPtr("A"),
		map[string]any{"number": 1, "audience": "operator", "blocking": true, "question": "Which one?"}, "")
}

func (o *observerStatus) read(audience string, core herdr.Client) (*Result, string) {
	o.t.Helper()
	opts := testOpts(time.Date(2026, 12, 9, 10, 10, 0, 0, time.UTC))
	opts.Herdr, opts.Audience = core, audience
	if core == nil {
		opts.Herdr = o.team.Core
	}
	return renderText(o.t, o.f.dir, opts)
}

func (o *observerStatus) agent(res *Result, name string) Agent {
	o.t.Helper()
	for _, a := range res.Data.Agents {
		if a.Name == name {
			return a
		}
	}
	o.t.Fatalf("no agent %s", name)
	return Agent{}
}

func sortedKeys[V any](m map[string]V) []string {
	var keys []string
	for key := range m {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// about are the attention lines of one worker.
func about(res *Result, name string) []string {
	var out []string
	for _, line := range res.Data.Attention {
		if strings.HasPrefix(line, name+": ") {
			out = append(out, line)
		}
	}
	return out
}

// lines are the attention lines that hold a word.
func lines(res *Result, word string) []string {
	var out []string
	for _, line := range res.Data.Attention {
		if strings.Contains(line, word) {
			out = append(out, line)
		}
	}
	return out
}

func kept(r *herdr.Terminal)     { r.Keep = true }
func replaced(r *herdr.Terminal) { r.PID = 999 }
func lost(r *herdr.Terminal)     { r.Reason = "signaled" }
func noPID(r *herdr.Terminal)    { r.PID = 0 }
func ended(r *herdr.Terminal)    { r.State, r.Status, r.FinishedMS = "finished", "", 500 }
func endedKept(r *herdr.Terminal) {
	ended(r)
	r.Keep = true
}
func strangeFinished(r *herdr.Terminal) {
	ended(r)
	delete(r.Labels, herdr.LaunchLabel)
}

const (
	keptCause       = "keep is set on the terminal t2 of t-impl, so the round refuses it (a pane of the Herdr window is one example of what sets it)"
	replacedCause   = "the program in the terminal t2 of t-impl is not the one that was registered"
	lostCause       = "the program of t-impl in its terminal t2 was lost, and Core may bring the terminal back"
	unverifiedCause = "the terminal t2 of t-impl could not be verified"
	endedKeptCause  = "the program of t-impl has ended, and the record of its terminal t2 is still there because keep is set"
)

func TestObserversStatusStates(t *testing.T) {
	for _, c := range []struct {
		name, status, cause, word string
		change                    func(*herdr.Terminal)
	}{
		{"kept", "?", keptCause, "idle", kept},
		{"replaced", "not running", replacedCause, "idle", replaced},
		{"lost", "not running", lostCause, "idle", lost},
		{"unverified", "?", unverifiedCause, "idle", noPID},
		{"finished with changed labels", "?", unverifiedCause, "unknown", strangeFinished},
		{"ended and kept", "not running", endedKeptCause, "unknown", endedKept},
		{"ended", "not running", "", "", ended},
		{"verified", "idle", "", "", func(*herdr.Terminal) {}},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := newObserverStatus(t)
			o.change("t-impl", c.change)
			res, text := o.read("", nil)
			got := o.agent(res, "t-impl")
			if got.Status != c.status || got.Cause != c.cause || got.Word != c.word || got.TakenByPane != "" {
				t.Fatalf("agent %+v", got)
			}
			for _, other := range []string{"t-orch", "t-rev"} {
				if a := o.agent(res, other); a != (Agent{Name: other, Role: a.Role, Status: "idle"}) {
					t.Fatalf("another worker: %+v", a)
				}
			}
			worker := about(res, "t-impl")
			if c.cause == "" {
				if len(worker) != 0 || strings.Contains(text, "<- keep") {
					t.Fatalf("a line: %q", worker)
				}
			} else if len(worker) != 1 || !strings.HasPrefix(worker[0], "t-impl: "+c.cause+". ") || !strings.Contains(text, "<- "+c.cause) {
				t.Fatalf("lines %q\n%s", worker, text)
			}

			// Format 1 has the keys that it had.
			var raw bytes.Buffer
			if err := FormatJSON(&raw, res.Data); err != nil {
				t.Fatal(err)
			}
			var top map[string]json.RawMessage
			var agents struct{ Agents []map[string]any }
			if err := json.Unmarshal(raw.Bytes(), &top); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(raw.Bytes(), &agents); err != nil {
				t.Fatal(err)
			}
			want := []string{"agents", "at", "attention", "disk_free_gb", "events", "factory", "format", "herdr", "items", "paused_since", "resources", "round", "waiting"}
			if got := sortedKeys(top); !slices.Equal(got, want) {
				t.Fatalf("keys %v", got)
			}
			for _, a := range agents.Agents {
				if got := sortedKeys(a); !slices.Equal(got, []string{"name", "role", "status"}) {
					t.Fatalf("agent keys %v", got)
				}
			}
		})
	}
}

// A launch that was never ready is not to be sent work after its release.
func TestObserversStatusNeverReady(t *testing.T) {
	for _, phase := range []round.LaunchPhase{round.Ready, round.Bound} {
		o := newObserverStatus(t)
		lock, err := o.team.Folder.LockLaunches()
		if err != nil {
			t.Fatal(err)
		}
		l := o.team.Register.Members["t-impl"]
		l.Phase = phase
		o.team.Register.Members["t-impl"] = l
		if err := lock.Save(o.team.Register); err != nil {
			t.Fatal(err)
		}
		lock.Close()
		o.change("t-impl", kept)
		res, _ := o.read("", nil)
		worker := about(res, "t-impl")
		if len(worker) != 1 || strings.HasSuffix(worker[0], "and send it no prompt.") != (phase == round.Bound) {
			t.Fatalf("%s: %q", phase, worker)
		}
	}
}

func TestObserversStatusConflict(t *testing.T) {
	foreign := herdr.Terminal{Name: "t-impl", Address: "t9", State: "live", Status: "working", PID: 7, CreatedMS: 1}
	for _, c := range []struct {
		name string
		own  func(*herdr.Terminal) // nil: the own record is gone
	}{
		{"beside a finished own record", ended},
		{"beside a finished own record that is kept", endedKept},
		{"without an own record", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			o := newObserverStatus(t)
			records := []herdr.Terminal{o.team.Records["t-orch"], o.team.Records["t-rev"], foreign}
			if c.own != nil {
				record := o.team.Records["t-impl"]
				c.own(&record)
				records = append(records, record)
			}
			res, _ := o.read("", herdrtest.NewCore("one", records...))
			got := o.agent(res, "t-impl")
			if got != (Agent{Name: "t-impl", Role: "implementer", Status: "not running", TakenByPane: "t9"}) {
				t.Fatalf("agent %+v", got)
			}
			if want := []string{"t-impl: another terminal has this name; it is not this factory's"}; !slices.Equal(about(res, "t-impl"), want) {
				t.Fatalf("lines %q", res.Data.Attention)
			}
		})
	}
}

const (
	promptIt = ": the orchestrator may have stopped, prompt it"
	blocked  = "nobody is working and 1 blocking question(s) wait on the operator"
)

func TestObserversNobodyWorking(t *testing.T) {
	word := func(edit func(*herdr.Terminal), status string) func(*herdr.Terminal) {
		return func(r *herdr.Terminal) {
			edit(r)
			r.Status = status
		}
	}
	type change = map[string]func(*herdr.Terminal)
	for _, c := range []struct {
		name  string
		edits change
		idle  bool
		says  string // the open round without a blocking question
	}{
		{"kept, idle", change{"t-impl": word(kept, "idle")}, true, "a person has to release t-impl" + promptIt},
		{"kept, working", change{"t-impl": word(kept, "working")}, false, ""},
		{"kept, unknown", change{"t-impl": word(kept, "")}, false, ""},
		{"unverified, idle", change{"t-impl": word(noPID, "idle")}, true, "a person has to look at t-impl" + promptIt},
		{"unverified, working", change{"t-impl": word(noPID, "working")}, false, ""},
		{"unverified, unknown", change{"t-impl": word(noPID, "")}, false, ""},
		{"unverified, finished", change{"t-impl": strangeFinished}, true, "a person has to look at t-impl" + promptIt},
		{"lost, working", change{"t-impl": word(lost, "working")}, true, "nothing waits on the operator" + promptIt},
		{"replaced, working", change{"t-impl": word(replaced, "working")}, true, "nothing waits on the operator" + promptIt},
		{"kept orchestrator", change{"t-orch": kept}, true, "a person has to release t-orch"},
		{"unverified orchestrator", change{"t-orch": noPID}, true, "a person has to look at t-orch"},
		{"lost orchestrator", change{"t-orch": lost}, true, "nothing waits on the operator"},
		{"two workers", change{"t-impl": kept, "t-rev": noPID}, true, "a person has to release t-impl and look at t-rev" + promptIt},
	} {
		for _, other := range []string{"idle", "unknown"} {
			for _, blocking := range []bool{false, true} {
				name := c.name + ", other " + other
				if blocking {
					name += ", blocking"
				}
				t.Run(name, func(t *testing.T) {
					o := newObserverStatus(t)
					// The worker that no case changes reports the other word.
					free := "t-rev"
					if c.edits[free] != nil {
						free = "t-orch"
					}
					o.change(free, func(r *herdr.Terminal) { r.Status = strings.Replace(other, "unknown", "", 1) })
					for worker, edit := range c.edits {
						o.change(worker, edit)
					}
					if blocking {
						o.block()
					}
					res, _ := o.read("", nil)
					var want []string
					switch {
					case !c.idle || other == "unknown":
					case blocking:
						want = []string{blocked}
					default:
						want = []string{"nobody is working, 1 item(s) are open and " + c.says}
					}
					if got := lines(res, "nobody is working"); !slices.Equal(got, want) {
						t.Fatalf("got %q, want %q", got, want)
					}
				})
			}
		}
	}
}

func TestObserversHeldAndClosed(t *testing.T) {
	event := func(typ string) func(*observerStatus) {
		return func(o *observerStatus) {
			o.f.appendEvent("2026-12-09T10:05:00.000Z", "assistant", typ, nil, map[string]any{}, "")
		}
	}
	// The file alone closes a round too: a close can stop between the file and the event.
	file := func(o *observerStatus) {
		path := filepath.Join(o.f.dir, "state", "closed")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			o.t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			o.t.Fatal(err)
		}
	}
	rounds := []struct {
		name, pending string
		apply         []func(*observerStatus)
	}{
		{"held", "held", []func(*observerStatus){event("round.hold")}},
		{"closed", "closed", []func(*observerStatus){event("round.closed")}},
		{"held and closed", "closed", []func(*observerStatus){event("round.hold"), event("round.closed")}},
		{"closed by the file", "closed", []func(*observerStatus){file}},
	}
	for _, round := range rounds {
		for _, blocking := range []bool{false, true} {
			// The fact of the round with a holder that is verified and idle.
			build := func(t *testing.T) *observerStatus {
				o := newObserverStatus(t)
				if blocking {
					o.block()
				}
				for _, apply := range round.apply {
					apply(o)
				}
				return o
			}
			control, _ := build(t).read("assistant", nil)
			fact := func(res *Result) []string {
				return append(lines(res, "nobody is working"), lines(res, "paused")...)
			}
			if len(fact(control)) != 1 {
				t.Fatalf("%s: control %q", round.name, control.Data.Attention)
			}
			for _, c := range []struct {
				name, cause string
				change      func(*herdr.Terminal)
			}{{"kept", keptCause, kept}, {"unverified", unverifiedCause, noPID}} {
				t.Run(round.name+", "+c.name, func(t *testing.T) {
					o := build(t)
					o.change("t-impl", c.change)
					res, text := o.read("assistant", nil)
					if got := about(res, "t-impl"); !slices.Equal(got, []string{"t-impl: " + c.cause}) {
						t.Fatalf("worker line %q", got)
					}
					if got, want := fact(res), fact(control); !slices.Equal(got, want) {
						t.Fatalf("fact %q, want %q", got, want)
					}
					if res.Pending == nil || res.Pending.State != round.pending || !strings.Contains(text, "no action") {
						t.Fatalf("pending %+v\n%s", res.Pending, text)
					}
				})
			}
		}
	}
}
