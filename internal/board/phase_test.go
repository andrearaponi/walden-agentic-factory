package board

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// walk takes items through every row of the table of phases, checks the phase
// after each event, and returns the phases it met.
func walk(t *testing.T) map[string]bool {
	t.Helper()
	j := newJournal(t)
	met := map[string]bool{}
	step := func(item string, e Event, want string) int64 {
		t.Helper()
		seq := j.must(e)
		got := j.s.items[item].Phase
		if got != want {
			t.Fatalf("after %s %s: phase %q, want %q", e.Type, e.Data, got, want)
		}
		met[got] = true
		return seq
	}
	blocked := func(item, name string) Event {
		return in("step.blocked", item, `{"step":"`+name+`","reason":"r"}`)
	}
	paused := func(item, name string) Event { return in("step.paused", item, `{"step":"`+name+`"}`) }
	every := func(item, name, want string) {
		t.Helper()
		step(item, assigned(item, name), want)
		step(item, blocked(item, name), want)
		step(item, paused(item, name), want)
		step(item, done(item, name), want)
	}

	step("A", added("A"), "queued")
	every("A", "preparation", "preparation")
	every("A", "reproduction", "reproduction")
	every("A", "requirements", "spec")
	every("A", "design", "spec")
	every("A", "tasks", "spec")
	every("A", "spec", "spec")
	every("A", "implementation", "implementation")
	every("A", "fixes", "implementation") // no review round yet

	step("A", assigned("A", "round0"), "round 0")
	step("A", blocked("A", "round0"), "round 0")
	step("A", paused("A", "round0"), "round 0")
	round := step("A", reviewed("A", "0", "design", "[]", ""), "round 0")
	every("A", "fixes", "spec") // after a round 0
	step("A", ref(round, approval("A", "design")), "spec")
	step("A", noted("A"), "spec")

	for _, name := range []string{"review", "delta"} {
		step("A", assigned("A", name), "review")
		step("A", blocked("A", name), "review")
		step("A", paused("A", name), "review")
		step("A", reviewed("A", "1", "code", "[]", ""), "review")
	}
	every("A", "fixes", "implementation") // after a code review

	// After a merge request, a step event gives the phase of its step again.
	step("A", assigned("A", "implementation"), "implementation")
	for _, e := range []Event{blocked("A", "implementation"), paused("A", "implementation"), done("A", "implementation")} {
		step("A", mergeRequested("A"), "ready")
		step("A", e, "implementation")
	}

	step("A", mergeRequested("A"), "ready")
	step("A", mergeDone("A"), "integrated")
	step("A", bare("round.hold"), "integrated")
	step("A", bare("round.resume"), "integrated")
	step("A", in("delivery.merged", "", `{"head":"0123abc"}`), "delivered")

	step("B", added("B"), "queued")
	decision := j.must(decided())
	step("B", ref(decision, in("item.dropped", "B", "")), "dropped")
	step("B", noted("B"), "dropped")
	return met
}

func TestEventLog_R8_AC1_PhaseFollowsTheTable(t *testing.T) {
	walk(t)
}

func TestEventLog_R8_AC2_DeliveryMerged(t *testing.T) {
	j := newJournal(t)
	j.must(added("A"), added("B"), added("C"),
		assigned("A", "review"), mergeRequested("A"), mergeDone("A"),
		assigned("B", "review"),
		assigned("C", "review"), mergeRequested("C"),
		in("delivery.merged", "", `{"head":"0123abc"}`))
	for id, want := range map[string]string{"A": "delivered", "B": "review", "C": "ready"} {
		if got := j.s.items[id].Phase; got != want {
			t.Errorf("item %s: phase %q, want %q", id, got, want)
		}
	}
}

func TestEventLog_R8_AC3_PhaseWordsOfTheScripts(t *testing.T) {
	var met []string
	for word := range walk(t) {
		met = append(met, word)
	}
	sort.Strings(met)
	want := []string{"delivered", "dropped", "implementation", "integrated", "preparation", "queued", "ready",
		"reproduction", "review", "round 0", "spec"}
	same(t, met, want)

	source, err := os.ReadFile("../../scripts/status.py")
	if err != nil {
		t.Fatal(err)
	}
	// PHASES = (…) + OVER, where OVER = (…).
	tuple := func(name string) string {
		m := regexp.MustCompile(`(?ms)^` + name + ` = \((.*?)\)`).FindSubmatch(source)
		if m == nil {
			t.Fatalf("no %s in scripts/status.py", name)
		}
		return string(m[1])
	}
	if !strings.Contains(string(source), `"integrated") + OVER`) {
		t.Fatal("PHASES of scripts/status.py no longer ends with + OVER")
	}
	words := map[string]bool{}
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(tuple("PHASES")+tuple("OVER"), -1) {
		words[m[1]] = true
	}
	for _, phase := range met {
		if !words[phase] {
			t.Errorf("%q is not a phase word of scripts/status.py", phase)
		}
	}
}
