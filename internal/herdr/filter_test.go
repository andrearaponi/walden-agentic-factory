package herdr_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// filtered is a round of two ready workers, wf-spec in t1 and wf-rev in t2,
// watched through the feed that a wait and serve use.
type filtered struct {
	t    *testing.T
	team *herdrtest.Team
	clk  *clocktest.Clock
	feed *herdr.Feed
	seq  uint64
}

func filterRound(t *testing.T) *filtered {
	t.Helper()
	dir := t.TempDir()
	rows := "wf-spec\tspec\tpi\tnone\nwf-rev\treviewer\tpi\tnone\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(rows), 0600); err != nil {
		t.Fatal(err)
	}
	return &filtered{t: t, team: herdrtest.RegisterTeam(t, dir, nil), clk: clocktest.New(time.Unix(1000, 0)), seq: 1000}
}

// outside gives a worker's terminal the label of another round.
func (w *filtered) outside(name string, finished bool) herdr.Terminal {
	record := w.team.Records[name]
	record.Labels = maps.Clone(record.Labels)
	record.Labels[herdr.RoundLabel] = "another"
	if finished {
		record = finishedRecord(record)
	}
	w.team.Core.Set(record)
	return record
}

// gone leaves Core without the terminal of a worker.
func (w *filtered) gone(name string) {
	var rest []herdr.Terminal
	for other, record := range w.team.Records {
		if other != name {
			rest = append(rest, record)
		}
	}
	before := w.team.Core
	w.team.Core = herdrtest.NewCore("one", rest...)
	w.team.Core.Before, w.team.Core.After = before.Before, before.After
}

func (w *filtered) follow(client herdr.Client) {
	w.t.Helper()
	if client == nil {
		client = w.team.Core
	}
	w.feed = herdr.Follow(context.Background(), client, w.team.Register, w.clk.Now, w.clk.After)
	w.t.Cleanup(w.feed.Close)
}

func (w *filtered) next() herdr.Projection {
	w.t.Helper()
	select {
	case u, ok := <-w.feed.Updates():
		if _, err := w.feed.Apply(u, ok, w.team.Register); err != nil {
			w.t.Fatalf("feed: %v", err)
		}
	case <-time.After(20 * time.Second): // clock-bound
		w.t.Fatal("no update")
	}
	view, err := w.feed.View(w.team.Register)
	if err != nil {
		w.t.Fatal(err)
	}
	return view
}

func (w *filtered) publish(e herdr.Event) {
	w.seq++
	e.Seq = w.seq
	if e.Missed != nil {
		e.Missed.Seq = w.seq
	}
	w.team.Core.Publish(w.team.Register.RoundID, e)
}

// missed publishes a replacement that holds only the named workers.
func (w *filtered) missed(names ...string) {
	snap := herdr.Snapshot{Terminals: []herdr.Terminal{}}
	for _, name := range names {
		snap.Terminals = append(snap.Terminals, w.team.Records[name])
	}
	w.publish(herdr.Event{Kind: "missed", Missed: &snap})
}

func (w *filtered) lists() int {
	n := 0
	for _, q := range w.team.Core.Calls() {
		if q.Method == "terminal.list" {
			if !q.All {
				w.t.Fatal("a partial list")
			}
			n++
		}
	}
	return n
}

// want compares one worker with a hand-written reading: live, gone or
// unverified.
func (w *filtered) want(view herdr.Projection, name, reading string) {
	w.t.Helper()
	m, c := view.Member(name), view.Condition(name)
	ok := false
	switch reading {
	case "live":
		ok = m.Presence == herdr.Live && c.State == herdr.Matching
	case "gone":
		ok = m.Presence == herdr.Absent && c.State == herdr.NoState
	case "unverified":
		ok = m.Presence == herdr.Mismatch && c.State == herdr.Unverified && view.Conflict(name) == ""
	}
	if !ok {
		w.t.Fatalf("%s: want %s, got %+v %+v", name, reading, m, c)
	}
}

