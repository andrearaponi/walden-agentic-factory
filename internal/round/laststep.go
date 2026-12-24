package round

// This file is the last step of a start: under the start lock it admits the
// start, compares its choice with what the round has and stores it, and later
// it records the success of the start or takes its choice out. Each start has a
// file of its own in state/, which a close and a later start take away. After
// its store a start changes the stored choice only by renaming that file over
// it, so nothing that it saw earlier stands between a close and that change.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The names that a start and a close use for their files in state/.
const (
	// StartFilePrefix begins the name of the own file of a start.
	StartFilePrefix = ".start-"
	// ClosedTempPrefix begins the name of the temporary file of state/closed.
	ClosedTempPrefix = ".closed.new."

	choiceTempPrefix = ".telemetry-choice.tmp-"
)

const (
	// startWait is how long a start waits for the start lock. It is longer
	// than the time that a start may wait for Core under that lock.
	startWait = 15 * time.Second
	// takeOutWait is how long a failed start waits for the exclusive lock.
	takeOutWait = time.Second
	// startMoment is the pause between two tries for the start lock.
	startMoment = 20 * time.Millisecond

	// A look at the lock of a service takes it for a moment, so a lock that is
	// found taken is tried again before it counts.
	serviceLooks = 5
	serviceLook  = 5 * time.Millisecond
)

// StartPoint is a place of a start or of a close where a test can hold it. The
// product sets no hook.
type StartPoint string

const (
	PointClosedLooked StartPoint = "start: the gate has looked at the closed round"
	PointFirstReading StartPoint = "start: between its first reading and the exclusive lock"
	PointAdmitted     StartPoint = "start: admitted"
	PointRefusals     StartPoint = "start: after the refusals that were left"
	PointFilesTaken   StartPoint = "start: after it took the files of the other starts"
	PointStored       StartPoint = "start: after its store"
	PointLockChange   StartPoint = "start: between the exclusive lock and the shared one"
	PointLastLook     StartPoint = "start: between the service lock and the last look of a service"
	PointMarkers      StartPoint = "start: after its look at the markers, before the rename of its success"
	PointTakeOut      StartPoint = "start: before the rename that takes its choice out"

	PointCloseTemp    StartPoint = "close: after it made its temporary file"
	PointCloseFiles   StartPoint = "close: after it took the files of the starts"
	PointCloseWritten StartPoint = "close: after it wrote state/closed"
)

// LastStep is one start of a round, from its admission to the record of its
// success. Set the exported fields, call Take, and end with Close.
type LastStep struct {
	Folder *Folder
	// Choice is the permitted choice of the start.
	Choice Choice
	// Service is true for serve and serve --detach. They need state/serve.lock
	// and create no state/.
	Service bool
	// Ungated is a start without the gate of its command. It goes on in a
	// closed round, where it never succeeds, and refuses any other choice than
	// the one of the round.
	Ungated bool

	Now   func() time.Time                     // nil: time.Now
	After func(time.Duration) <-chan time.Time // nil: time.After
	Hook  func(StartPoint)                     // set by tests only
	Sync  func(*os.File) error                 // nil: (*os.File).Sync; set by tests only

	// Live names the registered workers that are not confirmed absent. It is
	// called only when the answer matters.
	Live func(context.Context) ([]string, error)
	// Refusals runs the refusals that the command has left, before anything is
	// stored.
	Refusals func(context.Context) error
	// OwnService takes state/serve.lock and looks at the telemetry daemon, for
	// serve in the foreground.
	OwnService func(context.Context) error

	folder    Folder
	state     string
	lock      *os.File
	exclusive bool
	own       *os.File
	ownName   string
	stored    bool
	published bool
	serving   bool
	earlier   bool
	closed    bool        // the round was closed when an ungated start was admitted
	found     serviceSeen // the service that check 4 saw
}

// Overtaken is a start that cannot succeed any more.
type Overtaken struct {
	Cause string
	// NotActive is true unless the choice of the start is the confirmed one and
	// nothing stands beside it.
	NotActive bool
	// Unreadable says why the stored choice cannot be read.
	Unreadable string
}

func (e *Overtaken) Error() string {
	text := "this start has not succeeded: " + e.Cause
	switch {
	case e.Unreadable != "":
		text += "; the stored choice cannot be read: " + RecordChoiceFile + ": " + e.Unreadable
	case e.NotActive:
		text += "; the choice of this start is not the active one"
	}
	return text
}

