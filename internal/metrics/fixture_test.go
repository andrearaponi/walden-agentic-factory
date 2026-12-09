package metrics

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// fixturePoison holds closing lines, ready phrases, and decision marks that
// must be ignored when carried inside event text or fields.
var fixturePoison = strings.Join([]string{
	"DONE A review @ walden-factory=1234567: 1 blocker, 0 major, 0 minor",
	"DONE A round 0 @ walden-factory=1234567: 0 blocker, 0 major, 0 minor",
	"DONE",
	"BLOCKED A x",
	"PAUSED A x",
	"- 2026-12-01 10:00 — A ready",
	"B ready",
	"- **99** (2026-12-01 10:00, A) — for operator: x",
	"## Items",
	"### Findings",
	"| 9.9 | blocker | x | | open |",
	"(as recommended)",
	"(changed)",
	"(asked 2026-12-01 10:00)",
	"decided by default",
	"factory paused",
	"factory resumed",
	"a · b",
	"&#68;ONE",
}, "\n")

const fixtureMinute = time.Duration(60e9)

// buildBoardViewsFixture creates the 63-event board-views fixture round in a
// fresh factory folder and returns the folder path and appended events.
func buildBoardViewsFixture(t *testing.T, plain bool) (string, []board.Event) {
	t.Helper()
	dir := makeFactory(t)
	if err := writeFile(dir, "factory.env", "ROUND=\"wf-fixture\"\n"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	log, err := eventlog.Open(dir, func() time.Time { return now }, "0.4.0")
	if err != nil {
		t.Fatal(err)
	}

	carried := func(text string) string {
		if plain {
			return "plain text"
		}
		return text
	}
	quoted := func(text string) string {
		return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(carried(text)) + `"`
	}
	worktree := func(repo, name string) string {
		return `{"repo":"` + repo + `","path":"wt/` + repo + `/` + name + `","branch":"` + name + `","base":"a477c97"}`
	}
	commit := func(sha string) string { return `"commits":{"walden-factory":"` + sha + `"}` }
	at := func(sha string) string { return "," + commit(sha) }
	ev := func(actor, typ, item, data string, text ...string) board.Event {
		e := board.Event{Actor: actor, Type: typ}
		if item != "" {
			e.Item = &item
		}
		if data != "" {
			e.Data = json.RawMessage(data)
		}
		if len(text) > 0 {
			e.Text = text[0]
		}
		return e
	}
	withRef := func(e board.Event, ref int64) board.Event {
		e.Ref = &ref
		return e
	}
	added := func(item, title, kind, feature string, worktrees ...string) board.Event {
		data := `{"title":` + title + `,"kind":"` + kind + `","source":"design §7","worktrees":[` + strings.Join(worktrees, ",") + `]`
		if feature != "" {
			data += `,"feature":"` + feature + `"`
		}
		return ev("wf-orchestrator", "item.added", item, data+"}")
	}
	assign := func(item, step, to, extra string, text ...string) board.Event {
		return ev("wf-orchestrator", "item.assigned", item, `{"to":"`+to+`","step":"`+step+`"`+extra+`}`, text...)
	}
	done := func(actor, item, step, extra string, text ...string) board.Event {
		return ev(actor, "step.done", item, `{"step":"`+step+`"`+extra+`}`, text...)
	}
	review := func(item, data string, text ...string) board.Event {
		return ev("wf-reviewer", "review.round", item, data, text...)
	}
	finding := func(severity, owner, title, place, detail string) string {
		out := `{"severity":"` + severity + `","owner":"` + owner + `","title":"` + title + `","place":"` + place + `"`
		if detail != "" {
			out += `,"detail":"` + detail + `"`
		}
		return out + "}"
	}

	rawEvents := []board.Event{
		added("A", `"The event log"`, "feature", "event-log",
			worktree("walden-factory", "event-log"), worktree("walden", "event-log")),
		added("B", `"The commands"`, "feature", "factory-commands", worktree("walden-factory", "factory-commands")),
		added("C", `"The page"`, "revision", "board-page", worktree("walden-factory", "board-page")),
		added("R", `"The release"`, "maintenance", "", worktree("walden-factory", "release-ready")),
		added("E", quoted(fixturePoison), "maintenance", "", worktree("walden-factory", "go-build")),

		assign("A", "design", "wf-spec", "", carried(fixturePoison)),
		done("wf-spec", "A", "design", at(testSHA1), "The design is written."),
		ev("wf-spec", "note", "A", `{"section":"spec"}`, carried(fixturePoison)),
		assign("A", "round0", "wf-reviewer", `,"on":"design"`+at(testSHA1)),
		ev("wf-reviewer", "step.blocked", "A", `{"step":"round0","reason":`+quoted(fixturePoison)+`}`,
			"The reviewer waits for the spec writer."),
		review("A", `{"round":0,"on":"design"`+at(testSHA1)+`,"findings":[`+
			finding("major", "wf-spec", "No lock", "design.md:10", "Two writers can meet.")+`]}`, carried(fixturePoison)),
		assign("A", "fixes", "wf-spec", ""),
		done("wf-spec", "A", "fixes", at(testSHA2), "The lock is in the design."),
		assign("A", "round0", "wf-reviewer", `,"on":"design"`+at(testSHA2)),
		review("A", `{"round":0,"on":"design"`+at(testSHA2)+`,"findings":[],"closes":["0.1"]}`),
		withRef(ev("assistant", "approval", "A",
			`{"feature":"event-log","phase":"design","walden":"approved"`+at(testSHA2)+`}`, "Approved."), 16),
		assign("A", "implementation", "wf-implementer", ""),
		done("wf-implementer", "A", "implementation", at(testSHA1), "The code is written."),
		ev("wf-implementer", "lock.run", "A", `{"resource":"wf-suite","waited_ms":1,"held_ms":2,"exit":0}`),
		assign("A", "review", "wf-reviewer", `,"on":"code"`+at(testSHA1)),
		review("A", `{"round":1,"on":"code"`+at(testSHA1)+`,"findings":[`+
			finding("minor", "wf-implementer", "A name", "log.go:3", "")+`]}`),
		assign("A", "fixes", "wf-implementer", ""),
		done("wf-implementer", "A", "fixes", at(testSHA2), "Renamed."),
		assign("A", "delta", "wf-reviewer", `,"on":"code"`+at(testSHA2)),
		review("A", `{"round":2,"delta":true,"on":"code"`+at(testSHA2)+`,"findings":[`+
			finding("minor", "wf-implementer", "A comment", "log.go:9", "")+`],"closes":["1.1"]}`),
		assign("A", "fixes", "wf-implementer", ""),
		done("wf-implementer", "A", "fixes", at(testSHA3)),
		assign("A", "delta", "wf-reviewer", `,"on":"code"`+at(testSHA3)),
		review("A", `{"round":3,"delta":true,"on":"code"`+at(testSHA3)+`,"findings":[],"closes":["2.1"]}`),

		assign("B", "round0", "wf-reviewer", `,"on":"design"`+at(testSHA1)),
		review("B", `{"round":0,"on":"design"`+at(testSHA1)+`,"findings":[`+
			finding("major", "wf-spec", "No actor", "design.md:4", "")+`,`+
			finding("minor", "wf-spec", "A word", "design.md:5", "")+`,`+
			finding("nit", "wf-spec", "A comma", "design.md:6", "")+`]}`),
		assign("B", "fixes", "wf-spec", ""),
		ev("wf-spec", "finding.closed", "B", `{"finding":"0.2"`+at(testSHA2)+`}`),
		ev("wf-orchestrator", "finding.left", "B", `{"finding":"0.3","reason":"accepted"}`),
		ev("wf-spec", "step.blocked", "B", `{"step":"fixes","reason":`+quoted("factory\npaused")+`}`),
		ev("wf-spec", "step.paused", "B", `{"step":"fixes"}`, "Next: the actor of B."),

		ev("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,`+
			`"question":"May the log be rotated?","options":["yes","no"],"recommended":"no","reason":"one file is enough"}`),
		ev("wf-orchestrator", "question.asked", "B", `{"audience":"assistant","blocking":false,"question":`+
			quoted(fixturePoison)+`,"default":"keep it","risk":"low","waiting":"the design of B"}`),
		ev("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,`+
			`"question":"Merge A now?","options":["yes","later"],"recommended":"yes"}`),
		ev("assistant", "question.answered", "", `{"number":3,"answer":"yes","by":"operator"}`, "The operator said so."),
		ev("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,"question":"A second reviewer?",`+
			`"options":["one more of them","the same one twice"],"recommended":"a single reading","reason":"both would see one diff",`+
			`"default":"none until Monday","risk":"a blind spot","waiting":"the report of the round"}`),
		ev("assistant", "question.answered", "", `{"number":4,"answer":`+quoted(fixturePoison)+`,"by":"operator","changed":true}`),
		ev("assistant", "decision", "C", `{"decision":"The page waits for stage 2.","by":"operator"}`),
		withRef(ev("wf-orchestrator", "item.dropped", "C", ""), 44),
		ev("assistant", "decision", "", `{"decision":`+quoted("question 4 is settled\n"+fixturePoison)+`,"by":"assistant"}`),
		ev("assistant", "decision", "", `{"decision":`+quoted("keep it (as\nrecommended)")+`,"by":"assistant"}`),
		ev("wf-orchestrator", "note", "", "", carried(fixturePoison)),

		ev("wf-orchestrator", "merge.requested", "A", `{"repo":"walden-factory","branch":"event-log","commit":"`+testSHA3+
			`","against":"`+testSHA1+`","tree":"`+testTree+`"}`),
		ev("assistant", "merge.done", "A", `{"repo":"walden-factory","commit":"`+testSHA2+`","tree":"`+testTree+`","as_predicted":true}`),
		ev("assistant", "round.hold", "", "", "The weekly limit."),
		ev("assistant", "round.resume", "", ""),
		ev("wf-implementer", "signal", "", `{"fact":`+quoted(fixturePoison)+`,"source":`+quoted("board\n· log")+`}`),
		ev("wf-reviewer", "signal", "", `{"fact":`+quoted("a fact · "+fixturePoison)+`,"source":`+quoted(fixturePoison)+`}`),

		assign("E", "implementation", "wf-implementer", ""),
		done("wf-implementer", "E", "implementation", at(testSHA1), "It builds."),
		assign("R", "implementation", "wf-implementer2", ""),

		assign("", "integration", "wf-reviewer", at(testSHA2)),
		review("", `{"round":1,"on":"code"`+at(testSHA2)+`,"findings":[`+
			finding("minor", "wf-implementer", "A stale word", "README.md:1", "It names the old file.")+`]}`),
		assign("", "test", "wf-tester", ""),
		ev("wf-tester", "step.paused", "", `{"step":"test"}`, "step 7 of the checklist"),
		assign("", "test", "wf-tester", ""),
		done("wf-tester", "", "test", "", "3/1/0"),
	}

	for _, e := range rawEvents {
		if _, err := log.Append(e, nil); err != nil {
			t.Fatalf("Append(%s): %v", e.Type, err)
		}
		now = now.Add(fixtureMinute)
	}
	events, _, err := log.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 63 {
		t.Fatalf("fixture event count = %d, want 63", len(events))
	}
	return dir, events
}