func TestObserversMissingAtStart(t *testing.T) {
	for _, c := range []struct {
		name    string
		prepare func(*filtered)
		lists   int
		rev     string
	}{
		{"nothing missing", func(*filtered) {}, 0, "live"},
		{"label changed", func(w *filtered) { w.outside("wf-rev", false) }, 1, "unverified"},
		{"finished outside the filter", func(w *filtered) { w.outside("wf-rev", true) }, 1, "unverified"},
		{"not in Core", func(w *filtered) { w.gone("wf-rev") }, 1, "gone"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := filterRound(t)
			c.prepare(w)
			w.follow(nil)
			view := w.next()
			w.want(view, "wf-spec", "live")
			w.want(view, "wf-rev", c.rev)
			if got := w.lists(); got != c.lists {
				t.Fatalf("%d lists, want %d", got, c.lists)
			}
		})
	}
	// A reserved launch has no address, so it counts in no case.
	w := filterRound(t)
	lock, err := w.team.Folder.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.team.Register.Reserve("wf-new", "spec", "pi", "/tools/pi"); err != nil {
		t.Fatal(err)
	}
	if err := lock.Save(w.team.Register); err != nil {
		t.Fatal(err)
	}
	lock.Close()
	w.follow(nil)
	view := w.next()
	if view.Member("wf-new").Presence != herdr.Pending || w.lists() != 0 {
		t.Fatalf("reserved launch: %+v, %d lists", view.Member("wf-new"), w.lists())
	}
}

// barrier holds the first list until the test lets it go.
type barrier struct {
	asked, release chan struct{}
	once           sync.Once
}