// NotRecorded is a success that could not be written. The stored choice stays
// tentative, so nobody sends more.
type NotRecorded struct{ Cause string }

func (e *NotRecorded) Error() string {
	return "the success of this start could not be recorded: " + RecordChoiceFile + ": " + e.Cause
}

// EarlierUnknown reports that the start found live workers and no stored
// choice, and has telemetry on: their commands follow its choice from now on.
func (s *LastStep) EarlierUnknown() bool { return s.earlier }

// Take admits the start, makes check 4 on what it reads there, runs the
// refusals that are left and stores the choice when the file does not hold it.
// After a nil return the start may create its first process, and it holds the
// start lock. After an error it holds nothing. An error that comes after the
// store can leave the choice of this start in the file, as tentative.
func (s *LastStep) Take(ctx context.Context) error {
	if err := s.take(ctx); err != nil {
		s.Close()
		return err
	}
	return nil
}

// Look is check 4 as the gate of a command makes it: on what is there now, with
// no lock and no file of its own. It lets a start refuse before it does
// anything; Take makes the check again under the start lock.
func (s *LastStep) Look(ctx context.Context) error {
	s.folder = *s.Folder.withRealDir()
	s.state = filepath.Join(s.folder.RealDir, "state")
	_, err := s.judge(ctx)
	return err
}

// ServiceRuns reports whether check 4 of Take saw a service.
func (s *LastStep) ServiceRuns() bool { return s.found.runs }

// ServiceNow looks at the lock of the service again.
func (s *LastStep) ServiceNow(ctx context.Context) (bool, error) {
	return s.lockTaken(ctx, filepath.Join(s.state, "serve.lock"))
}

// DaemonNow looks at the lock of the telemetry daemon.
func (s *LastStep) DaemonNow(ctx context.Context) (bool, error) {
	return s.lockTaken(ctx, filepath.Join(s.state, "telemetry", "daemon.lock"))
}

// LockFile is the open state/ folder that holds the start lock, for the child
// of serve --detach.
func (s *LastStep) LockFile() *os.File { return s.lock }

// Join takes the start lock shared for the child of serve --detach, beside its
// parent. The child makes no file of its own and records no success.
func (s *LastStep) Join(ctx context.Context) error {
	s.folder = *s.Folder.withRealDir()
	s.state = filepath.Join(s.folder.RealDir, "state")
	deadline := s.now().Add(startWait)
	for {
		taken, err := s.tryLock(false)
		if err != nil || taken {
			return err
		}
		if err := s.moment(ctx, deadline); err != nil {
			return err
		}
	}
}

// LastLook is what a child looks at between the lock of its service and the
// publication of its process ID: the file of its parent, which a close and a
// later start take away, the closed round, and the choice.
func (s *LastStep) LastLook(parent int) error {
	s.hook(PointLastLook)
	entries, err := os.ReadDir(s.state)
	if err != nil {
		return s.cannotSave("state", err)
	}
	prefix := StartFilePrefix + strconv.Itoa(parent) + "-"
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), prefix) }) {
		return errors.New("the start of this service was overtaken, or its parent has died")
	}
	if cause := s.closedBy(); cause != "" {
		return errors.New("the round is closed: " + cause)
	}
	active := ReadActiveChoice(s.folder.RealDir)
	switch {
	case active.State == ChoiceUnreadable:
		return unreadableChoice(active)
	case active.State != ChoiceStored || !active.Parts.holds(s.Choice):
		return errors.New("the stored choice is not the one of this service: " + RecordChoiceFile)
	}
	return nil
}

// errNotHeld sends a start that has the shared lock to the exclusive one.
var errNotHeld = errors.New("the stored choice is not the one of this start")

