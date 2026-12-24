package startordertest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The variables by which TestLaunchSafetyStartCopies runs one case on one
// program in a process of its own.
const (
	copyProgram = "STARTORDER_PROGRAM"
	copySum     = "STARTORDER_SUM"
	copyCase    = "STARTORDER_CASE"
)

// The cases that the copies are given.
var copyCases = map[string]func(r *rig){
	"two starts with different choices, released together": func(r *rig) { releasedTogether(r, false) },
	"a start with the stored choice":                       besideService,
	"a tentative full over metadata":                       func(r *rig) { tentative(r, afterStore, metadata, "succeeds") },
	"a success before the close":                           func(r *rig) { successBeforeClose(r, metadata) },
	"a worker that fails before it is ready":               unreadyKeeps,
	"a rejected launch with nothing made under it":         func(r *rig) { takenOut(r, metadata, "nothing") },
	"a start killed beside its service":                    killedBesideService,
}

// mutation changes one place of a file of the source.
type mutation struct{ file, old, new string }

// copies are the sources that must be caught, each with the case that it
// breaks, what that case then says, and a case that it does not break.
var copies = []struct {
	name                 string
	changes              []mutation
	breaks, says, passes string
}{
	{
		name: "the start that keeps its shared lock while it asks for the exclusive one",
		changes: []mutation{
			{"internal/round/laststep.go",
				"		taken, err := s.tryLock(false)\n		if err != nil {\n			return err\n		}\n",
				"		taken, err := s.lock != nil, error(nil)\n		if !taken {\n			taken, err = s.tryLock(false)\n		}\n		if err != nil {\n			return err\n		}\n"},
			{"internal/round/laststep.go",
				"		s.unlock()\n		s.hook(PointFirstReading)\n",
				"		s.hook(PointFirstReading)\n"},
		},
		breaks: "two starts with different choices, released together",
		says:   "another start of the round is running",
		passes: "a start with the stored choice",
	},
	{
		name: "the senders that look only at the new choice",
		changes: []mutation{{"internal/round/consent.go",
			"	add(a.Parts.Confirmed)\n	add(a.Parts.Limit)\n",
			"	if a.Parts.Tentative == nil {\n		add(a.Parts.Confirmed)\n		add(a.Parts.Limit)\n	}\n"}},
		breaks: "a tentative full over metadata",
		says:   "export at full: full, not refused",
		passes: "a success before the close",
	},
	{
		name: "the failed start that always takes the choice out",
		changes: []mutation{{"internal/round/laststep.go",
			"madeUnder(register.launchIDs(), service.runs, service.pid) {",
			"madeUnder(register.launchIDs(), service.runs, service.pid) && false {"}},
		breaks: "a worker that fails before it is ready",
		says:   `the stored choice: "metadata", not "metadata tentative=full"`,
		passes: "a rejected launch with nothing made under it",
	},
	{
		name: "the service that records the success itself",
		changes: []mutation{{"internal/round/laststep.go",
			"		return errors.New(\"the stored choice is not the one of this service: \" + RecordChoiceFile)\n	}\n",
			"		return errors.New(\"the stored choice is not the one of this service: \" + RecordChoiceFile)\n	}\n" +
				"	for _, entry := range entries {\n" +
				"		if content, err := os.ReadFile(filepath.Join(s.state, entry.Name())); err == nil && strings.HasPrefix(entry.Name(), prefix) {\n" +
				"			_ = os.WriteFile(filepath.Join(s.state, ChoiceDir, ChoiceFile), content, 0o644)\n" +
				"		}\n" +
				"	}\n"}},
		breaks: "a start killed beside its service",
		says:   `the stored choice: "metadata", not "none tentative=metadata"`,
		passes: "a start with the stored choice",
	},
}

// Four copies of the source are caught, and each passes a case that it does
// not break.
func TestLaunchSafetyStartCopies(t *testing.T) {
	if name := os.Getenv(copyCase); name != "" {
		program, err := telemetrytest.Adopt(os.Getenv(copyProgram), os.Getenv(copySum))
		if err != nil {
			t.Fatal(err)
		}
		play(t, program, []scene{{name, copyCases[name]}})
		return
	}

	programs := make([]*telemetrytest.Program, len(copies))
	mutated := make([]map[string]string, len(copies))
	for i, broken := range copies {
		files := map[string]string{}
		for _, change := range broken.changes {
			content, ok := files[change.file]
			if !ok {
				raw, err := os.ReadFile(filepath.Join("..", "..", "..", change.file))
				if err != nil {
					t.Fatal(err)
				}
				content = string(raw)
			}
			if strings.Count(content, change.old) != 1 {
				t.Fatalf("%s: %s does not hold %q once", broken.name, change.file, change.old)
			}
			files[change.file] = strings.Replace(content, change.old, change.new, 1)
		}
		mutated[i] = files
	}
	// The four are built side by side.
	t.Run("build", func(t *testing.T) {
		for i := range copies {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				programs[i] = telemetrytest.BuildCopy(t, heldProgram, mutated[i])
			})
		}
	})
	if t.Failed() {
		return
	}

	// Each case runs in a test process of its own, with one round; at most
	// eight rounds exist at a time.
	var all sync.WaitGroup
	slots := make(chan struct{}, min(lanes, len(copies)*2))
	run := func(program *telemetrytest.Program, name string) (string, error) {
		slots <- struct{}{}
		defer func() { <-slots }()
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // clock-bound
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run", "^TestLaunchSafetyStartCopies$", "-test.v", "-test.timeout", "90s")
		cmd.Env = append(os.Environ(), copyProgram+"="+program.Path, copySum+"="+program.Sum(), copyCase+"="+name)
		cmd.WaitDelay = waitLimit
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	for i, broken := range copies {
		all.Add(2)
		go func() {
			defer all.Done()
			out, err := run(programs[i], broken.breaks)
			if err == nil || !strings.Contains(out, broken.says) {
				t.Errorf("%s: %q is not caught by %q: %v\n%s", broken.name, broken.says, broken.breaks, err, out)
			}
		}()
		go func() {
			defer all.Done()
			out, err := run(programs[i], broken.passes)
			if err != nil || !strings.Contains(out, "--- PASS: TestLaunchSafetyStartCopies/") {
				t.Errorf("%s does not pass %q: %v\n%s", broken.name, broken.passes, err, out)
			}
		}()
	}
	all.Wait()
}
