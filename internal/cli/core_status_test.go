package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

func (f *coreRound) coreStatus() status.Data {
	t := f.t
	t.Helper()
	out := f.success("status", "--json").stdout
	var raw map[string]any
	if err := json.Unmarshal([]byte(out), &raw); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	const fields = "agents at attention disk_free_gb events factory format herdr items paused_since resources round waiting"
	if strings.Join(keys, " ") != fields || raw["format"] != float64(1) {
		t.Fatalf("format 1 changed: %s", out)
	}
	var d status.Data
	if err := json.Unmarshal([]byte(out), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func (f *coreRound) coreView() (*status.Data, string) {
	t := f.t
	t.Helper()
	env := f.env([]string{"view", "--port", "0"}, nil, nil)
	env.Herdr = f.core
	_, url, stop := startViewCLI(t, env)
	get := func(path string) []byte {
		t.Helper()
		res, err := http.Get(url + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 {
			t.Fatalf("%s: %d %v", path, res.StatusCode, err)
		}
		return data
	}
	var entries []web.Entry
	if err := json.Unmarshal(get("status.json"), &entries); err != nil || len(entries) != 1 || entries[0].Data == nil {
		t.Fatalf("view: %+v %v", entries, err)
	}
	html := string(get(""))
	if code, stderr := stop(); code != 0 || stderr != "" {
		t.Fatalf("view exited %d: %s", code, stderr)
	}
	return entries[0].Data, html
}

func TestCoreStatusViewAndSamples(t *testing.T) {
	f := asCore(waiting(t))
	f.as("")
	t.Setenv("HERDR_ENV", "")
	t.Setenv("FACTORY_VIEW_KEEP", "0")
	f.core.Report("t1", "working", 100)
	f.core.Report("t2", "blocked", 100)
	f.core.Report("t3", "error", 100)
	old := f.records["wf-tester"]
	old.State = "finished"
	f.core.Set(old)
	f.core.Set(herdr.Terminal{Address: "t9", Name: "wf-tester", PID: 97, Status: "working", State: "live"})
	f.core.Screen = herdr.Screen{Text: "PRIVATE_SCREEN"}
	before := snapshot(t, f.dir)
	want := []status.Agent{
		{Name: orch, Role: "orchestrator", Status: "working"},
		{Name: "wf-spec", Role: "spec", Status: "blocked"},
		{Name: "wf-implementer", Role: "implementer", Status: "error"},
		{Name: "wf-reviewer", Role: "reviewer", Status: "idle"},
		{Name: "wf-tester", Role: "tester", Status: "not running", TakenByPane: "t9"},
	}
	d := f.coreStatus()
	if !d.Herdr || !reflect.DeepEqual(d.Agents, want) {
		t.Fatalf("status agents: %+v", d.Agents)
	}
	if len(f.coreCalls("terminal.list")) != 1 {
		t.Fatal("status must take exactly one list")
	}
	text := f.success("status").stdout
	table := f.success("agents", "list").stdout
	view, page := f.coreView()
	if !view.Herdr || !reflect.DeepEqual(view.Agents, want) || !reflect.DeepEqual(view.Attention, d.Attention) {
		t.Fatalf("view differs: %+v", view)
	}
	flat := func(s string) string { return strings.Join(strings.Fields(s), " ") }
	for i, a := range want {
		if !strings.Contains(flat(text), a.Name+" "+a.Role+" "+a.Status) {
			t.Fatalf("text missing %+v: %s", a, text)
		}
		line := flat(strings.Split(table, "\n")[i+1])
		if a.TakenByPane != "" {
			if !strings.Contains(line, "- NAME TAKEN") || !strings.Contains(line, "t9") || !strings.Contains(page, "not running: another agent has its name") || !strings.Contains(page, "t9") {
				t.Fatalf("conflict: %s", line)
			}
		} else if !strings.HasSuffix(line, " "+a.Status) || !strings.Contains(page, ">"+a.Status) {
			t.Fatalf("inconsistent agent: %s", line)
		}
	}
	for _, msg := range []string{"wf-spec is blocked", "wf-implementer is in error"} {
		if !strings.Contains(strings.Join(d.Attention, "\n"), msg) || !strings.Contains(text, msg) || !strings.Contains(page, msg) {
			t.Errorf("missing attention: %s", msg)
		}
	}
	if snapshot(t, f.dir) != before || strings.Contains(text+page, "PRIVATE_SCREEN") || strings.Contains(text+page, "in its pane") {
		t.Fatal("a live read changed state, leaked a screen or gave TUI instructions")
	}
	col := telemetrytest.NewCollector(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
	telemetrytest.Yes(t, f.dir, col.URL, "metadata")
	beforeCalls := len(f.coreCalls("terminal.list"))
	f.success("telemetry", "sample")
	if len(col.Requests()) != 0 || len(f.coreCalls("terminal.list")) != beforeCalls+1 {
		t.Fatal("sample must read once without exporting")
	}
	f.success("telemetry", "export")
	points := map[string]string{}
	for _, metric := range col.Metrics() {
		if metric["name"] != "factory.agents" {
			continue
		}
		for _, raw := range metric["gauge"].(map[string]any)["dataPoints"].([]any) {
			p := raw.(map[string]any)
			a := telemetrytest.AttrMap(p["attributes"])
			name := a["agent.name"]["stringValue"].(string)
			if points[name] != "" || p["asInt"] != "1" {
				t.Fatalf("duplicate or invalid gauge: %+v", p)
			}
			points[name] = a["agent.status"]["stringValue"].(string)
		}
	}
	if len(points) != len(want) {
		t.Fatalf("points: %v", points)
	}
	for _, a := range want {
		if points[a.Name] != a.Status {
			t.Errorf("%s: %v", a.Name, points)
		}
	}
	for _, q := range f.core.Calls() {
		if q.Method != "hello" && q.Method != "terminal.list" {
			t.Errorf("unexpected status call %+v", q)
		}
	}
	if len(f.coreCalls("terminal.list")) != beforeCalls+1 {
		t.Fatal("export polled Core")
	}
	// Even a matching name and launch label are not a verified binding.
	// A candidate is neither a working team member nor a foreign conflict.
	l := f.reg.Members[orch]
	l.Phase, l.Address, l.PID, l.CreatedMS, l.VerifiedMS = roundpkg.Reserved, "", 0, 0, 0
	f.reg.Members[orch] = l
	f.save()
	unbound := f.coreStatus()
	if a := unbound.Agents[0]; a.Status != "?" || a.TakenByPane != "" || strings.Contains(strings.Join(unbound.Attention, "\n"), "nobody is working") {
		t.Fatalf("misleading status for unresolved launch: %+v", unbound)
	}
}

func TestCoreUnavailableBoardStillReadable(t *testing.T) {
	for _, mode := range []string{"bad register", "wrong Core", "invalid list", "disconnect", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			f := asCore(waiting(t))
			f.as("")
			f.asked("A", "assistant", true, "Confirm the plan?")
			f.clock = clocktest.New(fixtureNow)
			switch mode {
			case "bad register":
				f.write(f.at("state", "terminals.json"), "{")
			case "wrong Core":
				f.core = herdrtest.NewCore("different", f.records[orch])
			default:
				f.core.Before = func(ctx context.Context, q herdrtest.Request) error {
					if q.Method == "hello" && mode == "timeout" {
						f.clock.Advance(6 * time.Second) // clock-bound
					}
					if q.Method != "terminal.list" {
						return nil
					}
					switch mode {
					case "invalid list":
						return herdr.ErrProtocol
					case "disconnect":
						return herdr.ErrDisconnected
					default:
						f.clock.Advance(4 * time.Second) // clock-bound
						select {
						case <-ctx.Done():
							return ctx.Err()
						case <-time.After(5 * time.Second): // clock-bound
							t.Error("list restarted the budget")
							return errors.New("late")
						}
					}
				}
			}
			before := snapshot(t, f.dir)
			d := f.coreStatus()
			if d.Herdr || len(d.Agents) != 5 || len(d.Items) != 1 || len(d.Waiting.Blocking) != 1 {
				t.Fatalf("lost board or false availability: %+v", d)
			}
			for _, a := range d.Agents {
				if a.Status != "?" || a.TakenByPane != "" {
					t.Fatalf("false status %+v", a)
				}
			}
			text := f.success("status", "--for", "assistant").stdout
			if !strings.Contains(text, "== Pending for assistant") || !strings.Contains(text, "Confirm the plan?") || strings.Contains(text, "nobody is working") || strings.Contains(text, "inside Herdr") || snapshot(t, f.dir) != before {
				t.Fatalf("unavailable: %s", text)
			}
			if mode == "timeout" && f.clock.Count(10*time.Second) != 2 { // clock-bound
				t.Fatalf("expected a single budget per command: %v", f.clock.Asked())
			}
			if mode == "bad register" && len(f.core.Calls()) != 0 {
				t.Fatal("read Core with corrupt register")
			}
			if mode == "disconnect" {
				view, page := f.coreView()
				if view.Herdr || len(view.Items) != 1 || !strings.Contains(page, "Confirm the plan?") || strings.Contains(page, "in a pane") || strings.Contains(page, "nobody is working") {
					t.Fatal("lost browser board or stale Core advice")
				}
			}
		})
	}
}