func (s *LastStep) take(ctx context.Context) error {
	s.folder = *s.Folder.withRealDir()
	s.state = filepath.Join(s.folder.RealDir, "state")
	if !s.Service {
		if err := os.MkdirAll(s.state, 0o700); err != nil {
			return s.cannotSave("state", err)
		}
	}
	if info, err := os.Stat(s.state); err != nil || !info.IsDir() {
		return fmt.Errorf("%s has no folder state/", s.folder.Dir)
	}

	deadline := s.now().Add(startWait)
	s.hook(PointClosedLooked)
	for {
		taken, err := s.tryLock(false)
		if err != nil {
			return err
		}
		if !taken {
			if err := s.moment(ctx, deadline); err != nil {
				return err
			}
			continue
		}
		if active := ReadActiveChoice(s.folder.RealDir); active.State == ChoiceStored && active.Parts.holds(s.Choice) {
			if err := s.lastStep(ctx); !errors.Is(err, errNotHeld) {
				return err
			}
		}
		// Two starts that asked for the exclusive lock while they held the
		// shared one would each wait for the other.
		s.unlock()
		s.hook(PointFirstReading)
		if taken, err = s.tryLock(true); err != nil {
			return err
		}
		if !taken {
			if err := s.moment(ctx, deadline); err != nil {
				return err
			}
			continue
		}
		if err := s.lastStep(ctx); err != nil {
			return err
		}
		// The kernel lets go of one lock before it gives the other, so this is
		// two calls, and another start can come between them.
		s.unlock()
		s.hook(PointLockChange)
		for {
			if taken, err = s.tryLock(false); err != nil {
				return err
			}
			if taken {
				break
			}
			if err := s.moment(ctx, deadline); err != nil {
				return err
			}
		}
		active := ReadActiveChoice(s.folder.RealDir)
		switch {
		case active.State == ChoiceUnreadable:
			return unreadableChoice(active)
		case active.State == ChoiceStored && active.Parts.holds(s.Choice):
			return nil
		case !s.ownThere():
			return s.overtaken("")
		}
		// The start that had stored this choice has failed and taken it out.
		s.unlock()
		if err := s.moment(ctx, deadline); err != nil {
			return err
		}
	}
}

// lastStep is the seven steps of a start under the start lock.
func (s *LastStep) lastStep(ctx context.Context) error {
	// 1. The own file, made before the start looks for a closed round.
	switch {
	case s.own == nil:
		if err := s.makeOwn(); err != nil {
			return err
		}
	case !s.ownThere():
		return s.overtaken("")
	}

	// 2. A close that has not written state/closed begins again, and takes the
	// file of this start.
	if err := removeStateFiles(s.state, ClosedTempPrefix, ""); err != nil {
		return s.cannotSave("state", err)
	}
	if cause := s.closedBy(); cause != "" {
		if !s.Ungated {
			return errors.New("the round is closed: " + cause)
		}
		s.closed = true
	}
	s.hook(PointAdmitted)

	// 3. Check 4, on what is there now.
	seen, err := s.judge(ctx)
	if err != nil {
		return err
	}
	active, content, register, service := seen.active, seen.content, seen.register, seen.service
	s.found = service

	// 4. The refusals that are left.
	if s.Refusals != nil {
		if err := s.Refusals(ctx); err != nil {
			return err
		}
	}
	s.hook(PointRefusals)

	// 5. serve in the foreground takes its own lock before it stores.
	if s.OwnService != nil && !s.serving {
		if err := s.OwnService(ctx); err != nil {
			return err
		}
		s.serving = true
		service = serviceSeen{}
		if !s.ownThere() {
			return s.overtaken("")
		}
	}

	// 6. A file that holds the choice stays, and no other start loses its own.
	if active.Parts.holds(s.Choice) {
		if content, err = afterSuccess(active.Parts, content); err != nil {
			return s.cannotSave(RecordChoiceFile, err)
		}
		return s.writeOwn(content)
	}
	if !s.exclusive {
		return errNotHeld
	}
	if err := removeStateFiles(s.state, StartFilePrefix, s.ownName); err != nil {
		return s.cannotSave("state", err)
	}
	s.hook(PointFilesTaken)
	// A start whose file is gone records no success any more, so this reading
	// is the last word.
	active = ReadActiveChoice(s.folder.RealDir)
	if active.State == ChoiceUnreadable {
		return unreadableChoice(active)
	}

	// 7. The content after a success, then the choice as tentative.
	stored := active.Parts
	if old := stored.Tentative; old != nil {
		limit := old.Choice
		if stored.Limit != nil {
			limit = Lesser(*stored.Limit, limit)
		}
		stored.Limit = &limit
	}
	mine := s.Choice
	stored.Tentative = &TentativeChoice{Choice: mine, File: s.ownName, Launches: register.launchIDs(), ServicePID: service.pid}
	after := StoredParts{Confirmed: &mine, Before: &BeforeParts{Confirmed: stored.Confirmed, Limit: stored.Limit}}
	content, err = after.Encode()
	if err != nil {
		return s.cannotSave(RecordChoiceFile, err)
	}
	if err := s.writeOwn(content); err != nil {
		return err
	}
	if content, err = stored.Encode(); err == nil {
		err = storeChoice(s.state, content, s.sync)
	}
	if err != nil {
		return s.cannotSave(RecordChoiceFile, err)
	}
	s.stored = true
	s.hook(PointStored)
	return nil
}

