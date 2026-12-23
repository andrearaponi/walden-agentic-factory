package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// titled is a round of item A, numbered n, with one minor for each title.
func (f *fixture) titled(n int, dir string, titles ...string) map[string]any {
	var findings []map[string]any
	for _, title := range titles {
		findings = append(findings, finding("minor", title))
	}
	return round(n, f.head(dir), findings...)
}

func TestRepeatsR1AC3(t *testing.T) {
	f, dir := reviewing(t)
	f.ok(pRev, submit(f.roundFile(round(0, f.head(dir),
		finding("major", "One"), finding("minor", "Two"), finding("minor", "Three"))), "A")...)
	f.assigned("A", "wf-reviewer", "round0", "design")

	long := strings.Repeat("abcdefghij", 6)
	for _, form := range []string{"still open", "returned", "made by its correction", "not corrected yet"} {
		for _, c := range []struct{ title, stands string }{
			{form + ": 9.9 the total", `"9.9"`},
			{form + ": 0.4 an id of this round", `"0.4"`},
			{form + ": the total", `"the"`},
			{form + ":", "nothing"},
			{form + ": " + long, `"abcdefghijabcdefghijabcdefghijabcdefghij…"`},
			// The cut counts characters, not bytes.
			{form + ": " + strings.Repeat("é", 41), `"` + strings.Repeat("é", 40) + `…"`},
		} {
			r := f.refused(pRev, submit(f.roundFile(f.titled(0, dir, "A new defect", c.title)), "A"))
			want := "factory review submit: findings[1].title: after \"" + form + ":\" stands " + c.stands +
				", which is not the id of an earlier finding of A\nnext: factory show A\n"
			if r.stderr != want || r.stdout != "" {
				t.Errorf("%q:\ngot:  %q %q\nwant: %q", c.title, r.stderr, r.stdout, want)
			}
		}
	}

	// A round with a wrong commit too gets the message on the commit.
	wrong := f.titled(0, dir, "still open: 9.9")
	wrong["commits"] = map[string]any{"walden-factory": "0123abc"}
	if r := f.refused(pRev, submit(f.roundFile(wrong), "A"), "0123abc"); strings.Contains(r.stderr, "earlier finding") {
		t.Errorf("the message is not the one on the commit: %s", r.stderr)
	}

	// The right id, and a finding that is closed or left.
	closing := f.titled(0, dir, "still open: 0.1 the total")
	closing["closes"] = []string{"0.2"}
	f.ok(pRev, submit(f.roundFile(closing), "A")...)
	f.ok(pRev, "finding", "leave", "A", "0.3", "--reason", "accepted")
	f.assigned("A", "wf-reviewer", "round0", "design")
	f.ok(pRev, submit(f.roundFile(f.titled(0, dir,
		"returned: 0.2 a closed one", "made by its correction: 0.3 a left one", "not corrected yet: 0.1",
		"the total: see still open: 9.9")), "A")...)
	wantType(t, f, "review.round")

	// A round of the integration has no item and is not checked.
	integration := f.worktree("walden-factory", "_integration")
	f.assigned("", "wf-reviewer", "integration", "")
	whole := f.titled(1, integration, "still open: 9.9")
	whole["on"] = "code"
	f.ok(pRev, submit(f.roundFile(whole))...)
	wantType(t, f, "review.round")
}

func TestRepeatsR2AC4(t *testing.T) {
	f, dir := reviewing(t)
	head := f.head(dir)
	// A log as it was: nothing refused a title, whatever id it named. The log
	// numbers the findings 0.1, 0.2 and so on.
	old := func(closes []string, titles ...string) {
		var findings []any
		for _, title := range titles {
			findings = append(findings, finding("major", title))
		}
		data := map[string]any{"round": 0, "on": "design", "commits": map[string]any{"walden-factory": head},
			"findings": findings}
		if closes != nil {
			data["closes"] = closes
		}
		f.put("wf-reviewer", "review.round", "A", data, "")
	}
	old(nil, "the total")
	f.assigned("A", "wf-reviewer", "round0", "design")
	old([]string{"0.1"}, "still open: 0.1 x", "still open: 0.1: x")

	status := func() []string {
		t.Helper()
		var data struct {
			Attention []string `json:"attention"`
		}
		if err := json.Unmarshal([]byte(f.ok(pRev, "status", "--json").stdout), &data); err != nil {
			t.Fatal(err)
		}
		return slices.DeleteFunc(data.Attention, func(line string) bool {
			return !strings.Contains(line, "go back to an earlier one")
		})
	}
	before := snapshot(t, f.dir)
	line := "A: open findings go back to an earlier one: 0.2 (still open: 0.1), 0.3 (still open: 0.1)"
	if got := status(); !slices.Equal(got, []string{line}) {
		t.Errorf("got %q, want %q", got, line)
	}
	if text := f.ok(pRev, "status").stdout; !strings.Contains(text, "\n  ! "+line+"\n") {
		t.Errorf("the text does not have %q:\n%s", line, text)
	}
	if after := snapshot(t, f.dir); after != before {
		t.Errorf("status changed the folder:\n%s\nwas:\n%s", after, before)
	}

	// One that names an unknown id gives no line and no error.
	f, dir = reviewing(t)
	head = f.head(dir)
	old(nil, "still open: 9.9 x")
	if got := status(); len(got) != 0 {
		t.Errorf("an unknown id gave %q", got)
	}
}
