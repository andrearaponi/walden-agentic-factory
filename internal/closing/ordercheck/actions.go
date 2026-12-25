package ordercheck

import (
	"errors"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// script runs one order of a round, move by move.
type script struct {
	t *testing.T
	*run
}

func newScript(t *testing.T, previous *round.Choice, actors ...actorPlan) *script {
	t.Helper()
	w := newWorld(t)
	s := &script{t: t, run: newRun(w, scene{name: t.Name(), previous: previous, actors: actors})}
	t.Cleanup(func() {
		s.abort()
		w.stopService()
	})
	return s
}

func (s *script) move(i int, what string) {
	s.t.Helper()
	s.take(move{i, what})
	s.check()
	if s.difference != "" {
		s.t.Fatalf("%s\n  %s", s.difference, strings.Join(s.trace, "\n  "))
	}
}

// to lets an actor go until it has come to a point.
func (s *script) to(i int, point string) {
	s.t.Helper()
	for range 20 {
		if s.actors[i].point == point && s.actors[i].started {
			return
		}
		if s.actors[i].done {
			break
		}
		s.move(i, "go")
	}
	s.t.Fatalf("%s did not come to %q: %v\n  %s", s.actors[i].name, point, s.actors[i].refused, strings.Join(s.trace, "\n  "))
}

// finish lets an actor go until it has ended.
func (s *script) finish(i int) {
	s.t.Helper()
	for range 20 {
		if s.actors[i].done {
			return
		}
		s.move(i, "go")
	}
	s.t.Fatalf("%s did not end, it is at %q", s.actors[i].name, s.actors[i].point)
}

// fail lets a start that is ready fail, and end.
func (s *script) fail(i int) {
	s.t.Helper()
	s.to(i, pointReady)
	s.move(i, "fail")
	s.finish(i)
}

func (s *script) succeeds(i int) {
	s.t.Helper()
	s.finish(i)
	if a := s.actors[i]; !a.succeeded {
		s.t.Fatalf("%s did not succeed: %v, %v", a.name, a.refused, a.end)
	}
}

// sendable names the capture modes that an export may send with now.
func (s *script) sendable() string {
	var names []string
	for i, sends := range s.maySend() {
		if sends {
			names = append(names, probes[i].Capture)
		}
	}
	return strings.Join(names, " ")
}

func (s *script) sends(want string) {
	s.t.Helper()
	if got := s.sendable(); got != want {
		s.t.Fatalf("an export may send %q, want %q\n  %s", got, want, strings.Join(s.trace, "\n  "))
	}
}

const (
	sendsNone     = ""
	sendsMetadata = "metadata"
	sendsBoth     = "metadata full"
)

// Each action of a start after a look uses what is there when it acts, or it
// does not act. Each row puts another command between the look and the action,
// and its control is the same order without that command.
// Actions runs the rows of "One order for each action" that run in process.
func Actions(t *testing.T) {
	t.Helper()
	// The team start has full, and its worker ends before it records its
	// success. The later start has metadata.
	team := actorPlan{name: "team start", kind: teamStart, choice: full, workerEnds: true}
	later := actorPlan{name: "later start", kind: serviceStart, choice: metadata}

	both := func(t *testing.T, row func(t *testing.T, other bool)) {
		t.Run("with the other command", func(t *testing.T) { row(t, true) })
		t.Run("control", func(t *testing.T) { row(t, false) })
	}

	t.Run("the first reading", func(t *testing.T) {
		// The success of the team start comes between the first reading of the
		// later start and its exclusive lock. It stays, also when the later
		// start fails.
		both(t, func(t *testing.T, other bool) {
			s := newScript(t, &off, team, later)
			s.to(0, pointReady)
			s.to(1, string(round.PointFirstReading))
			if other {
				s.succeeds(0)
			}
			s.to(1, pointReady)
			if other {
				s.sends(sendsMetadata)
				s.fail(1)
				s.sends(sendsBoth)
			} else {
				s.sends(sendsNone)
				s.fail(1)
				s.sends(sendsNone)
			}
		})
	})

	t.Run("the comparison", func(t *testing.T) {
		first := actorPlan{name: "team start", kind: teamStart, choice: metadata}
		second := actorPlan{name: "service start", kind: serviceStart, choice: full}
		t.Run("a worker that ends after it", func(t *testing.T) {
			ends := actorPlan{name: "team start", kind: teamStart, choice: metadata, workerEnds: true}
			both(t, func(t *testing.T, live bool) {
				s := newScript(t, &metadata, ends, second)
				s.to(0, pointReleased)
				if !live {
					s.to(0, pointReady)
				}
				s.finish(1)
				refused := s.actors[1].refused
				if live {
					if refused == nil || !strings.Contains(refused.Error(), "worker") {
						t.Fatalf("the start beside a live worker: %v", refused)
					}
				} else if refused != nil {
					t.Fatalf("the start after the worker ended: %v", refused)
				}
			})
		})
		t.Run("another start that tries to launch", func(t *testing.T) {
			both(t, func(t *testing.T, other bool) {
				s := newScript(t, &off, first, second)
				s.to(0, string(round.PointRefusals))
				if other {
					// It does not begin before the lock is free.
					s.to(1, pointWaiting)
					s.to(0, pointReleased)
					s.finish(1)
					if refused := s.actors[1].refused; refused == nil || !strings.Contains(refused.Error(), "active choice") {
						t.Fatalf("the second start: %v", refused)
					}
					if s.w.service >= 0 {
						t.Fatal("the second start made a service")
					}
				}
				s.succeeds(0)
				s.sends(sendsMetadata)
			})
		})
	})

	t.Run("a late success", func(t *testing.T) {
		// The team start records its success after check 4 of the later start,
		// before its file is taken. The later start stores over that success,
		// and when it fails the success is there again.
		both(t, func(t *testing.T, other bool) {
			s := newScript(t, &off, team, later)
			s.to(0, pointReady)
			s.to(1, string(round.PointRefusals))
			if other {
				s.succeeds(0)
				s.sends(sendsBoth)
			}
			s.to(1, string(round.PointStored))
			s.fail(1)
			if other {
				s.sends(sendsBoth)
				return
			}
			s.sends(sendsNone)
			s.finish(0)
			if !isOvertaken(s.actors[0].end) {
				t.Fatalf("the team start whose file was taken: %v", s.actors[0].end)
			}
		})
	})

	t.Run("the store and the content", func(t *testing.T) {
		// A start at metadata dies after its store, one at full stores and is
		// ready, and then comes the event: what stood before counts.
		dies := actorPlan{name: "first start", kind: serviceStart, choice: metadata}
		ready := actorPlan{name: "second start", kind: serviceStart, choice: full}
		for name, previous := range map[string]*round.Choice{"full confirmed before": &full, "none confirmed before": nil} {
			t.Run(name, func(t *testing.T) {
				both(t, func(t *testing.T, other bool) {
					s := newScript(t, previous, dies, ready, actorPlan{name: "event", kind: event})
					s.to(0, string(round.PointStored))
					s.move(0, "die")
					s.succeeds(1)
					s.sends(sendsBoth)
					if other {
						s.finish(2)
						s.sends(sendsMetadata)
					}
				})
			})
		}
	})

	t.Run("the success", func(t *testing.T) {
		// Another command comes between the look of a start at the markers and
		// the rename of its success: the start is overtaken and says so.
		start := actorPlan{name: "service start", kind: serviceStart, choice: full}
		overtaken := func(t *testing.T, s *script, i int, cause string, notActive bool) {
			t.Helper()
			s.finish(i)
			end := s.actors[i].end
			if !isOvertaken(end) || !strings.Contains(end.Error(), cause) {
				t.Fatalf("the success: %v, want %q", end, cause)
			}
			if got := strings.Contains(end.Error(), "not the active one"); got != notActive {
				t.Fatalf("the message %q, not the active one: want %v", end, notActive)
			}
			if s.actors[i].kind == serviceStart && s.w.service == i {
				t.Fatal("the service of the start is left")
			}
		}
		plain := func(t *testing.T, previous *round.Choice) *script {
			s := newScript(t, previous, start,
				actorPlan{name: "close", kind: steppedClose},
				actorPlan{name: "second close", kind: wholeClose},
				actorPlan{name: "event", kind: event})
			s.to(0, string(round.PointMarkers))
			return s
		}
		t.Run("a whole close", func(t *testing.T) {
			both(t, func(t *testing.T, other bool) {
				s := plain(t, &off)
				if !other {
					s.succeeds(0)
					s.sends(sendsBoth)
					return
				}
				s.finish(2)
				overtaken(t, s, 0, "a close began while it ran", true)
				s.sends(sendsNone)
			})
		})
		t.Run("a whole close with the same choice before", func(t *testing.T) {
			s := plain(t, &full)
			s.finish(2)
			overtaken(t, s, 0, "a close began while it ran", false)
			s.sends(sendsBoth)
		})
		t.Run("a close that is cut off", func(t *testing.T) {
			s := plain(t, &off)
			s.to(1, string(round.PointCloseFiles))
			s.move(1, "die")
			overtaken(t, s, 0, "a close began while it ran", true)
			s.sends(sendsNone)
		})
		t.Run("the event before the look", func(t *testing.T) {
			s := newScript(t, &off, start, actorPlan{name: "event", kind: event})
			s.to(0, pointReady)
			s.finish(1)
			overtaken(t, s, 0, "its event log has round.closed", true)
			s.sends(sendsNone)
		})
		t.Run("a later start", func(t *testing.T) {
			both(t, func(t *testing.T, other bool) {
				s := newScript(t, &off, team, later)
				s.to(0, pointReady)
				if !other {
					s.succeeds(0)
					s.sends(sendsBoth)
					return
				}
				s.to(1, pointReady)
				overtaken(t, s, 0, "a later start took its place", true)
				s.succeeds(1)
				s.sends(sendsMetadata)
			})
		})
	})
}

func isOvertaken(err error) bool {
	var overtaken *round.Overtaken
	return errors.As(err, &overtaken)
}
