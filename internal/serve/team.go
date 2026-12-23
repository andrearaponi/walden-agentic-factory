package serve

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// teamWatch belongs to the board loop. A sample reads only published, never
// the register, reducer or timer maps being changed by that loop.
type teamWatch struct {
	ctx    context.Context
	dir    string
	client herdr.Client
	now    func() time.Time
	after  func(time.Duration) <-chan time.Time
	stderr io.Writer
	state  *WatchState
	save   func() // writes state to disk

	feed        *herdr.Feed
	reg         *round.Register
	ready       map[string]bool
	badRegister bool
	suspended   map[string]bool // launch IDs, not names
	warned      map[string]bool
	published   atomic.Pointer[publication]
}

type publication struct {
	view   herdr.Projection
	source *herdr.Feed
}

func (w *teamWatch) snapshot() herdr.Projection {
	if p := w.published.Load(); p != nil && p.source.Err() == nil {
		return p.view
	}
	return herdr.Projection{}
}

func (w *teamWatch) updates() <-chan herdr.Update {
	return w.feed.Updates()
}

func (w *teamWatch) invalidate() {
	w.published.Store(nil)
	for name := range w.state.Agents {
		w.state.Lose(name)
	}
}

func (w *teamWatch) close() {
	w.invalidate()
	if w.feed != nil {
		w.feed.Close()
		w.feed = nil
	}
}

func (w *teamWatch) fail(err error) {
	w.close()
	if w.ctx.Err() != nil {
		return
	}
	for _, l := range w.reg.Members {
		w.suspended[l.ID] = true
	}
	fmt.Fprintf(w.stderr, "factory serve: warning: Herdr Core watch stopped: %v\n", err)
}

// readTeam checks only local files. A temporary failure withholds the live
// view but keeps receiving facts, so recovery needs no second subscription.
func (w *teamWatch) readTeam() error {
	f, err := round.Open(w.dir)
	if err != nil {
		return err
	}
	r, err := f.Terminals()
	if err != nil {
		return err
	}
	if w.reg != nil && (r == nil || r.RoundID != w.reg.RoundID || r.CoreID != w.reg.CoreID) {
		return errors.New("state/terminals.json no longer identifies the same round and Core")
	}
	team, err := f.Team()
	if err != nil {
		return err
	}
	ready := make(map[string]bool)
	for _, row := range team {
		if r.ReadyMember(row) {
			ready[row.Name] = true
		}
	}
	w.reg, w.ready = r, ready
	return nil
}

func (w *teamWatch) reload() {
	if err := w.readTeam(); err != nil {
		w.invalidate()
		if !w.badRegister {
			fmt.Fprintf(w.stderr, "factory serve: warning: cannot verify state/terminals.json and team.tsv: %v\n", err)
		}
		w.badRegister = true
		return
	}
	w.badRegister = false
	for name := range w.state.Agents {
		if !w.ready[name] {
			delete(w.state.Agents, name)
		}
	}
	// A keep ends with its launch.
	for name, launch := range w.state.Kept {
		if w.reg == nil || w.reg.Members[name].ID != launch {
			delete(w.state.Kept, name)
			w.save()
		}
	}
}

// Reconcile on the log tick and immediately before each stall notification.
// The stream starts with the first registration, even if serve started first.
func (w *teamWatch) reconcile() {
	if w.feed != nil {
		if err := w.feed.Err(); err != nil {
			w.fail(err)
		}
	}
	if w.ctx.Err() != nil {
		return
	}
	w.reload()
	if w.badRegister || w.reg == nil {
		return
	}
	if w.feed == nil {
		for _, l := range w.reg.Members {
			if !w.suspended[l.ID] {
				w.feed = herdr.Follow(w.ctx, w.client, w.reg, w.now, w.after)
				break
			}
		}
	}
	w.refresh()
}

func (w *teamWatch) take(update herdr.Update, ok bool) {
	if update.Replacement() {
		w.reload()
	}
	changed, err := w.feed.Apply(update, ok, w.reg)
	if err != nil {
		w.fail(err)
		return
	}
	if changed {
		w.refresh()
	}
}

// Refresh after each fact, not just at the end of a burst. An intermediate
// working or unknown status separates two otherwise identical free spells.
func (w *teamWatch) refresh() {
	if w.badRegister || w.feed == nil {
		return
	}
	view, err := w.feed.View(w.reg)
	if err != nil {
		w.fail(err)
		return
	}
	if !view.Available() {
		return
	}
	for name := range w.ready {
		m := view.Member(name)
		if m.Presence == herdr.Unavailable {
			w.suspended[m.LaunchID] = true
		}
		c := view.Condition(name)
		if c.State == herdr.Kept && !w.suspended[m.LaunchID] {
			w.keep(name, m, c)
			continue
		}
		if (m.Presence == herdr.Mismatch || m.Presence == herdr.Unavailable) && !w.warned[m.LaunchID] {
			w.warned[m.LaunchID] = true
			fmt.Fprintf(w.stderr, "factory serve: warning: cannot verify Core worker %s; suspending its watch\n", name)
		}
		if w.suspended[m.LaunchID] {
			w.state.Lose(name)
			continue
		}
		// The keep is over once the record is read again and says so. A
		// record that cannot be verified says nothing about it.
		switch c.State {
		case herdr.Matching, herdr.Ended, herdr.Lost, herdr.Replaced:
			if _, was := w.state.Kept[name]; was {
				delete(w.state.Kept, name)
				w.save()
			}
		}
		w.state.ObserveMember(name, m)
	}
	w.published.Store(&publication{view: view.Without(w.suspended), source: w.feed})
}

// keep drops the measure of a kept worker and warns once for each keep. The
// release starts a new measure.
func (w *teamWatch) keep(name string, m herdr.Member, c herdr.Condition) {
	delete(w.state.Agents, name)
	if w.state.Kept[name] == m.LaunchID {
		return
	}
	w.state.Kept[name] = m.LaunchID
	fmt.Fprintf(w.stderr, "factory serve: warning: Core worker %s is kept: %s. %s\n",
		name, herdr.Cause(name, m.Address, c), herdr.NextStep(name, c, true))
	w.save()
}

func (w *teamWatch) stillDue(a Alert) bool {
	// A preceding notifier could have taken seconds. Never send its
	// neighbour's alert if the holder has since been removed or replaced.
	w.reconcile()
	current := w.state.Agents[a.Agent]
	return current != nil && current.seen && current.Spell == a.spell && w.snapshot().Member(a.Agent).Presence == herdr.Live
}