// roundSeen is what one reading of the round finds.
type roundSeen struct {
	active   Active
	content  []byte // of the stored choice
	register *Register
	service  serviceSeen
}

// judge reads the stored choice, the registrations and the service, and makes
// check 4 on them.
func (s *LastStep) judge(ctx context.Context) (roundSeen, error) {
	var seen roundSeen
	seen.active, seen.content = readActiveChoice(s.folder.RealDir)
	if seen.active.State == ChoiceUnreadable {
		return seen, unreadableChoice(seen.active)
	}
	var err error
	if seen.register, err = s.folder.Terminals(); err != nil {
		return seen, fmt.Errorf("the registrations cannot be read: %w", err)
	}
	seen.service = s.lookForService(ctx)
	return seen, s.check(ctx, seen.active.Parts, seen.register, seen.service)
}

// afterSuccess returns the content of the stored choice after the success of a
// start that found its own choice in it. A file that has nothing tentative
// stays as it was read.
func afterSuccess(parts StoredParts, content []byte) ([]byte, error) {
	if parts.Tentative == nil {
		return content, nil
	}
	confirmed := parts.Tentative.Choice
	after := StoredParts{Confirmed: &confirmed, Before: &BeforeParts{Confirmed: parts.Confirmed, Limit: parts.Limit}}
	return after.Encode()
}

// holds reports whether the file has the choice of a start: it is the tentative
// one, or the confirmed one with nothing beside it.
func (p StoredParts) holds(c Choice) bool {
	if p.Tentative != nil {
		return p.Tentative.Choice.Same(c)
	}
	return p.Limit == nil && p.Confirmed != nil && p.Confirmed.Same(c)
}

// Judged returns the choice that check 4 compares a start with, or nil when the
// round has none. A tentative choice counts when something was made under it: a
// launch that it does not list, or a service that it does not name.
func (p StoredParts) Judged(launches []string, serviceRuns bool, servicePID int) *Choice {
	if p.Tentative != nil && p.Tentative.madeUnder(launches, serviceRuns, servicePID) {
		return &p.Tentative.Choice
	}
	return p.Confirmed
}

func (t *TentativeChoice) madeUnder(launches []string, serviceRuns bool, servicePID int) bool {
	for _, id := range launches {
		if !slices.Contains(t.Launches, id) {
			return true
		}
	}
	return serviceRuns && (t.ServicePID == 0 || t.ServicePID != servicePID)
}

// launchIDs returns the ID of each launch that the register has, also of the
// workers that were removed.
func (r *Register) launchIDs() []string {
	if r == nil {
		return nil
	}
	var ids []string
	for _, launch := range r.Members {
		ids = append(ids, launch.ID)
	}
	for _, past := range r.Past {
		ids = append(ids, past.LaunchID)
	}
	slices.Sort(ids)
	return ids
}

