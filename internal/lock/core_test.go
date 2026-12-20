package lock

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func lockTeam(t *testing.T, fac string) *herdrtest.Team {
	t.Helper()
	if err := os.WriteFile(filepath.Join(fac, "team.tsv"), []byte("wf-impl\timplementer\tpi\nwf-holder\treviewer\tclaude\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return herdrtest.RegisterTeam(t, fac, map[string]string{"wf-impl": "t2", "wf-holder": "t1"})
}

func TestCoreLockAttributionAtContention(t *testing.T) {
	for _, mode := range []string{"local", "foreign root", "wrong marker", "missing marker", "missing address", "disabled", "row disabled"} {
		t.Run(mode, func(t *testing.T) {
			locks := t.TempDir()
			fac := setupTelemetryFactory(t, locks, struct{ id, repo, relPath string }{"A", "repo", "wt/repo/first"})
			team := lockTeam(t, fac)
			team.As(t, "wf-impl")
			t.Setenv("HERDR_PANE_ID", "unrelated")
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
			t.Setenv("OTEL_SDK_DISABLED", "")
			root := fac
			wantCaller := mode == "local" || mode == "foreign root"
			switch mode {
			case "foreign root":
				root = t.TempDir()
			case "wrong marker":
				t.Setenv("FACTORY_LAUNCH_ID", team.Register.Members["wf-holder"].ID)
			case "missing marker":
				t.Setenv("FACTORY_LAUNCH_ID", "")
			case "missing address":
				t.Setenv("HC_TERMINAL_ID", "")
			case "disabled":
				t.Setenv("OTEL_SDK_DISABLED", "true")
			case "row disabled":
				if err := os.WriteFile(filepath.Join(fac, "team.tsv"), []byte("#off wf-impl\timplementer\tpi\nwf-holder\treviewer\tclaude\n"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			lp := seedHeldLock(t, locks, "build", 61234, root)
			wt := filepath.Join(fac, "wt", "repo", "first")
			if err := os.MkdirAll(wt, 0700); err != nil {
				t.Fatal(err)
			}
			for k, v := range map[string]string{"pane": "t1\n", "head": wt + "\n1234567\n"} {
				if err := os.WriteFile(filepath.Join(lp, k), []byte(v), 0600); err != nil {
					t.Fatal(err)
				}
			}
			watcher := newFakeWatcher()
			clock := clocktest.New(time.Unix(123, 0))
			done := make(chan int, 1)
			var out bytes.Buffer
			go func() {
				done <- Execute(Options{Factory: fac, Resource: "build", Cwd: fac, PIDAlive: func(int) bool { return true }, Now: clock.Now, After: clock.After, Watch: func(...string) (DirWatcher, error) { return watcher, nil }, Stdout: &out, Command: []string{"sh", "-c", `test -s "$LOCK_STATE/../owner" || exit 9; if test -e "$LOCK_STATE/../pane"; then cat "$LOCK_STATE/../pane"; fi`}})
			}()
			waitForCondition(t, 5*time.Second, "first contention", func() bool { return len(clock.Asked()) > 0 }) // clock-bound
			// Change both the holder's registration and the journal before release.
			// Neither a new lookup at span emission nor a second holder may win.
			l, err := team.Folder.LockLaunches()
			if err != nil {
				t.Fatal(err)
			}
			if err := team.Register.Retire("wf-holder", 250); err != nil {
				t.Fatal(err)
			}
			if err := l.Save(team.Register); err != nil {
				t.Fatal(err)
			}
			l.Close()
			if err := os.WriteFile(filepath.Join(lp, "pane"), []byte("t2\n"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.RemoveAll(lp); err != nil {
				t.Fatal(err)
			}
			watcher.Trigger()
			select {
			case code := <-done:
				if code != 0 {
					t.Fatalf("lock exit %d", code)
				}
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatal("lock did not finish")
			}
			want := ""
			if wantCaller {
				want = "t2\n"
			}
			if out.String() != want {
				t.Fatalf("pane journal %q want %q", out.String(), want)
			}
			if mode == "disabled" {
				if _, err := os.Stat(filepath.Join(fac, "state", "telemetry")); !os.IsNotExist(err) {
					t.Fatal("disabled telemetry wrote state")
				}
				return
			}
			rows := readSpoolRecords(t, fac)
			if len(rows) != 1 {
				t.Fatalf("records: %v", rows)
			}
			attrs := rows[0]["attrs"].(map[string]any)
			if (attrs["agent.name"] == "wf-impl") != wantCaller || (attrs["agent.pane"] == "t2") != wantCaller || attrs["lock.contended"] != true {
				t.Fatalf("caller: %v", attrs)
			}
			if mode == "foreign root" {
				if attrs["lock.holder.other_factory"] != true || attrs["lock.holder.agent"] != nil || attrs["lock.holder.item"] != nil {
					t.Fatalf("foreign attribution: %v", attrs)
				}
			} else if attrs["lock.holder.agent"] != "wf-holder" || attrs["lock.holder.item"] != "A" || attrs["lock.holder.other_factory"] != nil {
				t.Fatalf("lost first holder: %v", attrs)
			}
			if strings.Contains(out.String(), "unrelated") {
				t.Fatal("legacy pane leaked")
			}
		})
	}
}
