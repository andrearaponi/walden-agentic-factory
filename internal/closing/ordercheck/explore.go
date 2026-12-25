// Package ordercheck runs the real steps of the starts and closes of a round in
// every order of their points, in process, and holds what may be sent after
// each step against a list of its own, from R4.AC8 and the steps alone. Only
// tests import it: the parts of the check run in the packages of ordertest, which
// share this one implementation.
package ordercheck

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const collector = "http://collector.test:4318"

func on(capture string) round.Choice {
	return round.Choice{On: true, Collector: collector, Capture: capture,
		Sources: round.ChoiceSources{On: round.SourceFile, Collector: round.SourceFile, Capture: round.SourceFile}}
}

var (
	off      = round.Choice{}
	metadata = on(round.CaptureMetadata)
	full     = on(round.CaptureFull)
	// The two choices that an export is typed with.
	probes = []round.Choice{metadata, full}
)

type kind int

const (
	teamStart    kind = iota // launches one worker
	serviceStart             // makes the service
	steppedClose             // a close that can be held and stopped at its points
	wholeClose
	opening // state/closed is removed
	event   // a round.closed event
)

type actorPlan struct {
	name   string
	kind   kind
	choice round.Choice
	// workerEnds says that the worker of a team start ends before its start
	// records its success.
	workerEnds bool
	// after holds this actor until the one before it has ended.
	after bool
}

// scene is what runs together in one round.
type scene struct {
	name string
	// previous is the choice of the last start before the scene, or none.
	previous *round.Choice
	actors   []actorPlan
}

// counts says that the orders of a part reached what the part is for.
type counts struct {
	runs, widened, closeOvertook, overtaken, beganAgain, accepted int
}

func (c *counts) add(o counts) {
	c.runs += o.runs
	c.widened += o.widened
	c.closeOvertook += o.closeOvertook
	c.overtaken += o.overtaken
	c.beganAgain += o.beganAgain
	c.accepted += o.accepted
}

const (
	pointReleased = "start: it has let go of the start lock"
	pointReady    = "start: it is ready"
	pointWaiting  = "start: it waits for the start lock"

	closedText = "closed: 2026-12-09 12:34\n"
)

// world is the factory folder of one scene and what lives in its round.
type world struct {
	dir    string
	state  string
	folder *round.Folder

	members []string // the registered workers, by actor
	live    map[string]bool

	service      int // the actor that made the service, or -1
	serviceLocks []*os.File

	// sends holds what an export of each probe may send, by the content of the
	// stored choice and whether the event is in the log. Nothing else that the
	// rule reads changes in a scene.
	sends map[string][]bool
}

// maxRounds is how many scratch rounds live at once, in all scenes together.
const maxRounds = 8

var rounds struct {
	sync.Mutex
	live, peak int
}

// countRound counts one more live round until the test that asked for it ends.
func countRound(t *testing.T) {
	t.Helper()
	rounds.Lock()
	defer rounds.Unlock()
	if rounds.live == maxRounds {
		t.Fatalf("%d scratch rounds live already", rounds.live)
	}
	rounds.live++
	rounds.peak = max(rounds.peak, rounds.live)
	// The cleanups run last first: the folder of the round is gone by then.
	t.Cleanup(func() {
		rounds.Lock()
		defer rounds.Unlock()
		rounds.live--
	})
}

// peakRounds returns the most rounds that lived at once.
func peakRounds() int {
	rounds.Lock()
	defer rounds.Unlock()
	return rounds.peak
}