// check is check 4: the choice of the start against the workers and the
// service of the round.
func (s *LastStep) check(ctx context.Context, parts StoredParts, register *Register, service serviceSeen) error {
	judged := parts.Judged(register.launchIDs(), service.runs, service.pid)
	matters := judged == nil && s.Choice.On || judged != nil && !judged.Same(s.Choice)
	if service.unknown != nil && (s.Service || matters) {
		return fmt.Errorf("state/serve.lock cannot be opened, so it is not known whether a service runs: %s", causeOf(service.unknown))
	}
	if judged == nil {
		// A service without a stored choice has a collector that cannot be read.
		if service.runs && (service.exports || s.Choice.On) || service.unknown != nil && service.exports {
			return errors.New("a service runs and the round has no stored choice, so its collector cannot be read: run bin/factory serve --stop first, then this command again")
		}
		if !s.Choice.On {
			return nil
		}
	} else if judged.Same(s.Choice) {
		return nil
	} else if s.Ungated {
		return fmt.Errorf("the active choice of the round is %s, and this start has %s: use the active choice", judged.Text(), s.Choice.Text())
	}

	var live []string
	if s.Live != nil && register != nil && len(register.Members) > 0 {
		var err error
		if live, err = s.Live(ctx); err != nil {
			return err
		}
	}
	if judged == nil {
		s.earlier = len(live) > 0
		return nil
	}
	var holds []string
	if len(live) > 0 {
		holds = append(holds, "a registered worker is live or cannot be confirmed absent ("+strings.Join(live, ", ")+")")
	}
	if service.runs {
		holds = append(holds, "the service runs")
	}
	if len(holds) == 0 {
		return nil
	}
	return fmt.Errorf("the active choice of the round is %s, and this start has %s, while %s: use the active choice, or stop the workers and the service first (bin/factory agents remove <name>, bin/factory serve --stop)",
		judged.Text(), s.Choice.Text(), strings.Join(holds, " and "))
}

// Succeed records the success of a start that is ready. It finds the round open
// by both markers and renames the start's own file over the stored choice. It
// returns *Overtaken when the start cannot succeed any more, and *NotRecorded
// when the file could not be written.
func (s *LastStep) Succeed() error {
	if s.published {
		return nil
	}
	if s.closed {
		return s.overtaken("the round was closed when it started")
	}
	if cause := s.closedBy(); cause != "" {
		if cause == closedByFile {
			cause = "a close began while it ran"
		}
		return s.overtaken(cause)
	}
	s.hook(PointMarkers)
	err := os.Rename(s.ownPath(), filepath.Join(s.state, ChoiceDir, ChoiceFile))
	if err == nil {
		s.published = true
		return nil
	}
	if !s.ownThere() {
		return s.overtaken("")
	}
	return &NotRecorded{Cause: causeOf(err)}
}

// Lost returns *Overtaken when the start cannot succeed any more, and nil
// while it can.
func (s *LastStep) Lost() error {
	if cause := s.closedBy(); cause != "" {
		if cause == closedByFile {
			cause = "a close began while it ran"
		}
		return s.overtaken(cause)
	}
	if !s.ownThere() {
		return s.overtaken("")
	}
	return nil
}

// overtaken names why a start cannot succeed any more and what is stored now.
// With no cause given, a close or a later start took its file.
func (s *LastStep) overtaken(cause string) error {
	active := ReadActiveChoice(s.folder.RealDir)
	if cause == "" {
		cause = "a close began while it ran"
		if s.closedBy() == "" && active.State == ChoiceStored && !active.Parts.holds(s.Choice) {
			cause = "a close or a later start took its place"
		}
	}
	overtaken := &Overtaken{Cause: cause}
	parts := active.Parts
	switch {
	case active.State == ChoiceUnreadable:
		overtaken.Unreadable = active.Cause
	case parts.Tentative != nil || parts.Limit != nil || parts.Confirmed == nil || !parts.Confirmed.Same(s.Choice):
		overtaken.NotActive = true
	}
	return overtaken
}

// TakeOut takes back what a failed start stored, and nothing else: only when no
// other start is going on, the round is open, the tentative choice is the one
// of this start and nothing was made under it. In every other case the file
// stays, and with it the restriction. The start stops its child before.
func (s *LastStep) TakeOut(ctx context.Context) error {
	if !s.stored || s.published {
		return nil
	}
	s.unlock()
	deadline := s.now().Add(takeOutWait)
	for {
		taken, err := s.tryLock(true)
		if err != nil {
			return err
		}
		if taken {
			break
		}
		if !s.now().Before(deadline) {
			return nil
		}
		if err := s.pause(ctx, startMoment); err != nil {
			return err
		}
	}
	if s.closedBy() != "" {
		return nil
	}
	active := ReadActiveChoice(s.folder.RealDir)
	if active.State != ChoiceStored || active.Parts.Tentative == nil || active.Parts.Tentative.File != s.ownName {
		return nil
	}
	register, err := s.folder.Terminals()
	if err != nil {
		return nil
	}
	service := s.lookForService(ctx)
	if service.unknown != nil || active.Parts.Tentative.madeUnder(register.launchIDs(), service.runs, service.pid) {
		return nil
	}
	without := active.Parts
	without.Tentative = nil
	content, err := without.Encode()
	if err != nil {
		return s.cannotSave(RecordChoiceFile, err)
	}
	if err := s.writeOwn(content); err != nil {
		return err
	}
	s.hook(PointTakeOut)
	if err := os.Rename(s.ownPath(), filepath.Join(s.state, ChoiceDir, ChoiceFile)); err != nil {
		if !s.ownThere() {
			return nil
		}
		return s.cannotSave(RecordChoiceFile, err)
	}
	s.published = true
	return nil
}