func holdList(core *herdrtest.Core) *barrier {
	b := &barrier{asked: make(chan struct{}), release: make(chan struct{})}
	core.Before = func(ctx context.Context, q herdrtest.Request) error {
		if q.Method != "terminal.list" {
			return nil
		}
		b.once.Do(func() { close(b.asked) })
		select {
		case <-b.release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return b
}

func (b *barrier) wait(t *testing.T) {
	t.Helper()
	select {
	case <-b.asked:
	case <-time.After(20 * time.Second): // clock-bound
		t.Fatal("no list was asked")
	}
}

func TestObserversMissingAfterGap(t *testing.T) {
	t.Run("label changed", func(t *testing.T) {
		w := filterRound(t)
		w.follow(nil)
		w.want(w.next(), "wf-rev", "live")
		w.outside("wf-rev", false)
		w.missed("wf-spec")
		view := w.next()
		for view.Condition("wf-rev").State == herdr.Matching {
			view = w.next() // the change in the store is a fact of its own
		}
		w.want(view, "wf-rev", "unverified")
		w.want(view, "wf-spec", "live")
		if w.lists() != 1 {
			t.Fatalf("%d lists", w.lists())
		}
	})
	t.Run("not in Core", func(t *testing.T) {
		w := filterRound(t)
		list := herdrtest.NewCore("one", w.team.Records["wf-spec"])
		w.follow(lister{w.team.Core, list})
		w.want(w.next(), "wf-rev", "live")
		w.missed("wf-spec")
		view := w.next()
		w.want(view, "wf-rev", "gone")
		w.want(view, "wf-spec", "live")
		if n := len(list.Calls()); n != 2 {
			t.Fatalf("%d requests on the list connection", n)
		}
	})
	t.Run("nothing missing", func(t *testing.T) {
		w := filterRound(t)
		w.follow(nil)
		w.next()
		w.missed("wf-spec", "wf-rev")
		view := w.next()
		w.want(view, "wf-rev", "live")
		if w.lists() != 0 {
			t.Fatalf("%d lists", w.lists())
		}
	})
	t.Run("never seen", func(t *testing.T) {
		w := filterRound(t)
		w.gone("wf-rev")
		w.follow(nil)
		w.want(w.next(), "wf-rev", "gone")
		if w.lists() != 1 {
			t.Fatalf("%d lists at the start", w.lists())
		}
		w.missed("wf-spec")
		w.want(w.next(), "wf-rev", "gone")
		if w.lists() != 1 {
			t.Fatalf("%d lists for a worker that the stream never saw", w.lists())
		}
	})
	// The stream itself brought the worker, after the subscription.
	t.Run("started after the stream", func(t *testing.T) {
		w := filterRound(t)
		record := w.team.Records["wf-rev"]
		w.gone("wf-rev")
		w.follow(nil)
		w.want(w.next(), "wf-rev", "gone")
		w.publish(herdr.Event{Kind: "created", Address: "t2", Record: &record})
		w.want(w.next(), "wf-rev", "live")
		w.outside("wf-rev", false)
		w.missed("wf-spec")
		view := w.next()
		for view.Condition("wf-rev").State == herdr.Matching {
			view = w.next() // the change in the store is a fact of its own
		}
		w.want(view, "wf-rev", "unverified")
		if w.lists() != 2 {
			t.Fatalf("%d lists", w.lists())
		}
	})
	t.Run("ended and then missing", func(t *testing.T) {
		w := filterRound(t)
		w.follow(nil)
		w.next()
		w.publish(herdr.Event{Kind: "finished", Address: "t2"})
		w.want(w.next(), "wf-rev", "gone")
		w.missed("wf-spec")
		w.want(w.next(), "wf-rev", "gone")
		if w.lists() != 0 {
			t.Fatalf("%d lists", w.lists())
		}
	})
	// A fact of the stream wins over the list, also one that arrives while the
	// list is pending. Both orders, for both cases.
	for _, gap := range []bool{false, true} {
		for _, fact := range []string{"returned", "finished"} {
			for _, during := range []bool{true, false} {
				name := fact
				if gap {
					name += " after missed facts"
				}
				if during {
					name += " while the list is pending"
				}
				t.Run(name, func(t *testing.T) {
					w := filterRound(t)
					original := w.team.Records["wf-rev"]
					if !gap {
						w.outside("wf-rev", false)
					}
					b := holdList(w.team.Core)
					w.follow(nil)
					if gap {
						w.next()
						w.missed("wf-spec")
					}
					b.wait(t)
					later := func() {
						if fact == "returned" {
							record := original
							w.publish(herdr.Event{Kind: "created", Address: "t2", Record: &record})
						} else {
							w.publish(herdr.Event{Kind: "finished", Address: "t2"})
						}
					}
					if during {
						later()
					}
					close(b.release)
					w.want(w.next(), "wf-rev", "unverified")
					if !during {
						later()
					}
					want := "gone"
					if fact == "returned" {
						want = "live"
					}
					view := w.next()
					w.want(view, "wf-rev", want)
					w.want(view, "wf-spec", "live")
				})
			}
		}
	}
}

// lister sends the list of a feed to another client, so that a list can come
// through the real decoder while the stream stays in memory.
type lister struct {
	stream, list herdr.Client
}

func (l lister) Open(ctx context.Context, o herdr.OpenOptions) (herdr.Session, error) {
	if slices.Equal(o.Required, []string{"terminal.list"}) {
		return l.list.Open(ctx, o)
	}
	return l.stream.Open(ctx, o)
}

func TestObserversListFailure(t *testing.T) {
	for _, failure := range []string{"error", "malformed foreign record", "no answer"} {
		for _, gap := range []bool{false, true} {
			// The worker that is missing may as well have ended: without a
			// list nothing says so.
			for _, absent := range []bool{false, true} {
				name := failure
				if gap {
					name += " after missed facts"
				}
				if absent {
					name += " for a worker that is not in Core"
				}
				t.Run(name, func(t *testing.T) {
					w := filterRound(t)
					if !gap {
						if absent {
							w.gone("wf-rev")
						} else {
							w.outside("wf-rev", false)
						}
					}
					var client herdr.Client = w.team.Core
					asked := make(chan struct{}, 1)
					switch failure {
					case "error":
						w.team.Core.Before = func(_ context.Context, q herdrtest.Request) error {
							if q.Method == "terminal.list" {
								return herdr.ErrDisconnected
							}
							return nil
						}
					case "no answer":
						w.team.Core.Before = func(ctx context.Context, q herdrtest.Request) error {
							if q.Method != "terminal.list" {
								return nil
							}
							asked <- struct{}{}
							<-ctx.Done()
							return ctx.Err()
						}
					case "malformed foreign record":
						hello := strings.Replace(herdr.WireHello, "core-a", "one", 1)
						rows := `{"terminals":[{"address":"t9","state":"broken"}]}`
						scripted, _ := herdr.ScriptCore(t, herdr.ResultLine(1, hello), herdr.ResultLine(2, rows))
						client = lister{w.team.Core, scripted}
					}
					w.follow(client)
					if gap {
						w.next()
						w.missed("wf-spec")
					}
					if failure == "no answer" {
						select {
						case <-asked:
						case <-time.After(20 * time.Second): // clock-bound
							t.Fatal("no list was asked")
						}
						w.clk.Advance(10 * time.Second) // clock-bound
					}
					view := w.next()
					w.want(view, "wf-rev", "unverified")
					w.want(view, "wf-spec", "live")
					// The stream goes on for the other workers.
					w.publish(herdr.Event{Kind: "status", Address: "t1", Status: "working", StatusMS: 500})
					view = w.next()
					w.want(view, "wf-rev", "unverified")
					if got := view.Member("wf-spec"); got.Presence != herdr.Live || got.Status != "working" {
						t.Fatalf("the stream stopped: %+v", got)
					}
					if w.feed.Err() != nil {
						t.Fatal(w.feed.Err())
					}
				})
			}
		}
	}
	// The control: the same scripted list without the bad row is complete, so
	// the worker that it lacks has ended.
	w := filterRound(t)
	w.gone("wf-rev")
	hello := strings.Replace(herdr.WireHello, "core-a", "one", 1)
	scripted, _ := herdr.ScriptCore(t, herdr.ResultLine(1, hello), herdr.ResultLine(2, `{"terminals":[]}`))
	w.follow(lister{w.team.Core, scripted})
	w.want(w.next(), "wf-rev", "gone")
}

// counted counts the connections that a feed opens and closes.
type counted struct {
	herdr.Client
	opened, closed *atomic.Int32
}

type countedSession struct {
	herdr.Session
	once   *sync.Once
	closed *atomic.Int32
}

func (c counted) Open(ctx context.Context, o herdr.OpenOptions) (herdr.Session, error) {
	s, err := c.Client.Open(ctx, o)
	if err != nil {
		return nil, err
	}
	c.opened.Add(1)
	return countedSession{s, new(sync.Once), c.closed}, nil
}

func (s countedSession) Close() {
	s.once.Do(func() { s.closed.Add(1) })
	s.Session.Close()
}

func TestObserversListRelease(t *testing.T) {
	for _, gap := range []bool{false, true} {
		w := filterRound(t)
		if !gap {
			w.outside("wf-rev", false)
		}
		b := holdList(w.team.Core)
		c := counted{w.team.Core, new(atomic.Int32), new(atomic.Int32)}
		w.follow(c)
		if gap {
			w.next()
			w.missed("wf-spec")
		}
		b.wait(t)
		if c.opened.Load() != 2 || c.closed.Load() != 0 {
			t.Fatalf("gap=%v: %d opened, %d closed", gap, c.opened.Load(), c.closed.Load())
		}
		done := make(chan struct{})
		go func() { w.feed.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(20 * time.Second): // clock-bound
			t.Fatal("close waits for the list")
		}
		if c.closed.Load() != 2 {
			t.Fatalf("gap=%v: %d connections closed", gap, c.closed.Load())
		}
	}
}
