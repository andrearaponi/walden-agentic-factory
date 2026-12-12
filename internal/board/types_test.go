package board

import (
	"strings"
	"testing"
)

func TestEventLog_R4_AC1_UnknownType(t *testing.T) {
	err := prepare(in("item.renamed", "A", `{}`))
	refused(t, err, "type")
	if !strings.Contains(err.Error(), "item.renamed") {
		t.Fatalf("error %q does not name the type", err)
	}
}

func TestEventLog_R4_AC2_MissingRequiredField(t *testing.T) {
	refused(t, prepare(in("item.assigned", "A", `{"step":"design"}`)), "data.to")
	refused(t, prepare(in("item.assigned", "A", `{"to":"","step":"design"}`)), "data.to")
	refused(t, prepare(in("question.asked", "", `{"audience":"operator","question":"q"}`)), "data.blocking")
	refused(t, prepare(in("review.round", "A", `{"round":0,"on":"design","commits":{"r":"0123abc"}}`)), "data.findings")
	refused(t, prepare(in("review.round", "A",
		`{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{"severity":"nit","owner":"wf-spec","title":"t"}]}`)),
		"data.findings[0].place")
	refused(t, prepare(in("item.added", "A",
		`{"title":"t","kind":"feature","source":"s","worktrees":[{"repo":"r","path":"p","branch":"b"}]}`)),
		"data.worktrees[0].base")
	refused(t, prepare(in("signal", "", "")), "data.fact")
}

func TestEventLog_R4_AC3_UnlistedField(t *testing.T) {
	refused(t, prepare(in("step.done", "A", `{"step":"design","summary":"s"}`)), "data.summary")
	refused(t, prepare(in("round.hold", "", `{"reason":"r"}`)), "data.reason")
	refused(t, prepare(in("review.round", "A",
		`{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{"severity":"nit","owner":"wf-spec","place":"p","title":"t","line":3}]}`)),
		"data.findings[0].line")
	refused(t, prepare(in("item.added", "A",
		`{"title":"t","kind":"feature","source":"s","worktrees":[{"repo":"r","path":"p","branch":"b","base":"m","head":"h"}]}`)),
		"data.worktrees[0].head")
}