// Release lets go of the start lock: after the last launch, and when a service
// is ready. The start can still record its success.
func (s *LastStep) Release() { s.unlock() }

// Close ends the start: it takes its own file away, when it is still there, and
// lets go of the lock.
func (s *LastStep) Close() {
	if s.own != nil {
		if !s.published {
			_ = os.Remove(s.ownPath())
		}
		_ = s.own.Close()
		s.own = nil
	}
	s.unlock()
}

// Abandon closes what the kernel closes when the process of a start dies: the
// start lock and the own file, which stays where it is. A test uses it to stop
// a start for good.
func (s *LastStep) Abandon() {
	if s.own != nil {
		_ = s.own.Close()
		s.own = nil
	}
	s.unlock()
}

func (s *LastStep) makeOwn() error {
	file, err := os.CreateTemp(s.state, StartFilePrefix+strconv.Itoa(os.Getpid())+"-*")
	if err != nil {
		return s.cannotSave("state", err)
	}
	s.own, s.ownName = file, filepath.Base(file.Name())
	if err := file.Chmod(0o644); err != nil {
		return s.cannotSave("state", err)
	}
	return nil
}

func (s *LastStep) ownPath() string { return filepath.Join(s.state, s.ownName) }

func (s *LastStep) ownThere() bool {
	_, err := os.Lstat(s.ownPath())
	return err == nil
}

// writeOwn writes through the open file and never makes its name again.
func (s *LastStep) writeOwn(content []byte) error {
	err := s.own.Truncate(0)
	if err == nil {
		_, err = s.own.WriteAt(content, 0)
	}
	if err == nil {
		err = s.sync(s.own)
	}
	if err != nil {
		return s.cannotSave("state", err)
	}
	return nil
}

