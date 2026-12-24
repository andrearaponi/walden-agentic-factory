package lifecycle

import (
	"bufio"
	"context"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func TestObserversSample(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*herdr.Terminal)
	}{
		{"kept", "?", func(r *herdr.Terminal) { r.Keep = true }},
		{"unverified", "?", func(r *herdr.Terminal) { r.PID = 0 }},
		{"lost", "not running", func(r *herdr.Terminal) { r.Reason = "signaled" }},
		{"replaced", "not running", func(r *herdr.Terminal) { r.PID = 999 }},
		{"ended and kept", "not running", func(r *herdr.Terminal) {
			r.State, r.Status, r.Keep, r.FinishedMS = "finished", "", true, 500
		}},
		{"verified", "idle", func(*herdr.Terminal) {}},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newLCTestEnv(t)
			e.setLockDir(filepath.Join(e.root, "locks"))
			team := herdrtest.RegisterTeam(t, e.factory, nil)
			record := team.Records["t-spec"]
			record.Labels = maps.Clone(record.Labels)
			c.change(&record)
			team.Core.Set(record)
			if _, disabled, err := RunSample(context.Background(), e.factory, e.sampleOpts(team.Core, 50)); err != nil || disabled {
				t.Fatalf("sample: %v disabled=%v", err, disabled)
			}
			spool, err := os.Open(filepath.Join(e.factory, "state", "telemetry", "events.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer spool.Close()
			words := map[string][]string{}
			lines := bufio.NewScanner(spool)
			for lines.Scan() {
				var row struct {
					Name  string
					Attrs map[string]any
				}
				if err := json.Unmarshal(lines.Bytes(), &row); err != nil {
					t.Fatal(err)
				}
				if row.Name == "factory.agents" {
					name, _ := row.Attrs["agent.name"].(string)
					word, _ := row.Attrs["agent.status"].(string)
					words[name] = append(words[name], word)
				}
			}
			for name, want := range map[string]string{"t-spec": c.want, "t-impl": "idle", "t-rev": "idle"} {
				if got := words[name]; len(got) != 1 || got[0] != want {
					t.Fatalf("%s: %q, want %q", name, got, want)
				}
			}
			if sent := len(e.collector.Metrics()); sent != 0 {
				t.Fatalf("%d metric requests left the machine's spool", sent)
			}
		})
	}
}