func TestEventLog_R4_AC4_ValueOutsideTheTable(t *testing.T) {
	round := func(fields string) Event {
		return in("review.round", "A", `{`+fields+`}`)
	}
	finding := func(fields string) Event {
		return round(`"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{` + fields + `}]`)
	}
	added := func(kind, worktrees string) Event {
		return in("item.added", "A", `{"title":"t","source":"s","kind":`+kind+`,"worktrees":`+worktrees+`}`)
	}
	const oneWorktree = `[{"repo":"r","path":"p","branch":"b","base":"m"}]`
	const sha40 = "0123456789012345678901234567890123456789"

	cases := []struct {
		name  string
		event Event
		field string
	}{
		{"step", in("item.assigned", "A", `{"to":"wf-spec","step":"coding"}`), "data.step"},
		{"severity", finding(`"severity":"critical","owner":"wf-spec","place":"p","title":"t"`), "data.findings[0].severity"},
		{"owner", finding(`"severity":"nit","owner":"the spec","place":"p","title":"t"`), "data.findings[0].owner"},
		{"finding is no object", round(`"round":0,"on":"design","commits":{"r":"0123abc"},"findings":["x"]`), "data.findings[0]"},
		{"commits value", in("step.paused", "A", `{"step":"design","commits":{"walden-factory":"xyz"}}`), "data.commits"},
		{"commits not a map", in("step.paused", "A", `{"step":"design","commits":"xyz"}`), "data.commits"},
		{"commits empty", in("step.done", "A", `{"step":"design","commits":{}}`), "data.commits"},
		{"commits short", in("step.done", "A", `{"step":"design","commits":{"r":"012345"}}`), "data.commits"},
		{"commits upper case", in("step.done", "A", `{"step":"design","commits":{"r":"0123ABC"}}`), "data.commits"},
		{"commit hash", in("merge.requested", "A", `{"repo":"r","branch":"b","commit":"nope","against":"0123abc"}`), "data.commit"},
		{"tree", in("merge.done", "A", `{"repo":"r","commit":"0123abc","tree":"0123abc","as_predicted":true}`), "data.tree"},
		{"head", in("delivery.pushed", "", `{"head":"`+sha40+`a"}`), "data.head"},
		{"kind", added(`"task"`, oneWorktree), "data.kind"},
		{"no worktree", added(`"feature"`, `[]`), "data.worktrees"},
		{"worktree string", added(`"feature"`, `[{"repo":"r","path":7,"branch":"b","base":"m"}]`), "data.worktrees[0].path"},
		{"on", round(`"round":0,"on":"docs","commits":{"r":"0123abc"},"findings":[]`), "data.on"},
		{"round below 0", round(`"round":-1,"on":"design","commits":{"r":"0123abc"},"findings":[]`), "data.round"},
		{"round fraction", round(`"round":1.0,"on":"design","commits":{"r":"0123abc"},"findings":[]`), "data.round"},
		{"delta", round(`"round":1,"delta":"yes","on":"code","commits":{"r":"0123abc"},"findings":[]`), "data.delta"},
		{"closes", round(`"round":1,"on":"code","commits":{"r":"0123abc"},"findings":[],"closes":[1]`), "data.closes"},
		{"phase", in("approval", "A", `{"feature":"f","phase":"code","commits":{"r":"0123abc"},"walden":"ok"}`), "data.phase"},
		{"audience", in("question.asked", "", `{"audience":"team","blocking":true,"question":"q"}`), "data.audience"},
		{"blocking", in("question.asked", "", `{"audience":"operator","blocking":1,"question":"q"}`), "data.blocking"},
		{"options", in("question.asked", "", `{"audience":"operator","blocking":true,"question":"q","options":"a or b"}`), "data.options"},
		{"by", in("decision", "", `{"decision":"d","by":"wf-spec"}`), "data.by"},
		{"section", in("note", "", `{"section":"review notes"}`), "data.section"},
		{"to", in("item.assigned", "A", `{"to":"-spec","step":"design"}`), "data.to"},
		{"name", in("agent.stopped", "", `{"name":"`+strings.Repeat("a", 65)+`"}`), "data.name"},
		{"waited", in("lock.run", "", `{"resource":"r","waited_ms":-1,"held_ms":0,"exit":0}`), "data.waited_ms"},
		{"exit", in("lock.run", "", `{"resource":"r","waited_ms":0,"held_ms":0,"exit":"0"}`), "data.exit"},
		{"string", in("signal", "", `{"fact":7,"source":"s"}`), "data.fact"},
		{"required string empty", in("signal", "", `{"fact":"","source":"s"}`), "data.fact"},
		{"data is no object", in("note", "", `["a"]`), "data"},
		{"data null", in("note", "", `null`), "data"},
		{"data twice a key", in("signal", "", `{"fact":"a","fact":"b","source":"s"}`), "data"},
		{"data with more after it", in("note", "", `{} {}`), "data"},
		{"item id", in("note", "a b", `{}`), "item"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { refused(t, prepare(c.event), c.field) })
	}

	// The edges that the table allows.
	for name, e := range map[string]Event{
		"negative exit":         in("lock.run", "", `{"resource":"r","waited_ms":0,"held_ms":0,"exit":-9}`),
		"40 digit commit":       in("delivery.pushed", "", `{"head":"`+sha40+`"}`),
		"optional string empty": in("delivery.ci", "", `{"head":"0123abc","outcome":""}`),
		"64 character name":     in("agent.stopped", "", `{"name":"`+strings.Repeat("a", 64)+`"}`),
		"no findings":           round(`"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[]`),
	} {
		t.Run(name, func(t *testing.T) { accepted(t, prepare(e)) })
	}
}

func TestEventLog_R4_AC6_SizeLimits(t *testing.T) {
	note := in("note", "", "")
	note.Text = strings.Repeat("a", 65536)
	accepted(t, prepare(note))

	note.Text = strings.Repeat("a", 65537)
	err := prepare(note)
	refused(t, err, "text")
	if !strings.Contains(err.Error(), "65536") {
		t.Fatalf("error %q does not give the limit", err)
	}

	// {"fact":"…","source":"s"} takes 24 bytes besides the fact.
	signal := func(n int) Event {
		return in("signal", "", `{"fact":"`+strings.Repeat("a", n)+`","source":"s"}`)
	}
	accepted(t, prepare(signal(65536-24)))
	err = prepare(signal(65536 - 23))
	refused(t, err, "data")
	if !strings.Contains(err.Error(), "65536") {
		t.Fatalf("error %q does not give the limit", err)
	}
	// "<" takes six bytes in the line.
	refused(t, prepare(in("signal", "", `{"fact":"`+strings.Repeat("<", 11000)+`","source":"s"}`)), "data")
}

