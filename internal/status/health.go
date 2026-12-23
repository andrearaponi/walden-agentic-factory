package status

// The section Health: finished lines that the text prints and the page wraps in
// markup, so that the two cannot say different things. They come from the event
// log, the close marker and the clock, and never from Core.

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const (
	healthWidth = 100 // the longest line of the section in the text
	healthName  = 8   // what a line leaves at least to each name
)

// HealthPart is a piece of a line of Health. A name is an item id, a holder or
// a repository: the text cuts only names.
type HealthPart struct {
	Text string
	Name bool
}

// HealthLine is one line. Indent counts its leading spaces in the text.
type HealthLine struct {
	Indent int
	Parts  []HealthPart
}

// HealthEntry is one line of the round, or an item with its lines.
type HealthEntry []HealthLine

// HealthAge is the time since something, in whole minutes.
type HealthAge struct {
	Minutes int
	Unknown bool // the time of the event cannot be read
}

// HealthStep is an open step of an item or of the round.
type HealthStep struct {
	Step   string
	Holder string
	State  string // open, blocked, paused
	Age    HealthAge
}

// HealthResult is the last thing that an item produced: a closed step, an
// approved phase or a merge in a repository.
type HealthResult struct {
	Step  string
	Phase string
	Repo  string
	Age   HealthAge
}

// HealthItem is an item that is active or has an open step.
type HealthItem struct {
	ID         string
	Result     *HealthResult // nil: no result yet
	Step       *HealthStep
	Diagnostic bool // a standalone diagnostic that reported

	AfterRound0  int
	AfterReview  int
	BeforeReview int

	CodeReviewed bool
	Subject      string // of the last review, empty when there was none
	Open         board.Counts
	BeforeFixes  bool // no review has followed the last closed fixes
}

// HealthClosed is the round step that was closed last.
type HealthClosed struct {
	Step     string
	Age      HealthAge
	ByReview bool
}

// HealthIntegration is what the reviews of the integration left.
type HealthIntegration struct {
	Reviewed  bool
	Reclosed  bool      // closed again after its last review
	ReviewAge HealthAge // of the last review
	Open      board.Counts
}

// HealthWait is a next move that somebody owes.
type HealthWait struct {
	Kind     round.MoveKind
	Owner    string
	Item     string // empty for a move of the round
	Step     string
	State    string
	Repo     string
	Question int
	Age      HealthAge
	Resumed  *HealthAge // the time since the resume, for an older move
}

// HealthFacts is everything that the lines of Health say.
type HealthFacts struct {
	Damaged bool // a complete line of the log is not valid

	Queued, Active, Ready, Delivered, Integrated, Dropped int
	AfterDelivery                                         bool

	WaitsOff    string // paused or closed: no wait is shown
	Waits       []HealthWait
	RoundOpen   []HealthStep
	RoundClosed *HealthClosed
	Integration *HealthIntegration
	Items       []HealthItem
}

func fixed(s string) HealthPart { return HealthPart{Text: s} }

func named(s string) HealthPart {
	return HealthPart{Name: true, Text: strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)}
}

func line(indent int, parts ...HealthPart) HealthLine {
	return HealthLine{Indent: indent, Parts: parts}
}

func single(indent int, parts ...HealthPart) HealthEntry {
	return HealthEntry{line(indent, parts...)}
}

// taken is what the line needs with no name longer than most.
func (l HealthLine) taken(most int) int {
	n := l.Indent
	for _, p := range l.Parts {
		width := utf8.RuneCountInString(p.Text)
		if p.Name && width > most {
			width = most
		}
		n += width
	}
	return n
}

func (l HealthLine) hasRoom() bool { return l.taken(healthName) <= healthWidth }

// Cut is the line as the text prints it. The names share what the fixed parts
// leave, and one that needs less leaves the rest to the others.
func (l HealthLine) Cut() string {
	left := healthWidth - l.taken(0)
	var widths []int
	for _, p := range l.Parts {
		if p.Name {
			widths = append(widths, utf8.RuneCountInString(p.Text))
		}
	}
	slices.Sort(widths)
	share := healthWidth
	for i, w := range widths {
		if w*(len(widths)-i) > left {
			share = max(left/(len(widths)-i), 1)
			break
		}
		left -= w
	}
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", l.Indent))
	for _, p := range l.Parts {
		if p.Name {
			b.WriteString(cutRunes(p.Text, share))
		} else {
			b.WriteString(p.Text)
		}
	}
	return b.String()
}

