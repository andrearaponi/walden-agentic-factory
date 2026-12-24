package ordercheck

import (
	"fmt"
	"slices"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// sweep runs every order of each scene, one scene after the other, and returns
// what the orders reached.
func sweep(t *testing.T, scenes []scene) counts {
	t.Helper()
	var total counts
	for _, s := range scenes {
		ok := t.Run(s.name, func(t *testing.T) {
			reached, difference := explore(t, s)
			total.add(reached)
			t.Logf("%d orders", reached.runs)
			if difference != "" {
				t.Error(difference)
			}
		})
		// A part stops at its first difference.
		if !ok {
			break
		}
	}
	t.Logf("%+v, at most %d rounds at once", total, peakRounds())
	return total
}

// oneStart is a start and two closes, with the round opened once.
func oneStart(choice, previous round.Choice) []scene {
	var scenes []scene
	for _, start := range []actorPlan{
		{name: "team start", kind: teamStart, choice: choice},
		{name: "service start", kind: serviceStart, choice: choice},
	} {
		scenes = append(scenes, scene{
			name:     fmt.Sprintf("%s, %s after %s", start.name, short(choice), short(previous)),
			previous: &previous,
			actors: []actorPlan{
				start,
				{name: "close", kind: steppedClose},
				{name: "second close", kind: wholeClose},
				{name: "opening", kind: opening},
			},
		})
	}
	return scenes
}

func short(c round.Choice) string {
	if !c.On {
		return "off"
	}
	return c.Capture
}

// Pairs are the choices of the team start and of the service start. A part with
// two starts is divided by them among packages: no state of one scene is reached
// in another, so the packages run the orders that one package would run.
type Pairs int

const (
	Wider    Pairs = iota // the team at metadata, the service at full
	Narrower              // the team at full, the service at metadata
	Equal                 // both at full
)

var pairChoices = [...][2]round.Choice{Wider: {metadata, full}, Narrower: {full, metadata}, Equal: {full, full}}

// twoStarts is a team start and a service start in a round that had off, full
// or no choice, each with the other actors.
func twoStarts(pairs []Pairs, others ...actorPlan) []scene {
	var scenes []scene
	previous := []struct {
		name   string
		choice *round.Choice
	}{{"off", &off}, {"full", &full}, {"no choice", nil}}
	for _, before := range previous {
		for _, p := range pairs {
			pair := pairChoices[p]
			for _, ends := range []bool{true, false} {
				after := "the worker lives"
				if ends {
					after = "the worker ends"
				}
				scenes = append(scenes, scene{
					name:     fmt.Sprintf("team %s and service %s after %s, %s", short(pair[0]), short(pair[1]), before.name, after),
					previous: before.choice,
					actors: append([]actorPlan{
						{name: "team start", kind: teamStart, choice: pair[0], workerEnds: ends},
						{name: "service start", kind: serviceStart, choice: pair[1]},
					}, others...),
				})
			}
		}
	}
	return scenes
}

// OrderWidens, OrderNarrows and OrderSame are a start and two closes, one for
// each pair of choices.
func OrderWidens(t *testing.T) {
	t.Helper()
	reached := sweep(t, oneStart(full, off))
	if reached.widened == 0 || reached.closeOvertook == 0 {
		t.Errorf("no order widens, or none is overtaken: %+v", reached)
	}
}

func OrderNarrows(t *testing.T) {
	t.Helper()
	reached := sweep(t, oneStart(metadata, full))
	if reached.closeOvertook == 0 {
		t.Errorf("no order is overtaken: %+v", reached)
	}
}

func OrderSame(t *testing.T) {
	t.Helper()
	reached := sweep(t, oneStart(full, full))
	if reached.closeOvertook == 0 {
		t.Errorf("no order is overtaken: %+v", reached)
	}
}

// threeStarts is a start with the confirmed choice, after one that died and
// one that failed.
func threeStarts(others ...actorPlan) scene {
	return scene{
		name:     "full after a start that died and one that failed",
		previous: &full,
		actors: append([]actorPlan{
			{name: "first start", kind: serviceStart, choice: metadata},
			{name: "second start", kind: serviceStart, choice: metadata, after: true},
			{name: "third start", kind: teamStart, choice: full, after: true},
		}, others...),
	}
}

// OrderEvent is two starts with the event. The pairs with equal choices come
// with the three starts, which run first. A start begins again only beside one
// with its own choice, so that is asked where the pairs are equal.
func OrderEvent(t *testing.T, pairs ...Pairs) {
	t.Helper()
	happens := actorPlan{name: "event", kind: event}
	var scenes []scene
	if slices.Contains(pairs, Equal) {
		scenes = append(scenes, threeStarts(happens))
	}
	reached := sweep(t, append(scenes, twoStarts(pairs, happens)...))
	if reached.widened == 0 || reached.overtaken == 0 {
		t.Errorf("no order widens, or none is overtaken: %+v", reached)
	}
	if slices.Contains(pairs, Equal) && reached.beganAgain == 0 {
		t.Errorf("no start begins again: %+v", reached)
	}
}

// OrderPair is two starts and a close.
func OrderPair(t *testing.T, pairs ...Pairs) {
	t.Helper()
	reached := sweep(t, twoStarts(pairs,
		actorPlan{name: "close", kind: wholeClose},
		actorPlan{name: "opening", kind: opening},
	))
	if reached.widened == 0 || reached.closeOvertook == 0 {
		t.Errorf("no order widens, or none is overtaken: %+v", reached)
	}
	if slices.Contains(pairs, Equal) && reached.beganAgain == 0 {
		t.Errorf("no start begins again: %+v", reached)
	}
}