func newWorld(t *testing.T) *world {
	t.Helper()
	countRound(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	w := &world{dir: dir, state: filepath.Join(dir, "state"), sends: map[string][]bool{}}
	w.write("team.tsv", "")
	w.write("PLAN.md", "# Plan\n\n## Goal\n\n- **Telemetry:** on, "+collector+", full\n")
	w.write("factory.env", "OTEL_EXPORTER_OTLP_ENDPOINT=\""+collector+"\"\nFACTORY_OTEL_CAPTURE=\"full\"\n")
	if w.folder, err = round.Open(dir); err != nil {
		t.Fatal(err)
	}
	for _, probe := range probes {
		if refusal := w.folder.Records(false).MaySend(probe); refusal != nil {
			t.Fatalf("the records of the round do not support %s: %v", probe.Text(), refusal)
		}
	}
	return w
}

func (w *world) write(name, content string) {
	path := filepath.Join(w.dir, name)
	must(os.MkdirAll(filepath.Dir(path), 0o755))
	must(os.WriteFile(path, []byte(content), 0o644))
}

// reset gives the round that the scene begins with.
func (w *world) reset(previous *round.Choice) {
	w.stopService()
	w.members, w.live = nil, map[string]bool{}
	for _, name := range []string{"state", "board"} {
		must(os.RemoveAll(filepath.Join(w.dir, name)))
		must(os.Mkdir(filepath.Join(w.dir, name), 0o755))
	}
	if previous != nil {
		content, err := round.StoredParts{Confirmed: previous}.Encode()
		must(err)
		w.write("state/"+round.ChoiceDir+"/"+round.ChoiceFile, string(content))
	}
}

// launch registers one worker and lets it live, as up does under its locks.
func (w *world) launch(actor int) {
	name := fmt.Sprintf("w%d", actor)
	w.members = append(w.members, name)
	w.live[name] = true
	members := map[string]round.Launch{}
	for _, member := range w.members {
		members[member] = round.Launch{ID: fmt.Sprintf("%032x", member[1]), Role: "implementer", Kind: "pi", Program: "/bin/true", Phase: round.Reserved}
	}
	content, err := json.Marshal(round.Register{Version: 1, RoundID: strings.Repeat("a", 32), Root: w.dir, CoreID: "core", Members: members, Past: []round.Interval{}})
	must(err)
	w.write("state/terminals.json", string(content))
}

func (w *world) liveNames() []string {
	var names []string
	for _, member := range w.members {
		if w.live[member] {
			names = append(names, member)
		}
	}
	return names
}

// serve makes the service of the round, unless one runs.
func (w *world) serve(actor int, exports bool) {
	if w.service >= 0 {
		return
	}
	w.service = actor
	names := []string{"serve.lock"}
	if exports {
		names = append(names, "telemetry/daemon.lock")
	}
	for _, name := range names {
		w.write("state/"+name, "")
		file, err := os.Open(filepath.Join(w.state, name))
		must(err)
		must(syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB))
		w.serviceLocks = append(w.serviceLocks, file)
	}
	w.write("state/serve.pid", "4242\n")
}

func (w *world) stopService() {
	for _, file := range w.serviceLocks {
		file.Close()
	}
	w.serviceLocks, w.service = nil, -1
	_ = os.Remove(filepath.Join(w.state, "serve.pid"))
}

// lockedByOne reports whether a start holds the exclusive start lock now.
func (w *world) lockedByOne() bool {
	dir, err := os.Open(w.state)
	must(err)
	defer dir.Close()
	err = syscall.Flock(int(dir.Fd()), syscall.LOCK_SH|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true
	}
	must(err)
	return false
}

func (w *world) startFiles() []string {
	entries, err := os.ReadDir(w.state)
	must(err)
	var names []string
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), round.StartFilePrefix) {
			names = append(names, entry.Name())
		}
	}
	return names
}

// newCloseTemp returns the temporary file that no close holds: the one that the
// close which stops now has just written.
func (r *run) newCloseTemp() string {
	entries, err := os.ReadDir(r.w.state)
	must(err)
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, round.ClosedTempPrefix) &&
			!slices.ContainsFunc(r.actors, func(a *actor) bool { return a.temp == name }) {
			return name
		}
	}
	return ""
}

func (w *world) closedMark() os.FileInfo {
	info, err := os.Stat(filepath.Join(w.state, "closed"))
	if err != nil {
		return nil
	}
	return info
}