// AgeWords is a number of minutes in the form of a waiting age.
func AgeWords(minutes int) string {
	days := minutes / 1440
	hours := minutes % 1440 / 60
	mins := minutes % 60
	if days > 0 {
		return fmt.Sprintf("%d d %d h", days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf("%d h %d min", hours, mins)
	}
	return fmt.Sprintf("%d min", mins)
}

func (a HealthAge) words() string {
	if a.Unknown {
		return "time unknown"
	}
	return AgeWords(a.Minutes)
}

// ago follows a word: " 5 min ago", or ", time unknown".
func (a HealthAge) ago(before string) string {
	if a.Unknown {
		return ", time unknown"
	}
	return before + AgeWords(a.Minutes) + " ago"
}

var severityNames = []string{"blocker", "major", "minor", "nit"}

func bySeverity(c board.Counts) []int { return []int{c.Blocker, c.Major, c.Minor, c.Nit} }

// openWords names the open findings, with no severity that has none.
func openWords(c board.Counts) string {
	var out []string
	for i, n := range bySeverity(c) {
		if n > 0 {
			out = append(out, strconv.Itoa(n)+" "+severityNames[i])
		}
	}
	if len(out) == 0 {
		return "no finding open"
	}
	return strings.Join(out, ", ") + " open"
}

// openRow is the four counts in the order of the key, zeros included.
func openRow(c board.Counts) string {
	var out []string
	for _, n := range bySeverity(c) {
		out = append(out, strconv.Itoa(n))
	}
	return strings.Join(out, "/")
}

// HealthLines writes the facts as the lines of the section, in its order. The
// choice between words and rows is made here, once for the text and the page.
func HealthLines(f HealthFacts) []HealthEntry {
	if f.Damaged {
		return []HealthEntry{
			single(2, fixed("progress, fixes, reviews and waits are unknown: a line of the event log is not valid")),
			single(2, fixed("run factory log verify. The counts of the other sections cover only the readable lines")),
		}
	}

	var items []HealthEntry
	keyOfFixes, keyOfFindings := false, false
	for _, it := range f.Items {
		entry, inRows := it.ordinary(), false
		for _, l := range entry {
			inRows = inRows || !l.hasRoom()
		}
		if inRows {
			entry = it.rows()
			keyOfFixes = true
			keyOfFindings = keyOfFindings || it.Subject != "" && it.Open != (board.Counts{})
		}
		items = append(items, entry)
	}

	integration, integrationRows := f.integrationLine()
	keyOfFindings = keyOfFindings || integrationRows

	out := []HealthEntry{f.itemCounts()}
	if keyOfFixes {
		out = append(out, single(2, fixed("key of fixes: after round 0/after code review/before any review")))
	}
	if keyOfFindings {
		out = append(out, single(2, fixed("key of open findings: blocker/major/minor/nit")))
	}
	switch {
	case f.WaitsOff != "":
		out = append(out, single(2, fixed("waits: none shown, the round is "+f.WaitsOff)))
	case len(f.Waits) == 0:
		out = append(out, single(2, fixed("waits: none")))
	}
	for _, w := range f.Waits {
		out = append(out, w.entry())
	}
	for _, s := range f.RoundOpen {
		out = append(out, single(2, fixed("round step "+s.Step+" "+s.Age.words()+", "), named(s.Holder), fixed(", "+s.State)))
	}
	if c := f.RoundClosed; c != nil {
		words := "round step closed last: " + c.Step + c.Age.ago(", ")
		byHolder := c.Step == "integration" && !c.ByReview
		if byHolder {
			words += ", without a review"
		}
		if integrationRows {
			switch {
			case byHolder:
				words += "; review" + f.Integration.ReviewAge.ago(" ")
			case c.Step != "integration":
				words += "; " + f.Integration.subject() + f.Integration.ReviewAge.ago(" ")
			}
		}
		out = append(out, single(2, fixed(words)))
	}
	if integration != nil {
		out = append(out, integration)
	}
	return append(out, items...)
}

// entry is the line of a wait: who has the move, what it is and how old it is.
func (w HealthWait) entry() HealthEntry {
	parts := []HealthPart{fixed("waits on " + w.Owner + ": ")}
	switch w.Kind {
	case round.MoveNextStep:
		parts = append(parts, named(w.Item), fixed(", next step"))
	case round.MoveStoppedStep:
		if w.Item == "" {
			parts = append(parts, fixed("round step "+w.Step+" "+w.State))
		} else {
			parts = append(parts, named(w.Item), fixed(", "+w.Step+" "+w.State))
		}
	case round.MoveQuestion:
		if w.Item == "" {
			parts = append(parts, fixed("round question "+strconv.Itoa(w.Question)))
		} else {
			parts = append(parts, fixed("question "+strconv.Itoa(w.Question)+" of "), named(w.Item))
		}
	case round.MoveMerge:
		parts = append(parts, named(w.Item), fixed(", merge in "), named(w.Repo))
	case round.MoveAfterRoundStep:
		parts = append(parts, fixed("what follows "+w.Step))
	}
	age := ", " + w.Age.words()
	if w.Resumed != nil {
		age += " (" + w.Resumed.words() + " since resume)"
	}
	return HealthEntry{line(2, append(parts, fixed(age))...)}
}

// itemCounts is the first line, broken after the active items when the counts
// leave no room.
func (f HealthFacts) itemCounts() HealthEntry {
	if f.Queued == 0 && f.Active == 0 && f.Delivered == 0 && f.Integrated == 0 && f.Dropped == 0 {
		return single(2, fixed("items: none in the log"))
	}
	integrated := "integrated"
	if f.AfterDelivery {
		integrated += " since"
	}
	first := fmt.Sprintf("items: %d queued, %d active (%d ready),", f.Queued, f.Active, f.Ready)
	second := fmt.Sprintf("%d delivered, %d %s, %d dropped", f.Delivered, f.Integrated, integrated, f.Dropped)
	if one := line(2, fixed(first+" "+second)); one.hasRoom() {
		return HealthEntry{one}
	}
	return HealthEntry{line(2, fixed(first)), line(4, fixed(second))}
}

func (i *HealthIntegration) subject() string {
	if i.Reclosed {
		return "integration reclosed, review"
	}
	return "integration review"
}

// integrationLine is the line of the integration, or nil, and whether it had to
// become a row.
func (f HealthFacts) integrationLine() (HealthEntry, bool) {
	i := f.Integration
	switch {
	case i == nil:
		return nil, false
	case !i.Reviewed:
		return single(2, fixed("integration closed and never reviewed")), false
	}
	ordinary := line(2, fixed(i.subject()+i.ReviewAge.ago(" ")+": "+openWords(i.Open)))
	if ordinary.hasRoom() {
		return HealthEntry{ordinary}, false
	}
	return single(2, fixed("integration: "+openRow(i.Open))), true
}

// resultParts is the id and the last result, which start the first line in both
// forms.
func (it HealthItem) resultParts() []HealthPart {
	parts := []HealthPart{named(it.ID), fixed(": ")}
	switch r := it.Result; {
	case r == nil:
		return append(parts, fixed("no result yet"))
	case r.Repo != "":
		return append(parts, fixed("merged in "), named(r.Repo), fixed(r.Age.ago(" ")))
	case r.Phase != "":
		return append(parts, fixed(r.Phase+" approved"+r.Age.ago(" ")))
	default:
		return append(parts, fixed(r.Step+" closed"+r.Age.ago(" ")))
	}
}

// stepParts is the open step, or the report of a diagnostic, or nothing.
func (it HealthItem) stepParts() []HealthPart {
	if s := it.Step; s != nil {
		return []HealthPart{fixed(s.Step + " " + s.Age.words() + ", "), named(s.Holder), fixed(", " + s.State)}
	}
	if it.Diagnostic {
		return []HealthPart{fixed("diagnostic reported")}
	}
	return nil
}

// ordinary is the item in words: three lines at most.
func (it HealthItem) ordinary() HealthEntry {
	first := append(it.resultParts(), fixed(fmt.Sprintf("; fixes: %d after round 0, %d after code review",
		it.AfterRound0, it.AfterReview)))
	entry := HealthEntry{line(2, first...)}

	second := it.stepParts()
	add := func(words string) {
		if len(second) > 0 {
			words = "; " + words
		}
		second = append(second, fixed(words))
	}
	if !it.CodeReviewed {
		add("code not reviewed")
	}
	if it.BeforeReview > 0 {
		add("fixes before any review: " + strconv.Itoa(it.BeforeReview))
	}
	if len(second) > 0 {
		entry = append(entry, line(4, second...))
	}

	if it.Subject != "" {
		words := it.Subject + ": " + openWords(it.Open)
		if it.BeforeFixes {
			words += ", before last fixes"
		}
		entry = append(entry, line(4, fixed(words)))
	}
	return entry
}

// rows is the item when a count leaves no room for the words: the key above
// says what each place counts.
func (it HealthItem) rows() HealthEntry {
	first := it.resultParts()
	if step := it.stepParts(); step != nil {
		first = append(append(first, fixed("; ")), step...)
	}
	words := fmt.Sprintf("fixes %d/%d/%d", it.AfterRound0, it.AfterReview, it.BeforeReview)
	if !it.CodeReviewed {
		words += "; code not reviewed"
	}
	if it.Subject != "" {
		words += "; " + it.Subject
	}
	entry := HealthEntry{line(2, first...), line(3, fixed(words))}
	if it.Subject == "" {
		return entry
	}
	open := "no finding open"
	if it.Open != (board.Counts{}) {
		open = openRow(it.Open)
		if it.BeforeFixes {
			open += " before last fixes"
		}
	}
	return append(entry, line(3, fixed(open)))
}

// ageAt is the time since a timestamp of the log, never below zero.
func ageAt(at string, now time.Time) HealthAge {
	then, ok := round.ParseTime(at)
	if !ok {
		return HealthAge{Unknown: true}
	}
	return minutesSince(then, now)
}

func minutesSince(then, now time.Time) HealthAge {
	return HealthAge{Minutes: max(int(now.Sub(then)/time.Minute), 0)}
}

func healthStep(step *board.Step, now time.Time) HealthStep {
	state := step.Status
	if state != "blocked" && state != "paused" {
		state = "open"
	}
	return HealthStep{Step: step.Step, Holder: step.Holder, State: state, Age: ageAt(step.At, now)}
}

// healthWaits is the moves that are owed, with their ages.
func healthWaits(snap *round.Snapshot, now time.Time) []HealthWait {
	resumed, hasResume := round.LastResumeTime(snap.Events, snap.State)
	var out []HealthWait
	for _, m := range round.Moves(snap.Events, snap.State) {
		w := HealthWait{Kind: m.Kind, Owner: m.Owner, Item: m.Item, Step: m.Step, State: m.State,
			Repo: m.Repo, Question: m.Question, Age: ageAt(m.At, now)}
		if due, ok := round.ParseTime(m.At); ok && hasResume && due.Before(resumed) {
			since := minutesSince(resumed, now)
			w.Resumed = &since
		}
		out = append(out, w)
	}
	return out
}

// healthFacts reads the facts of the section from one reading of the log and
// the close marker. A closed round wins over a paused one.
func healthFacts(snap *round.Snapshot, closed bool, now time.Time) HealthFacts {
	if len(snap.Report.Problems) > 0 {
		return HealthFacts{Damaged: true}
	}
	var f HealthFacts
	switch {
	case closed:
		f.WaitsOff = "closed"
	case snap.State.Status == "held":
		f.WaitsOff = "paused"
	default:
		f.Waits = healthWaits(snap, now)
	}
	for _, e := range snap.Events {
		f.AfterDelivery = f.AfterDelivery || e.Type == "delivery.merged"
	}
	corrections := round.CorrectionsByItem(snap.Events)
	for _, it := range snap.State.Items {
		active := false
		switch it.Phase {
		case "queued":
			f.Queued++
		case "integrated":
			f.Integrated++
		case "delivered":
			f.Delivered++
		case "dropped":
			f.Dropped++
		default:
			active = true
			f.Active++
			if it.Phase == "ready" {
				f.Ready++
			}
		}
		if !active && it.Step == nil {
			continue
		}
		f.Items = append(f.Items, healthItem(it, corrections[it.ID], now))
	}

	for _, name := range board.RoundStepNames() {
		if t := snap.State.RoundSteps[name]; t != nil && t.Step != nil {
			f.RoundOpen = append(f.RoundOpen, healthStep(t.Step, now))
		}
	}
	if name, done, byReview := round.LastRoundStep(snap.State); done != nil {
		f.RoundClosed = &HealthClosed{Step: name, Age: ageAt(done.At, now), ByReview: byReview}
	}
	if t := snap.State.RoundSteps["integration"]; t != nil {
		switch n := len(t.Rounds); {
		case n > 0:
			last := t.Rounds[n-1]
			f.Integration = &HealthIntegration{Reviewed: true, ReviewAge: ageAt(last.At, now),
				Reclosed: t.LastDone != nil && t.LastDone.Seq > last.Seq, Open: round.OpenFindings(t)}
		case t.LastDone != nil:
			f.Integration = &HealthIntegration{}
		}
	}
	return f
}

func healthItem(it *board.Item, c round.Corrections, now time.Time) HealthItem {
	h := HealthItem{ID: it.ID, AfterRound0: c.AfterRound0, AfterReview: c.AfterCodeReview,
		BeforeReview: c.BeforeReview, CodeReviewed: round.LastVerdict(it) != nil, Diagnostic: round.Reported(it)}
	if r := round.LastResult(it); r != nil {
		h.Result = &HealthResult{Step: r.Step, Phase: r.Phase, Repo: r.Repo, Age: ageAt(r.At, now)}
	}
	if it.Step != nil {
		s := healthStep(it.Step, now)
		h.Step = &s
	}
	if n := len(it.Rounds); n > 0 {
		last := it.Rounds[n-1]
		if last.Round == 0 {
			h.Subject = "round 0 on " + last.On
		} else {
			h.Subject = "review on " + last.On
		}
		h.Open = round.OpenFindings(&it.Track)
		h.BeforeFixes = c.LastClosed > last.Seq && h.Open != (board.Counts{})
	}
	return h
}