// storeChoice writes the stored choice. The first store makes the folder with
// its file in one rename, so no crash leaves a folder without it.
func storeChoice(state string, content []byte, sync func(*os.File) error) error {
	folder := filepath.Join(state, ChoiceDir)
	if _, err := os.Lstat(folder); errors.Is(err, fs.ErrNotExist) {
		temp, err := os.MkdirTemp(state, choiceTempPrefix+"*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(temp)
		if err := writeSynced(temp, ChoiceFile, content, sync); err != nil {
			return err
		}
		if err := os.Chmod(temp, 0o755); err != nil {
			return err
		}
		return os.Rename(temp, folder)
	}
	file, err := os.CreateTemp(state, choiceTempPrefix+"*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer os.Remove(name)
	if err := finishFile(file, content, sync); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(folder, ChoiceFile))
}

func writeSynced(dir, name string, content []byte, sync func(*os.File) error) error {
	file, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	return finishFile(file, content, sync)
}

func finishFile(file *os.File, content []byte, sync func(*os.File) error) error {
	_, err := file.Write(content)
	if err == nil {
		err = file.Chmod(0o644)
	}
	if err == nil {
		err = sync(file)
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

// removeStateFiles takes away the files of state/ whose name begins with
// prefix, but for keep. A listing that fails is never taken for an empty one,
// and a file that is gone already is no failure.
func removeStateFiles(state, prefix, keep string) error {
	entries, err := os.ReadDir(state)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, prefix) || name == keep {
			continue
		}
		if err := os.Remove(filepath.Join(state, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

const closedByFile = "state/closed exists"

// closedBy names what says that the round is closed, or nothing.
func (s *LastStep) closedBy() string {
	if Closed(s.folder.RealDir, nil) {
		return closedByFile
	}
	if snapshot, err := s.folder.ReadLog(); err == nil && Closed("", snapshot.State) {
		return "its event log has round.closed"
	}
	return ""
}

// serviceSeen is one look at the service of the round.
type serviceSeen struct {
	runs    bool
	pid     int
	exports bool // state/telemetry/daemon.lock is taken
	unknown error
}

// lookForService looks at the locks of the service. The lock that serve in the
// foreground holds itself does not count.
func (s *LastStep) lookForService(ctx context.Context) serviceSeen {
	if s.serving {
		return serviceSeen{}
	}
	var seen serviceSeen
	seen.runs, seen.unknown = s.lockTaken(ctx, filepath.Join(s.state, "serve.lock"))
	if seen.runs {
		seen.pid = ServicePID(s.state)
	}
	if seen.runs || seen.unknown != nil {
		seen.exports, _ = s.lockTaken(ctx, filepath.Join(s.state, "telemetry", "daemon.lock"))
	}
	return seen
}

// lockTaken reports whether another process holds a lock file. A file that is
// not there is free. One that cannot be opened is neither.
func (s *LastStep) lockTaken(ctx context.Context, path string) (bool, error) {
	for look := 1; ; look++ {
		file, err := os.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		err = flock(file, syscall.LOCK_EX|syscall.LOCK_NB)
		file.Close()
		switch {
		case err == nil:
			return false, nil
		case !errors.Is(err, syscall.EWOULDBLOCK):
			return false, err
		case look == serviceLooks:
			return true, nil
		}
		if err := s.pause(ctx, serviceLook); err != nil {
			return false, err
		}
	}
}

// ServicePID reads state/serve.pid. It returns 0 when the file is missing or
// does not hold a positive decimal number.
func ServicePID(state string) int {
	raw, err := os.ReadFile(filepath.Join(state, "serve.pid"))
	if err != nil {
		return 0
	}
	text := strings.TrimSpace(string(raw))
	if text == "" || strings.TrimLeft(text, "0123456789") != "" {
		return 0
	}
	pid, err := strconv.Atoi(text)
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// The start lock is an advisory lock on the folder state/, which the kernel
// releases when the process ends.
func (s *LastStep) tryLock(exclusive bool) (bool, error) {
	dir, err := os.Open(s.state)
	if err != nil {
		return false, s.cannotSave("state", err)
	}
	how := syscall.LOCK_SH
	if exclusive {
		how = syscall.LOCK_EX
	}
	switch err := flock(dir, how|syscall.LOCK_NB); {
	case errors.Is(err, syscall.EWOULDBLOCK):
		dir.Close()
		return false, nil
	case err != nil:
		dir.Close()
		return false, fmt.Errorf("the start lock of state/ cannot be taken: %w", err)
	}
	s.lock, s.exclusive = dir, exclusive
	return true, nil
}

func (s *LastStep) unlock() {
	if s.lock == nil {
		return
	}
	_ = flock(s.lock, syscall.LOCK_UN)
	_ = s.lock.Close()
	s.lock, s.exclusive = nil, false
}

func flock(file *os.File, how int) error {
	for {
		if err := syscall.Flock(int(file.Fd()), how); !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}

// moment waits for another start, or refuses when the time is over.
func (s *LastStep) moment(ctx context.Context, deadline time.Time) error {
	if !s.now().Before(deadline) {
		return errors.New("another start of the round is running: run this command again when it has ended")
	}
	return s.pause(ctx, startMoment)
}

func (s *LastStep) pause(ctx context.Context, d time.Duration) error {
	after := s.After
	if after == nil {
		after = time.After
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-after(d):
		return nil
	}
}

func (s *LastStep) sync(file *os.File) error {
	if s.Sync != nil {
		return s.Sync(file)
	}
	return file.Sync()
}

func (s *LastStep) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *LastStep) hook(point StartPoint) {
	if s.Hook != nil {
		s.Hook(point)
	}
}

func unreadableChoice(active Active) error {
	return errors.New("the stored choice cannot be read: " + RecordChoiceFile + ": " + active.Cause)
}

func (s *LastStep) cannotSave(file string, err error) error {
	return fmt.Errorf("the telemetry choice cannot be saved: %s: %s", file, causeOf(err))
}