func (w *world) read(name string) string {
	content, err := os.ReadFile(filepath.Join(w.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return "(none)"
	}
	must(err)
	return string(content)
}

// must stops the test on an error of the machine. It is for the workers, where
// t.Fatal may not be called.
func must(err error) {
	if err != nil {
		panic(err)
	}
}

type actor struct {
	actorPlan
	index int

	resume  chan string
	parked  chan struct{}
	started bool
	done    bool
	dead    bool
	point   string
	waiting bool
	// waitedAt is how far the others had come when this one began to wait, and
	// waitsAfter the point that it had come to.
	waitedAt   int
	waitsAfter string
	step       *round.LastStep
	file       string // its own file in state/
	temp       string // the temporary file of a close that is held

	// What a start keeps in mind: whether the lock that it takes is the
	// exclusive one, and what it read at step 3.
	exclusive bool
	then      string

	// What the check remembers of a start.
	admissions  int
	stored      bool
	tookFiles   bool
	closeTook   bool // a close took its file, or closed the round after its admission
	otherStored bool // another start has stored another choice since its admission
	takenBy     int  // the start that took its file, or -1
	lost        bool // it was ready with no close and no event, and did not succeed
	failed      bool
	succeeded   bool

	// What was there when it stored, for a success that its failure gives back.
	mustBefore                              *round.Choice
	storedAs, successesThen, registeredThen int

	refused error // why it was not admitted or stored
	end     error // how the record of its success ended
}

func (a *actor) isStart() bool { return a.kind == teamStart || a.kind == serviceStart }

// mayStop reports whether stopping for good here leaves something that
// stopping at the point before does not. A start that dies holds no lock, and
// its own file is never read again. So it differs where it has launched, has
// taken the files of others or has stored; at its first pause after nothing at
// all. A close differs at each of its points.
func (a *actor) mayStop() bool {
	if a.kind == steppedClose {
		return true
	}
	switch a.point {
	case string(round.PointFilesTaken), string(round.PointStored), pointReleased, pointReady:
		return true
	}
	return false
}

// move is one actor doing one thing.
type move struct {
	actor int
	what  string // go, die or fail
}

// run is one order of a scene.
type run struct {
	w      *world
	scene  scene
	actors []*actor

	elapsed  time.Duration
	progress int

	// The list: the choice of the last start that was ready with no close and
	// no event since its admission, and those of the starts without success.
	confirmed *round.Choice
	pending   map[int]round.Choice
	// must is the choice that an export has to send with, or nil. stores and
	// successes count what has happened to the stored choice.
	must      *round.Choice
	stores    int
	successes int
	eventSeen bool
	// closed is true once a close has written state/closed.
	closed bool
	// files and mark are the own files of starts and state/closed as the last
	// step left them.
	files []string
	mark  os.FileInfo

	counts     counts
	difference string
	trace      []string
}

func newRun(w *world, s scene) *run {
	w.reset(s.previous)
	r := &run{w: w, scene: s, pending: map[int]round.Choice{}, confirmed: s.previous, must: s.previous}
	for i, plan := range s.actors {
		r.actors = append(r.actors, &actor{actorPlan: plan, index: i, takenBy: -1,
			resume: make(chan string), parked: make(chan struct{})})
	}
	return r
}

func (r *run) differ(format string, args ...any) {
	if r.difference == "" {
		r.difference = fmt.Sprintf(format, args...)
	}
}

// moves lists what can happen now.
func (r *run) moves() []move {
	var moves, waiting []move
	for i, a := range r.actors {
		if a.done || a.after && !r.actors[i-1].done {
			continue
		}
		switch a.kind {
		case opening:
			if r.mark != nil {
				moves = append(moves, move{i, "go"})
			}
		case wholeClose, event:
			moves = append(moves, move{i, "go"})
		default:
			// A retry that cannot succeed waits for another actor. With no
			// exclusive lock held it can, whoever else has a move.
			if a.waiting && a.waitedAt == r.progress && r.w.lockedByOne() {
				waiting = append(waiting, move{i, "go"})
				continue
			}
			moves = append(moves, move{i, "go"})
			if a.point == pointReady {
				moves = append(moves, move{i, "fail"})
			}
			if a.started && a.mayStop() {
				moves = append(moves, move{i, "die"})
			}
		}
	}
	if len(moves) == 0 {
		return waiting
	}
	return moves
}

// take lets one actor go to its next point.
func (r *run) take(m move) {
	a := r.actors[m.actor]
	r.trace = append(r.trace, a.name+" "+m.what+" ["+a.point+"]")
	switch a.kind {
	case wholeClose:
		if err := closing.MarkClosed(r.w.state, closedText, nil); err != nil {
			r.differ("close failed: %v", err)
		}
		a.done = true
		r.progress++
	case opening:
		if err := os.Remove(filepath.Join(r.w.state, "closed")); err != nil {
			r.differ("the round was not opened: %v", err)
		}
		a.done = true
		r.progress++
	case event:
		r.writeEvent()
		a.done = true
		r.progress++
	default:
		if m.what == "die" {
			a.dead = true
			r.died(a)
		}
		wasWaiting := a.waiting
		if a.point == string(round.PointAdmitted) {
			a.then = r.observe()
		}
		if !a.started {
			a.started = true
			go r.goroutine(a)
		}
		a.resume <- m.what
		<-a.parked
		if !(wasWaiting && a.waiting) {
			r.progress++
		}
		if a.waiting {
			a.waitedAt = r.progress
		}
	}
	r.effects(a)
}

// effects finds which files a step took, and whether it closed the round.
func (r *run) effects(by *actor) {
	before, mark := r.files, r.mark
	after := r.w.startFiles()
	r.files, r.mark = after, r.w.closedMark()
	closer := by.kind == steppedClose || by.kind == wholeClose
	for _, name := range before {
		if slices.Contains(after, name) {
			continue
		}
		for _, a := range r.actors {
			switch {
			case a.file != name || a == by:
			case closer:
				a.closeTook = true
			default:
				a.takenBy = by.index
			}
		}
	}
	if by.isStart() {
		for _, name := range after {
			if !slices.Contains(before, name) {
				by.file = name
			}
		}
	}
	if now := r.mark; closer && now != nil && (mark == nil || !os.SameFile(mark, now)) {
		r.closed = true
		for _, a := range r.actors {
			if a.isStart() && a.admissions > 0 && !a.done {
				a.closeTook = true
			}
		}
	}
}

func (r *run) writeEvent() {
	line := func(seq int, actor, kind, data string) string {
		return fmt.Sprintf(`{"seq":%d,"at":"2026-12-09T10:0%d:00.000Z","actor":%q,"type":%q,"item":null,"ref":null,"data":%s,"text":""}`+"\n", seq, seq, actor, kind, data)
	}
	r.w.write("board/events.jsonl", line(1, "factory", "log.opened", `{"format":1,"round":"r","version":"0.5.0"}`)+line(2, "assistant", "round.closed", `{}`))
	snapshot, err := r.w.folder.ReadLog()
	if err != nil || len(snapshot.Report.Problems) > 0 || !round.Closed("", snapshot.State) {
		r.differ("the event is not read as one that closes the round: %v", err)
	}
	r.eventSeen = true
}

// died notes what a start that stops for good leaves behind.
func (r *run) died(a *actor) {
	if !a.tookFiles || a.stored {
		return
	}
	for _, other := range r.actors {
		if other.takenBy == a.index {
			r.counts.accepted++
			return
		}
	}
}

func (r *run) goroutine(a *actor) {
	finished := false
	defer func() {
		// A start that was stopped for good leaves what a process leaves.
		if !finished && a.step != nil {
			a.step.Abandon()
		}
		a.done, a.waiting = true, false
		a.parked <- struct{}{}
	}()
	<-a.resume
	if a.kind == steppedClose {
		if err := closing.MarkClosed(r.w.state, closedText, func(p round.StartPoint) { r.park(a, string(p)) }); err != nil {
			r.differ("close failed: %v", err)
		}
	} else {
		r.start(a)
	}
	finished = true
}

// park stops an actor at a point until the next move for it.
func (r *run) park(a *actor, point string) string {
	if point == pointWaiting && !a.waiting {
		// A start waits for the shared lock after it gave up the exclusive one,
		// and it waits before it begins again: the first can happen only while
		// another start holds the exclusive lock.
		a.waitsAfter = a.point
		if r.w.lockedByOne() {
			a.waitsAfter += ", while the lock is exclusive"
		}
	}
	a.point, a.waiting = point, point == pointWaiting
	if point == string(round.PointCloseTemp) {
		a.temp = r.newCloseTemp()
	}
	a.parked <- struct{}{}
	what := <-a.resume
	if what == "die" {
		runtime.Goexit()
	}
	a.waiting = false
	return what
}

// reached notes what the list needs to know, and parks the start.
func (r *run) reached(a *actor, p round.StartPoint) {
	switch p {
	case round.PointFirstReading:
		a.exclusive = true
	case round.PointLockChange:
		a.exclusive = false
	case round.PointClosedLooked:
		return // the start has read nothing, so this is where it began
	case round.PointAdmitted:
		if a.admissions++; a.admissions == 2 {
			r.counts.beganAgain++
		}
	case round.PointFilesTaken:
		a.tookFiles = true
	case round.PointStored:
		a.stored = true
		r.stores++
		a.mustBefore, a.storedAs, a.successesThen, a.registeredThen = r.must, r.stores, r.successes, len(r.w.members)
		r.pending[a.index] = a.choice
		if r.must != nil && !r.must.Same(a.choice) {
			r.must = nil
		}
		for _, other := range r.actors {
			if other != a && other.admissions > 0 && !other.done && !other.choice.Same(a.choice) {
				other.otherStored = true
			}
		}
	}
	r.park(a, string(p))
}

func (r *run) start(a *actor) {
	base := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	a.step = &round.LastStep{
		Folder:  r.w.folder,
		Choice:  a.choice,
		Service: a.kind == serviceStart,
		Now:     func() time.Time { return base.Add(r.elapsed) },
		After: func(d time.Duration) <-chan time.Time {
			r.elapsed += d
			// A pause for the start lock lets the others go on. A shorter one
			// is a look at the lock of the service, which the world holds or
			// does not.
			if d >= 10*time.Millisecond {
				r.park(a, pointWaiting)
			}
			c := make(chan time.Time, 1)
			c <- base.Add(r.elapsed)
			return c
		},
		Sync: func(*os.File) error { return nil },
		Hook: func(p round.StartPoint) { r.reached(a, p) },
		Live: func(context.Context) ([]string, error) { return r.w.liveNames(), nil },
	}
	ctx := context.Background()
	if err := a.step.Take(ctx); err != nil {
		a.refused = err
		return
	}
	if a.kind == teamStart {
		r.w.launch(a.index)
		a.step.Release()
		r.park(a, pointReleased)
		if a.workerEnds {
			r.w.live[fmt.Sprintf("w%d", a.index)] = false
		}
	} else {
		r.w.serve(a.index, a.choice.On)
	}
	stopChild := func() {
		if a.kind == serviceStart && r.w.service == a.index {
			r.w.stopService()
		}
	}
	if r.park(a, pointReady) == "fail" {
		a.failed = true
		stopChild()
		if err := a.step.TakeOut(ctx); err != nil {
			r.differ("%s could not take its choice out: %v", a.name, err)
		}
		a.step.Close()
		r.failed(a)
		return
	}
	err := a.step.Succeed()
	a.end = err
	r.ended(a, err)
	if err != nil {
		stopChild()
	}
	a.step.Close()
}

// failed notes what a start that has failed leaves. It stays on the list when a
// close has taken its file. A success that its store had replaced is there again
// when the start still has its file, nothing was made under that store and
// nothing else has happened to the stored choice. A start that lost its file to
// one that was then killed takes nothing out, and less is sent.
func (r *run) failed(a *actor) {
	if a.closeTook {
		return
	}
	delete(r.pending, a.index)
	if a.kind == serviceStart && a.stored && a.takenBy < 0 && !r.closed && !r.eventSeen &&
		a.storedAs == r.stores && a.successesThen == r.successes && a.registeredThen == len(r.w.members) {
		r.must = a.mustBefore
	}
}

// ended notes how a start that was ready ended.
func (r *run) ended(a *actor, err error) {
	var overtaken *round.Overtaken
	switch {
	case err == nil:
		a.succeeded = true
		r.successes++
		if a.closeTook || r.eventSeen {
			return
		}
		previous := off
		if r.confirmed != nil {
			previous = *r.confirmed
		}
		if a.choice.Widens(previous) {
			r.counts.widened++
		}
		choice := a.choice
		r.confirmed, r.must, r.pending = &choice, &choice, map[int]round.Choice{}
	case errors.As(err, &overtaken):
		r.counts.overtaken++
		if a.closeTook {
			r.counts.closeOvertook++
		} else if !r.eventSeen {
			a.lost = true
		}
	default:
		r.differ("the success of %s was not recorded: %v", a.name, err)
	}
}

// check holds what an export may send now against the list.
func (r *run) check() {
	sends := r.maySend()
	for i, probe := range probes {
		if !sends[i] {
			continue
		}
		allowed := r.confirmed == nil || !probe.Widens(*r.confirmed)
		for _, choice := range r.pending {
			allowed = allowed && !probe.Widens(choice)
		}
		if !allowed {
			r.differ("an export at %s sends, which the list does not allow", probe.Capture)
		}
	}
	if r.must != nil && r.must.On && !r.eventSeen {
		for i, probe := range probes {
			if probe.Same(*r.must) && !sends[i] {
				r.differ("an export at %s, the choice of the last success, is refused", r.must.Capture)
			}
		}
	}
}

// maySend asks the rule about each probe.
func (r *run) maySend() []bool {
	key := fmt.Sprint(r.eventSeen, r.w.read("state/"+round.ChoiceDir+"/"+round.ChoiceFile))
	if sends, ok := r.w.sends[key]; ok {
		return sends
	}
	records := r.w.folder.Records(false)
	var sends []bool
	for _, probe := range probes {
		sends = append(sends, records.MaySend(probe) == nil)
	}
	r.w.sends[key] = sends
	return sends
}

// end holds what must be true when nothing can happen any more.
func (r *run) end() {
	var starts []*actor
	for _, a := range r.actors {
		if a.isStart() {
			starts = append(starts, a)
		}
	}
	for _, a := range starts {
		if !a.lost || a.otherStored {
			continue
		}
		// A start takes the files of the others only when it is about to
		// store. One that is killed between the two costs them their success.
		if a.takenBy >= 0 {
			taker := r.actors[a.takenBy]
			if taker.dead && !taker.stored || taker.stored && !taker.choice.Same(a.choice) {
				continue
			}
		}
		r.differ("%s was ready with no close and no event, and lost its success", a.name)
	}
	if len(starts) == 2 && !starts[0].choice.Same(starts[1].choice) && !r.eventSeen && !r.closed {
		both := true
		for _, a := range starts {
			both = both && a.started && !a.succeeded && !a.failed && !a.dead && !a.closeTook
		}
		if both {
			r.differ("two starts with different choices both ended without a success")
		}
	}
}

// abort stops every actor that is still parked.
func (r *run) abort() {
	for _, a := range r.actors {
		if a.isStart() || a.kind == steppedClose {
			if a.started && !a.done {
				a.resume <- "die"
				<-a.parked
			}
		}
	}
}

// names replaces the random names of the files of this run, and the folder of
// its world.
func (r *run) names(text string) string {
	text = strings.ReplaceAll(text, r.w.dir, "DIR")
	for _, a := range r.actors {
		if a.file != "" {
			text = strings.ReplaceAll(text, a.file, fmt.Sprintf("start:%d", a.index))
		}
	}
	return text
}

// observe is what a start can read of the round when it keeps something of it
// in mind.
func (r *run) observe() string {
	return r.names(strings.Join([]string{
		r.w.read("state/" + round.ChoiceDir + "/" + round.ChoiceFile),
		fmt.Sprint(r.w.members, r.w.liveNames(), r.w.service),
	}, "\x00"))
}

// key names the state that a run has reached, by what can still make a
// difference: the files of the round, what lives in it, where each actor is
// with what it has in mind, and the list. The file of a start that has ended is
// never read again, and nor is the temporary file of a close that stopped. A
// close that is held goes another way once a start took its temporary file.
func (r *run) key() [32]byte {
	var b strings.Builder
	// state/closed and the log have one content each, and the registrations
	// are those of the launches.
	fmt.Fprintf(&b, "%s;%t;members=%v;live=%v;service=%d;", r.names(r.w.read("state/"+round.ChoiceDir+"/"+round.ChoiceFile)),
		r.mark != nil, r.w.members, r.w.liveNames(), r.w.service)
	for _, a := range r.actors {
		switch {
		case a.done:
			fmt.Fprintf(&b, "|done,%t,%t,%t,%t", a.dead, a.stored, a.succeeded, a.failed)
			if a.lost {
				fmt.Fprintf(&b, ",lost,%t,%d", a.otherStored, a.takenBy)
			} else if !a.dead && !a.succeeded {
				fmt.Fprintf(&b, ",%t", a.closeTook)
			}
		case !a.isStart():
			fmt.Fprintf(&b, "|%s,%t", a.point, a.temp != "" && r.w.read("state/"+a.temp) != "(none)")
		default:
			fmt.Fprintf(&b, "|%t,%s,%s,%t,%t,%t,%t,%t,%t,%d,%t", a.started, a.point, a.waitsAfter, a.waiting && a.waitedAt == r.progress,
				a.exclusive, a.stored, a.tookFiles, a.closeTook, a.otherStored, a.takenBy, a.admissions > 0)
			if a.point == string(round.PointRefusals) || a.point == string(round.PointFilesTaken) || a.point == pointWaiting {
				fmt.Fprintf(&b, ",%q", a.then)
			}
			if a.file != "" {
				fmt.Fprintf(&b, ",%q", r.names(r.w.read("state/"+a.file)))
			}
			if a.stored {
				before := "none"
				if a.mustBefore != nil {
					before = a.mustBefore.Text()
				}
				fmt.Fprintf(&b, ",%s,%t,%t,%t", before, a.storedAs == r.stores, a.successesThen == r.successes, a.registeredThen == len(r.w.members))
			}
		}
	}
	text := func(c *round.Choice) string {
		if c == nil {
			return "none"
		}
		return c.Text()
	}
	fmt.Fprintf(&b, "|%s,%s,%t,%t", text(r.confirmed), text(r.must), r.eventSeen, r.closed)
	for i := range r.actors {
		if choice, ok := r.pending[i]; ok {
			fmt.Fprintf(&b, ",%d=%s", i, choice.Text())
		}
	}
	return sha256.Sum256([]byte(b.String()))
}

// workers is how many orders of one scene run at once, each in a round of its
// own: as many as the processors, and no more than the rounds that may live.
var workers = min(maxRounds, runtime.GOMAXPROCS(0))

// sweeping is held by one scene at a time: the scenes run one after the other.
// It holds within one process. go test runs packages side by side unless it has
// -p 1, which the proofs of this check give.
var sweeping sync.Mutex

// frontier is what the workers of a scene share: the orders that are left, the
// states that were reached and what was found.
type frontier struct {
	mu         sync.Mutex
	more       *sync.Cond
	stack      [][]int
	busy       int
	seen       map[[32]byte]bool
	total      counts
	difference string
}

// next returns the beginning of an order that is left, or false when there is
// none and no worker can add one, or a difference was found.
func (f *frontier) next() ([]int, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for len(f.stack) == 0 && f.busy > 0 && f.difference == "" {
		f.more.Wait()
	}
	if len(f.stack) == 0 || f.difference != "" {
		f.more.Broadcast()
		return nil, false
	}
	prefix := f.stack[len(f.stack)-1]
	f.stack = f.stack[:len(f.stack)-1]
	f.busy++
	return prefix, true
}

// reach notes a state and leaves the other moves from it for later. It reports
// false when the state was reached before.
func (f *frontier) reach(key [32]byte, path []int, moves int) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen[key] {
		return false
	}
	f.seen[key] = true
	for i := moves - 1; i > 0; i-- {
		f.stack = append(f.stack, append(slices.Clone(path), i))
	}
	f.more.Broadcast()
	return true
}