func TestEventLog_R4_AC7_UTF8AndActor(t *testing.T) {
	note := in("note", "", "")
	note.Text = "a\xffb"
	refused(t, prepare(note), "text")

	refused(t, prepare(in("signal", "", "{\"fact\":\"a\xff\",\"source\":\"s\"}")), "data")

	for _, actor := range []string{"wf spec", "", "-spec"} {
		note = in("note", "", "")
		note.Actor = actor
		refused(t, prepare(note), "actor")
	}
	for _, actor := range []string{"wf-spec", "assistant", "operator", "factory"} {
		note = in("note", "", "")
		note.Actor = actor
		accepted(t, prepare(note))
	}
}

func TestEventLog_R4_AC8_ValuesTheBinarySets(t *testing.T) {
	refused(t, prepare(in("question.asked", "", `{"audience":"operator","blocking":true,"question":"q","number":3}`)), "data.number")
	refused(t, prepare(in("review.round", "A",
		`{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[],"counts":{"blocker":0,"major":0,"minor":0,"nit":0}}`)),
		"data.counts")
	refused(t, prepare(in("review.round", "A",
		`{"round":0,"on":"design","commits":{"r":"0123abc"},"findings":[{"id":"0.1","severity":"nit","owner":"wf-spec","place":"p","title":"t"}]}`)),
		"data.findings[0].id")

	e := in("note", "", "")
	e.Seq = 4
	refused(t, prepare(e), "seq")
	e = in("note", "", "")
	e.At = "2026-12-07T08:03:41.207Z"
	refused(t, prepare(e), "at")
}

func TestEventLog_R4_AC9_TypesOnlyTheBinaryWrites(t *testing.T) {
	refused(t, prepare(in("log.repaired", "", `{"removed_bytes":30}`)), "type")
	refused(t, prepare(in("log.opened", "", `{"format":1,"round":"wf-test","version":"0.4.0"}`)), "type")
}

func TestEventLog_R4_AC10_RoundStepsHaveNoItem(t *testing.T) {
	refused(t, prepare(in("item.assigned", "A", `{"to":"wf-tester","step":"test"}`)), "item")
	refused(t, prepare(in("item.assigned", "", `{"to":"wf-spec","step":"design"}`)), "item")
	accepted(t, prepare(in("item.assigned", "", `{"to":"wf-tester","step":"test"}`)))
	for _, typ := range []string{"step.done", "step.blocked", "step.paused"} {
		extra := ""
		if typ == "step.blocked" {
			extra = `,"reason":"r"`
		}
		refused(t, prepare(in(typ, "A", `{"step":"integration"`+extra+`}`)), "item")
		refused(t, prepare(in(typ, "", `{"step":"implementation"`+extra+`}`)), "item")
		accepted(t, prepare(in(typ, "", `{"step":"test"`+extra+`}`)))
	}
}

func TestEventLog_R4_AC10_VerifyRoundStep(t *testing.T) {
	if !RoundStep("verify") {
		t.Fatalf("RoundStep(%q) = false, want true", "verify")
	}
	if ReviewStep("verify") {
		t.Fatalf("ReviewStep(%q) = true, want false", "verify")
	}
	same(t, RoundStepNames(), []string{"integration", "test", "verify"})

	refused(t, prepare(in("item.assigned", "A", `{"to":"wf-implementer","step":"verify"}`)), "item")
	accepted(t, prepare(in("item.assigned", "", `{"to":"wf-implementer","step":"verify"}`)))
	for _, typ := range []string{"step.done", "step.blocked", "step.paused"} {
		extra := ""
		if typ == "step.blocked" {
			extra = `,"reason":"r"`
		}
		refused(t, prepare(in(typ, "A", `{"step":"verify"`+extra+`}`)), "item")
		accepted(t, prepare(in(typ, "", `{"step":"verify"`+extra+`}`)))
	}
}
