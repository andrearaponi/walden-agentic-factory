package herdr_test

import (
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

func TestProgressShortCause(t *testing.T) {
	for _, c := range []struct {
		condition herdr.Condition
		want      string
	}{
		{herdr.Condition{State: herdr.Kept, Keep: true}, "keep is set on its terminal"},
		{herdr.Condition{State: herdr.Lost}, "its program was lost"},
		{herdr.Condition{State: herdr.Replaced}, "the program in its terminal is not the one that was registered"},
		{herdr.Condition{State: herdr.Unverified}, "its terminal could not be verified"},
		{herdr.Condition{State: herdr.Ended, Finished: true, Keep: true}, "its program has ended and the record is kept"},
	} {
		if got := herdr.ShortCause(c.condition); got != c.want {
			t.Errorf("%+v: %q, want %q", c.condition, got, c.want)
		}
	}

	const name, address = "NAME-OF-WORKER", "ADDRESS-OF-TERMINAL"
	explained := 0
	// Every state, the ones without a cause and one that does not exist yet
	// included.
	for state := herdr.NoState; state <= herdr.Unverified+1; state++ {
		for _, keep := range []bool{false, true} {
			for _, finished := range []bool{false, true} {
				c := herdr.Condition{State: state, Keep: keep, Finished: finished, Word: "working"}
				long, short := herdr.Cause(name, address, c), herdr.ShortCause(c)
				if (long == "") != (short == "") {
					t.Errorf("%+v: long %q, short %q", c, long, short)
				}
				if short != "" {
					explained++
				}
				if strings.Contains(short, name) || strings.Contains(short, address) {
					t.Errorf("%+v: the short form names the worker: %q", c, short)
				}
			}
		}
	}
	if explained == 0 {
		t.Fatal("no condition was explained")
	}
}
