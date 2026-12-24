package agents

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
)

// terminal is the record of a registered member as the Core of the fixture
// keeps it.
func (f *coreFixture) terminal(t *testing.T, name string) herdr.Terminal {
	t.Helper()
	address := registered(t, f.dir).Members[name].Address
	s, err := f.core.Open(context.Background(), herdr.OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	record, err := s.Get(context.Background(), address)
	if err != nil {
		t.Fatal(err)
	}
	return record
}

// methods lists every request that Core received, the refused ones included.
func (f *coreFixture) methods() []string {
	var methods []string
	for _, q := range f.core.Calls() {
		if q.Method != "hello" {
			methods = append(methods, q.Method)
		}
	}
	return methods
}

func (f *coreFixture) started(t *testing.T) {
	t.Helper()
	if err := Up(context.Background(), f.o, false); err != nil {
		t.Fatalf("up: %v %s", err, f.errOut.String())
	}
}

func TestObserversEndedKeptStart(t *testing.T) {
	ctx := context.Background()
	for _, keep := range []bool{true, false} {
		for _, command := range []string{"add", "up"} {
			f := coreTeam(t, piSpec)
			f.started(t)
			record := f.terminal(t, "wf-spec")
			record.State, record.Status, record.Keep, record.FinishedMS = "finished", "", keep, record.CreatedMS+1
			f.core.Set(record)
			before := f.disk(t)
			f.core.ResetCalls()
			var err error
			if command == "add" {
				err = Add(ctx, f.o, "wf-spec", "", false)
			} else {
				err = Up(ctx, f.o, false)
			}
			if !keep {
				// The control: an ended record that nothing keeps is replaced.
				if err != nil || !slices.Contains(f.methods(), "terminal.run") {
					t.Fatalf("%s without keep: %v %v", command, err, f.methods())
				}
				continue
			}
			want := "wf-spec: cannot verify terminal " + record.Address
			if err == nil || !strings.HasPrefix(err.Error(), want) {
				t.Fatalf("%s on a kept record: %v, want %q", command, err, want)
			}
			for _, method := range f.methods() {
				if method != "terminal.list" {
					t.Fatalf("%s sent %s", command, method)
				}
			}
			if after := f.disk(t); after != before {
				t.Fatalf("%s changed the round", command)
			}
		}
	}
}
