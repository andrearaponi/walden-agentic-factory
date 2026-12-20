package herdrtest

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Team pairs the synthetic programs known to a test with their durable
// bindings. The in-memory Core and the local register are independent.
type Team struct {
	Folder   *round.Folder
	Register *round.Register
	Records  map[string]herdr.Terminal
	Core     *Core
}

// RegisterTeam publishes only the listed members, or all enabled rows in
// file order when addresses is nil. The fixture never starts the programs.
func RegisterTeam(t *testing.T, dir string, addresses map[string]string) *Team {
	t.Helper()
	f, err := round.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	lk, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lk.Close()
	r, err := lk.Load("one")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.Team()
	if err != nil {
		t.Fatal(err)
	}
	team := &Team{f, r, make(map[string]herdr.Terminal), NewCore("one")}
	for i, row := range rows {
		addr := addresses[row.Name]
		if addresses == nil {
			addr = fmt.Sprintf("t%d", i+1)
		}
		if addr == "" {
			continue
		}
		l, err := r.Reserve(row.Name, row.Role, row.Kind, "/tools/"+row.Kind)
		if err != nil {
			t.Fatal(err)
		}
		l.Address, l.PID, l.Phase, l.CreatedMS, l.VerifiedMS = addr, uint32(100+i), round.Ready, 100, 110
		r.Members[row.Name] = l
		rec := herdr.Terminal{Address: addr, Name: row.Name, CWD: r.Root, Program: l.Program, PID: l.PID, CreatedMS: l.CreatedMS, State: "live", Status: "idle", Labels: map[string]string{herdr.RoundLabel: r.RoundID, herdr.LaunchLabel: l.ID}}
		team.Core.Set(rec)
		team.Records[row.Name] = rec
	}
	if addresses != nil && len(team.Records) != len(addresses) {
		t.Fatalf("team.tsv does not match %v", addresses)
	}
	if err := lk.Save(r); err != nil {
		t.Fatal(err)
	}
	return team
}

func (team *Team) As(t *testing.T, name string) {
	t.Helper()
	l, ok := team.Register.Members[name]
	origin := ""
	if name != "" {
		if !ok {
			t.Fatalf("unknown caller %s", name)
		}
		origin = os.Getenv("HC_SOCKET")
		if origin == "" {
			origin = filepath.Join(team.Folder.Dir, "fixture.sock")
			t.Setenv("HC_SOCKET", origin)
		}
	}
	t.Setenv("HC_TERMINAL_SOCKET", origin)
	t.Setenv("HC_TERMINAL_ID", l.Address)
	t.Setenv(herdr.LaunchEnv, l.ID)
}
