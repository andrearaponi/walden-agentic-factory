package view

import (
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

// poison holds every line and phrase of R10.AC3 that a reader of 0.3.1 could
// take for a line or a mark of its own.
var poison = strings.Join([]string{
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

// round is the fixture round: the events as their callers give them. In the
// plain fixture round every carried text that holds a line or a phrase of
// R10.AC3 is "plain text", and every worktree path is the same.
func round(plain bool) []board.Event {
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
	added := func(item, title, kind, feature string, worktrees ...string) board.Event {
		data := `{"title":` + title + `,"kind":"` + kind + `","source":"design §7","worktrees":[` + strings.Join(worktrees, ",") + `]`
		if feature != "" {
			data += `,"feature":"` + feature + `"`
		}
		return event("wf-orchestrator", "item.added", item, data+"}")
	}
	assign := func(item, step, to, extra string, text ...string) board.Event {
		return event("wf-orchestrator", "item.assigned", item, `{"to":"`+to+`","step":"`+step+`"`+extra+`}`, text...)
	}
	done := func(actor, item, step, extra string, text ...string) board.Event {
		return event(actor, "step.done", item, `{"step":"`+step+`"`+extra+`}`, text...)
	}
	review := func(item, data string, text ...string) board.Event {
		return event("wf-reviewer", "review.round", item, data, text...)
	}
	finding := func(severity, owner, title, place, detail string) string {
		out := `{"severity":"` + severity + `","owner":"` + owner + `","title":"` + title + `","place":"` + place + `"`
		if detail != "" {
			out += `,"detail":"` + detail + `"`
		}
		return out + "}"
	}
	at := func(sha string) string { return "," + commit(sha) }

	events := []board.Event{
		// seq 2 to 6, after the log.opened of seq 1
		added("A", `"The event log"`, "feature", "event-log",
			worktree("walden-factory", "event-log"), worktree("walden", "event-log")),
		added("B", `"The commands"`, "feature", "factory-commands", worktree("walden-factory", "factory-commands")),
		added("C", `"The page"`, "revision", "board-page", worktree("walden-factory", "board-page")),
		added("R", `"The release"`, "maintenance", "", worktree("walden-factory", "release-ready")),
		added("E", quoted(poison), "maintenance", "", worktree("walden-factory", "go-build")),

		// A: from its design to its merge
		assign("A", "design", "wf-spec", "", carried(poison)),                // 7
		done("wf-spec", "A", "design", at(sha1), "The design is written."),   // 8
		event("wf-spec", "note", "A", `{"section":"spec"}`, carried(poison)), // 9
		assign("A", "round0", "wf-reviewer", `,"on":"design"`+at(sha1)),      // 10
		event("wf-reviewer", "step.blocked", "A", `{"step":"round0","reason":`+quoted(poison)+`}`, // 11
			"The reviewer waits for the spec writer."),
		review("A", `{"round":0,"on":"design"`+at(sha1)+`,"findings":[`+
			finding("major", "wf-spec", "No lock", "design.md:10", "Two writers can meet.")+`]}`, carried(poison)), // 12
		assign("A", "fixes", "wf-spec", ""),                                                 // 13
		done("wf-spec", "A", "fixes", at(sha2), "The lock is in the design."),               // 14
		assign("A", "round0", "wf-reviewer", `,"on":"design"`+at(sha2)),                     // 15
		review("A", `{"round":0,"on":"design"`+at(sha2)+`,"findings":[],"closes":["0.1"]}`), // 16
		withRef(event("assistant", "approval", "A",
			`{"feature":"event-log","phase":"design","walden":"approved"`+at(sha2)+`}`, "Approved."), 16), // 17
		assign("A", "implementation", "wf-implementer", ""),                                                    // 18
		done("wf-implementer", "A", "implementation", at(sha1), "The code is written."),                        // 19
		event("wf-implementer", "lock.run", "A", `{"resource":"wf-suite","waited_ms":1,"held_ms":2,"exit":0}`), // 20
		assign("A", "review", "wf-reviewer", `,"on":"code"`+at(sha1)),                                          // 21
		review("A", `{"round":1,"on":"code"`+at(sha1)+`,"findings":[`+
			finding("minor", "wf-implementer", "A name", "log.go:3", "")+`]}`), // 22
		assign("A", "fixes", "wf-implementer", ""),                   // 23
		done("wf-implementer", "A", "fixes", at(sha2), "Renamed."),   // 24
		assign("A", "delta", "wf-reviewer", `,"on":"code"`+at(sha2)), // 25
		review("A", `{"round":2,"delta":true,"on":"code"`+at(sha2)+`,"findings":[`+
			finding("minor", "wf-implementer", "A comment", "log.go:9", "")+`],"closes":["1.1"]}`), // 26
		assign("A", "fixes", "wf-implementer", ""),                                                     // 27
		done("wf-implementer", "A", "fixes", at(sha3)),                                                 // 28
		assign("A", "delta", "wf-reviewer", `,"on":"code"`+at(sha3)),                                   // 29
		review("A", `{"round":3,"delta":true,"on":"code"`+at(sha3)+`,"findings":[],"closes":["2.1"]}`), // 30

		// B: a major, then blocked and paused in its fixes
		assign("B", "round0", "wf-reviewer", `,"on":"design"`+at(sha1)), // 31
		review("B", `{"round":0,"on":"design"`+at(sha1)+`,"findings":[`+
			finding("major", "wf-spec", "No actor", "design.md:4", "")+`,`+
			finding("minor", "wf-spec", "A word", "design.md:5", "")+`,`+
			finding("nit", "wf-spec", "A comma", "design.md:6", "")+`]}`), // 32
		assign("B", "fixes", "wf-spec", ""),                                                              // 33
		event("wf-spec", "finding.closed", "B", `{"finding":"0.2"`+at(sha2)+`}`),                         // 34
		event("wf-orchestrator", "finding.left", "B", `{"finding":"0.3","reason":"accepted"}`),           // 35
		event("wf-spec", "step.blocked", "B", `{"step":"fixes","reason":`+quoted("factory\npaused")+`}`), // 36
		event("wf-spec", "step.paused", "B", `{"step":"fixes"}`, "Next: the actor of B."),                // 37

		// questions and decisions
		event("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,`+
			`"question":"May the log be rotated?","options":["yes","no"],"recommended":"no","reason":"one file is enough"}`), // 38
		event("wf-orchestrator", "question.asked", "B", `{"audience":"assistant","blocking":false,"question":`+
			quoted(poison)+`,"default":"keep it","risk":"low","waiting":"the design of B"}`), // 39
		event("wf-orchestrator", "question.asked", "A", `{"audience":"operator","blocking":true,`+
			`"question":"Merge A now?","options":["yes","later"],"recommended":"yes"}`), // 40
		event("assistant", "question.answered", "", `{"number":3,"answer":"yes","by":"operator"}`, "The operator said so."), // 41
		event("wf-orchestrator", "question.asked", "", `{"audience":"operator","blocking":true,"question":"A second reviewer?",`+
			`"options":["one more of them","the same one twice"],"recommended":"a single reading","reason":"both would see one diff",`+
			`"default":"none until Monday","risk":"a blind spot","waiting":"the report of the round"}`), // 42
		event("assistant", "question.answered", "", `{"number":4,"answer":`+quoted(poison)+`,"by":"operator","changed":true}`), // 43
		event("assistant", "decision", "C", `{"decision":"The page waits for stage 2.","by":"operator"}`),                      // 44
		withRef(event("wf-orchestrator", "item.dropped", "C", ""), 44),                                                         // 45
		event("assistant", "decision", "", `{"decision":`+quoted("question 4 is settled\n"+poison)+`,"by":"assistant"}`),       // 46
		event("assistant", "decision", "", `{"decision":`+quoted("keep it (as\nrecommended)")+`,"by":"assistant"}`),            // 47
		event("wf-orchestrator", "note", "", "", carried(poison)),                                                              // 48

		// the merge of A, the hold, the signals
		event("wf-orchestrator", "merge.requested", "A", `{"repo":"walden-factory","branch":"event-log","commit":"`+sha3+
			`","against":"`+sha1+`","tree":"`+tree+`"}`), // 49
		event("assistant", "merge.done", "A", `{"repo":"walden-factory","commit":"`+sha2+`","tree":"`+tree+`","as_predicted":true}`), // 50
		event("assistant", "round.hold", "", "", "The weekly limit."),                                                                // 51
		event("assistant", "round.resume", "", ""),                                                                                   // 52
		event("wf-implementer", "signal", "", `{"fact":`+quoted(poison)+`,"source":`+quoted("board\n· log")+`}`),                     // 53
		event("wf-reviewer", "signal", "", `{"fact":`+quoted("a fact · "+poison)+`,"source":`+quoted(poison)+`}`),                    // 54

		// the other items
		assign("E", "implementation", "wf-implementer", ""),                   // 55
		done("wf-implementer", "E", "implementation", at(sha1), "It builds."), // 56
		assign("R", "implementation", "wf-implementer2", ""),                  // 57

		// the round steps
		assign("", "integration", "wf-reviewer", at(sha2)), // 58
		review("", `{"round":1,"on":"code"`+at(sha2)+`,"findings":[`+
			finding("minor", "wf-implementer", "A stale word", "README.md:1", "It names the old file.")+`]}`), // 59
		assign("", "test", "wf-tester", ""),                                                 // 60
		event("wf-tester", "step.paused", "", `{"step":"test"}`, "step 7 of the checklist"), // 61
		assign("", "test", "wf-tester", ""),                                                 // 62
		done("wf-tester", "", "test", "", "3/1/0"),                                          // 63
	}
	return events
}

func withRef(e board.Event, ref int64) board.Event {
	e.Ref = &ref
	return e
}

// fixtureRound writes the fixture round, or the plain one, in a new factory
// folder.
func fixtureRound(t *testing.T, plain bool) *factory {
	t.Helper()
	f := newFactory(t)
	f.follow = (&Views{Dir: f.dir, Zone: zone(t, "Europe/Rome"), Stderr: &f.stderr}).FollowUp
	for _, e := range round(plain) {
		f.append(e)
	}
	return f
}