func (f *frontier) finished(reached counts, difference string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.busy--
	f.total.add(reached)
	if f.difference == "" {
		f.difference = difference
	}
	f.more.Broadcast()
}

// explore runs every order of a scene, or stops at the first difference. An
// order that comes to a state that another one has reached is not carried on.
func explore(t *testing.T, s scene) (counts, string) {
	t.Helper()
	sweeping.Lock()
	defer sweeping.Unlock()
	f := &frontier{seen: map[[32]byte]bool{}, stack: [][]int{nil}}
	f.more = sync.NewCond(&f.mu)
	// Every round is made before a worker starts: a test that stops at the
	// limit leaves no worker running.
	var worlds []*world
	for range workers {
		worlds = append(worlds, newWorld(t))
	}
	var all sync.WaitGroup
	for _, w := range worlds {
		all.Add(1)
		go func() {
			defer all.Done()
			defer w.stopService()
			for {
				prefix, ok := f.next()
				if !ok {
					return
				}
				f.finished(f.follow(w, s, prefix))
			}
		}()
	}
	all.Wait()
	return f.total, f.difference
}

// follow runs one order: the moves of prefix, and then the first move of each
// new state that it comes to.
func (f *frontier) follow(w *world, s scene, prefix []int) (counts, string) {
	r := newRun(w, s)
	var path []int
	for r.difference == "" {
		moves := r.moves()
		if len(moves) == 0 {
			r.end()
			break
		}
		pick := 0
		if len(path) < len(prefix) {
			pick = prefix[len(path)]
		} else if !f.reach(r.key(), path, len(moves)) {
			break
		}
		path = append(path, pick)
		r.take(moves[pick])
		// The moves before the last one of prefix were held against the list
		// when they were taken first.
		if len(path) >= len(prefix) {
			r.check()
		}
	}
	r.abort()
	r.counts.runs = 1
	if r.difference != "" {
		return r.counts, r.difference + "\nin " + s.name + ":\n  " + strings.Join(r.trace, "\n  ")
	}
	return r.counts, ""
}
