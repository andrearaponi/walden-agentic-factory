package cli

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

// progressView is the page of factory view for the fixture: the reader that the
// command builds, given to the handler of the page, with a recorder and no port.
func (f *fixture) progressView() func(path string) string {
	f.t.Helper()
	env := f.env(nil, nil, nil)
	srv := web.New(web.Config{Folders: []string{f.dir}, Now: env.Now, Zone: env.Zone,
		Read: viewReader(env, 10, 0, 0)})
	handler := srv.Handler([]string{"view.test"})
	return func(path string) string {
		f.t.Helper()
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://view.test"+path, nil))
		if rec.Code != http.StatusOK {
			f.t.Fatalf("%s: %d %s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
}

func TestProgressView(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)
	f.itemA()
	f.assigned("A", "wf-implementer", "implementation", "")
	get := f.progressView()

	page := get("/")
	for _, want := range []string{"<h3>Progress</h3>", "0 of 1 integrated", `<small class="now">open</small>`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page has no %q", want)
		}
	}

	var entries []struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	body := get("/status.json")
	if err := json.Unmarshal([]byte(body), &entries); err != nil || len(entries) != 1 {
		t.Fatalf("status.json: %v %s", err, body)
	}
	var keys []string
	for k := range entries[0].Data {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	want := strings.Fields("agents at attention disk_free_gb events factory format herdr items paused_since resources round waiting")
	if !slices.Equal(keys, want) {
		t.Errorf("keys of format 1: %q", keys)
	}
	// The folder of the test carries its name.
	rest := strings.ReplaceAll(body, f.dir, "")
	if strings.Contains(strings.ToLower(rest), "progress") || strings.Contains(rest, "integrated,") {
		t.Errorf("status.json has a word of Progress: %s", body)
	}
}

// walked is what the page says about the round and about item A at one point of
// the walk.
type walked struct {
	items, answer, inTheWay, project string
	state, next                      string // next is the line that says who can move A on
	step                             string // the row of the open step: holder and elapsed
}

var (
	walkFact = regexp.MustCompile(`(?s)<div><dt>(.*?)</dt><dd>(.*?)</dd></div>`)
	walkTags = regexp.MustCompile(`<[^>]*>`)
	walkOpen = regexp.MustCompile(`(?s)<tr><td data-label="Step">.*?</td><td data-label="Holder">(.*?)</td>` +
		`<td data-label="Elapsed">(.*?)</td>`)
	walkState = regexp.MustCompile(`(?s)<small class="now">(.*?)</small>`)
	walkNext  = regexp.MustCompile(`<p>((?:can move it on|nobody is named): [^<]*)</p>`)
	walkMore  = regexp.MustCompile(`(?s)<details.*?</details>`)
)

func walkedPage(page string) walked {
	// The details have lines of their own.
	page = walkMore.ReplaceAllString(page, "")
	text := func(markup string) string { return html.UnescapeString(walkTags.ReplaceAllString(markup, "")) }
	facts := map[string]string{}
	for _, m := range walkFact.FindAllStringSubmatch(page, -1) {
		facts[m[1]] = text(m[2])
	}
	out := walked{items: facts["Items"], answer: facts["To answer"], inTheWay: facts["In the way"], project: facts["Project"]}
	if m := walkState.FindStringSubmatch(page); m != nil {
		out.state = text(m[1])
	}
	if m := walkNext.FindStringSubmatch(page); m != nil {
		out.next = text(m[1])
	}
	if m := walkOpen.FindStringSubmatch(page); m != nil {
		out.step = text(m[1]) + ", " + text(m[2])
	}
	return out
}

// TestProgressWalk takes one item through a round with the real commands and
// reads the page after each.
func TestProgressWalk(t *testing.T) {
	f := newFixture(t)
	f.zone = time.UTC
	f.clock = clocktest.New(fixtureNow)
	item := f.worktree("walden-factory", "event-log")
	integration := f.worktree("walden-factory", "_integration")
	get := f.progressView()

	const (
		left     = "0 of 1 integrated, 0 of those delivered; 1 left, 0 with a merge requested"
		asked    = "0 of 1 integrated, 0 of those delivered; 1 left, 1 with a merge requested"
		done     = "1 of 1 integrated, 0 of those delivered; 0 left, 0 with a merge requested; the delivery is still to come"
		nobody   = "nobody has a blocking question to answer"
		nothing  = "nothing is known to hold it up"
		noNote   = "the total cannot be estimated: there is no estimate note"
		estimate = "estimate of the assistant, given 2026-12-07 14:24 and valid until 2026-12-09 12:00: " +
			"the end of the project is at 2026-12-10 18:00. It is an estimate and not a measure. The end of the project " +
			"is when no item is left and the integration, the test and the final verification have passed; " +
			"the delivery comes after it"
		byOrch = "can move it on: orchestrator"
	)

	// after runs the command some minutes after the one before and reads the page.
	after := func(minutes int, want walked, pane string, args ...string) {
		t.Helper()
		f.clock.Advance(time.Duration(minutes) * time.Minute) // clock-bound
		f.ok(pane, args...)
		if got := walkedPage(get("/")); got != want {
			t.Errorf("after %v:\n%+v\nwant:\n%+v", args[:2], got, want)
		}
	}
	commit := func(dir, file string) string { return "walden-factory=" + f.commit(dir, file, file+"\n") }

	after(0, walked{left, nobody, "A has not started", noNote, "not started", "", ""},
		pOrch, "item", "add", "A", "--title", "The log", "--kind", "feature", "--feature", "event-log",
		"--source", "plan", "--worktree", "walden-factory=wt/walden-factory/event-log")
	after(1, walked{left, nobody, nothing, noNote, "open", "can move it on: wf-spec (free)", "wf-spec, free, 0 min"},
		pOrch, "assign", "A", "--to", "wf-spec", "--step", "design")
	stopped := "design of A is blocked; the orchestrator can move it on"
	after(10, walked{left, nobody, stopped, noNote, "blocked", byOrch, "wf-spec, free, 10 min"},
		pSpec, "blocked", "A", "--reason", "no proof can run")
	after(10, walked{left, "for the operator: 1", "question 1 for the operator is open (A)", noNote, "blocked",
		"can move it on: operator", "wf-spec, free, 20 min, of which 10 min recorded wait"},
		pOrch, "ask", "--item", "A", "--file", f.questionFile(question("operator", true)))
	after(5, walked{left, nobody, stopped, noNote, "blocked", byOrch, "wf-spec, free, 25 min, of which 15 min recorded wait"},
		noPane, "answer", "1", "--text", "Yes.")
	after(5, walked{left, nobody, nothing, noNote, "open", "can move it on: wf-spec (free)",
		"wf-spec, free, 30 min, of which 20 min recorded wait"},
		pOrch, "assign", "A", "--to", "wf-spec", "--step", "design")
	spec := commit(item, "design.md")
	after(9, walked{left, nobody, nothing, noNote, "next step not given", byOrch, ""},
		pSpec, "done", "A", "--step", "design", "--commit", spec, "--text", "The design.")
	after(1, walked{left, nobody, nothing, noNote, "open", "can move it on: wf-reviewer (free)", "wf-reviewer, free, 0 min"},
		pOrch, "assign", "A", "--to", "wf-reviewer", "--step", "round0", "--on", "design")
	after(20, walked{left, nobody, nothing, noNote, "next step not given", byOrch, ""},
		pRev, "review", "submit", "A", "--file", f.roundFile(round(0, f.head(item))))
	after(1, walked{left, nobody, nothing, noNote, "open", "can move it on: wf-implementer (free)",
		"wf-implementer, free, 0 min"},
		pOrch, "assign", "A", "--to", "wf-implementer", "--step", "implementation")
	code := commit(item, "code.go")
	after(30, walked{left, nobody, nothing, noNote, "next step not given", byOrch, ""},
		pImpl, "done", "A", "--step", "implementation", "--commit", code)
	after(1, walked{asked, nobody, nothing, noNote, "merge requested", "can move it on: assistant", ""},
		pOrch, "merge", "request", "A")
	after(1, walked{asked, nobody, nothing + "; the round is paused", noNote, "merge requested",
		"nobody is named: the round is paused", ""},
		noPane, "hold", "--text", "limit")
	after(45, walked{asked, nobody, nothing, noNote, "merge requested", "can move it on: assistant", ""},
		noPane, "resume")
	after(5, walked{asked, nobody, nothing, estimate, "merge requested", "can move it on: assistant", ""},
		noPane, "note", "--text", "project estimate: 2026-12-10T18:00Z, valid until 2026-12-09T12:00Z")
	f.mergeInto(integration, f.head(item))
	after(1, walked{done, nobody, nothing, estimate, "integrated ✓", "", ""},
		noPane, "merge", "done", "A")
}
