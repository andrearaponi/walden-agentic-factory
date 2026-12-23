package sendtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

const otherID = "ffffffffffffffffffffffffffffffff"

func mustContain(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%q is missing in:\n%s", part, text)
		}
	}
}

// TestLaunchSafetyR2AC1: a worker's command has the worker's choice, whatever
// the environment of its server says.
func TestLaunchSafetyR2AC1(t *testing.T) {
	f := newFactory(t)
	for _, capture := range []string{"metadata", "full"} {
		f.reset()
		col, other := telemetrytest.NewCollector(t), telemetrytest.NewCollector(t)
		f.yes(col.URL, capture)
		f.confirm(on(col.URL, capture))
		f.register()

		servers := [][]string{
			nil,
			{endpointEnv(other.URL), "FACTORY_OTEL_CAPTURE=full", "OTEL_SDK_DISABLED=false"},
			// Claude Code: every OTEL_* name is absent, this one remains.
			{"FACTORY_OTEL_CAPTURE=full"},
		}
		for _, server := range servers {
			status := f.ok(worker(server...), "telemetry", "status")
			mustContain(t, status.out, "telemetry: enabled\n", "endpoint: "+col.URL+"\n", "capture: "+capture+"\n")
			before := f.records()
			f.ok(worker(server...), "notify", "title", "of the worker")
			if f.records() != before+1 {
				t.Fatalf("caller %s, server %v: the notification left no record", capture, server)
			}
			f.ok(worker(server...), "telemetry", "export")
		}
		if requests(other) != 0 || requests(col) == 0 {
			t.Fatalf("caller %s: %d requests to the server's collector, %d to the caller's", capture, requests(other), requests(col))
		}

		// Content arrives with full only, whatever the server says.
		sent := requests(col)
		f.ok(worker(), "notify", "title", "CONTENT-"+capture)
		f.ok(worker("FACTORY_OTEL_CAPTURE=full"), "telemetry", "export")
		if got := strings.Contains(sentText(col, sent), "CONTENT-"+capture); got != (capture == "full") {
			t.Fatalf("caller %s: content sent = %v", capture, got)
		}
		if capture != "full" {
			continue
		}
		status := f.ok(worker("FACTORY_OTEL_CAPTURE=metadata"), "telemetry", "status")
		mustContain(t, status.out, "capture: metadata\n")
		sent = requests(col)
		f.ok(worker(), "notify", "title", "NARROWED")
		f.ok(worker("FACTORY_OTEL_CAPTURE=metadata"), "telemetry", "export")
		if text := sentText(col, sent); requests(col) == sent || strings.Contains(text, "NARROWED") {
			t.Fatalf("a narrowed worker: %d new requests\n%s", requests(col)-sent, text)
		}
	}
}

// TestLaunchSafetyR2AC2: with the worker's choice off, no request leaves a
// worker's command.
func TestLaunchSafetyR2AC2(t *testing.T) {
	f := newFactory(t)

	// The caller started with an empty endpoint, and factory.env records a
	// collector.
	col := telemetrytest.NewCollector(t)
	f.yes(col.URL, "metadata")
	f.confirm(off())
	f.register()
	servers := [][]string{
		{endpointEnv(col.URL), "OTEL_SDK_DISABLED=false"},
		{"FACTORY_OTEL_CAPTURE=full"},
		nil,
	}
	for _, server := range servers {
		f.ok(worker(server...), "notify", "title", "body")
		f.ok(worker(server...), "telemetry", "export")
		f.ok(worker(server...), "telemetry", "export", "--final")
		mustContain(t, f.ok(worker(server...), "telemetry", "status").out, "telemetry: disabled (")
		if requests(col) != 0 || f.telemetryBytes() != "no state/telemetry" {
			t.Fatalf("server %v: %d requests, state/telemetry: %s", server, requests(col), f.telemetryBytes())
		}
	}
	// Control: without the stored choice the same command delivers.
	f.unstore()
	f.ok(worker(), "notify", "title", "body")
	f.ok(worker(), "telemetry", "export")
	if requests(col) == 0 {
		t.Fatal("the control delivers nothing")
	}

	// The caller's choice is on, and the worker's environment takes it away.
	f.reset()
	col = telemetrytest.NewCollector(t)
	f.yes(col.URL, "metadata")
	f.confirm(on(col.URL, "metadata"))
	f.register()
	f.record(col.URL, "pending")
	before := f.telemetryBytes()
	for _, server := range [][]string{
		{"OTEL_SDK_DISABLED=true"},
		{"OTEL_SDK_DISABLED=TRUE"},
		{endpointEnv("")},
		{"OTEL_SDK_DISABLED=true", endpointEnv(col.URL)},
		{"OTEL_SDK_DISABLED=true", "FACTORY_OTEL_CAPTURE=full"},
	} {
		f.ok(worker(server...), "notify", "title", "body")
		f.ok(worker(server...), "telemetry", "export")
		mustContain(t, f.ok(worker(server...), "telemetry", "status").out, "telemetry: disabled (")
		if requests(col) != 0 || f.telemetryBytes() != before {
			t.Fatalf("server %v: %d requests, state/telemetry changed to: %s", server, requests(col), f.telemetryBytes())
		}
	}
	f.ok(worker(), "telemetry", "export")
	if requests(col) == 0 {
		t.Fatal("with every OTEL_* name removed the worker sends nothing")
	}
}

// bearerCollector accepts a request only with its token, and keeps what it
// accepted.
type bearerCollector struct {
	mu       sync.Mutex
	accepted []string
	refused  int
	URL      string
}

func newBearerCollector(t *testing.T, token string) *bearerCollector {
	c := &bearerCollector{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		defer c.mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+token {
			c.refused++
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		c.accepted = append(c.accepted, string(body))
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(server.Close)
	c.URL = server.URL
	return c
}

func (c *bearerCollector) delivered(marker string) (times, refused int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, body := range c.accepted {
		times += strings.Count(body, marker)
	}
	return times, c.refused
}

// TestLaunchSafetyR2AC6: a worker's export takes headers and every other
// setting from factory.env or the defaults.
func TestLaunchSafetyR2AC6(t *testing.T) {
	f := newFactory(t)
	f.children()
	col := telemetrytest.NewCollector(t)
	f.appendEnv(`OTEL_EXPORTER_OTLP_HEADERS="x-recorded=MARK-RECORDED"`)
	f.yes(col.URL, "metadata")
	f.confirm(on(col.URL, "metadata"))
	f.register()
	server := []string{
		endpointEnv(col.URL),
		"OTEL_EXPORTER_OTLP_HEADERS=x-server=MARK-HEADER",
		"OTEL_RESOURCE_ATTRIBUTES=team=MARK-RESOURCE",
		"OTEL_SERVICE_NAME=MARK-SERVICE",
	}
	for _, env := range [][]string{server, nil} {
		sent := requests(col)
		f.record(col.URL, "record")
		f.ok(worker(env...), "telemetry", "export")
		if requests(col) == sent {
			t.Fatalf("env %v: no request", env)
		}
		for _, request := range col.Requests()[sent:] {
			if request.Headers.Get("x-recorded") != "MARK-RECORDED" {
				t.Fatalf("env %v: the recorded header did not arrive: %v", env, request.Headers)
			}
		}
		text := sentText(col, sent)
		for _, marker := range []string{"MARK-HEADER", "MARK-RESOURCE", "MARK-SERVICE"} {
			if strings.Contains(text, marker) {
				t.Fatalf("env %v: %s reached the collector", env, marker)
			}
		}
	}

	// The token is only in the caller's environment.
	f.reset()
	demands := newBearerCollector(t, "TOKEN123")
	f.yes(demands.URL, "full")
	f.confirm(on(demands.URL, "full"))
	f.register()
	token := "OTEL_EXPORTER_OTLP_HEADERS=Authorization=Bearer%20TOKEN123"
	f.record(demands.URL, "ONLY-ONCE")
	for _, env := range [][]string{{token}, nil} {
		got := f.run(worker(env...), "telemetry", "export")
		if got.code != 1 || !strings.Contains(got.errOut, "401") {
			t.Fatalf("env %v: exit %d, %q", env, got.code, got.errOut)
		}
	}
	if times, refused := demands.delivered("ONLY-ONCE"); times != 0 || refused == 0 {
		t.Fatalf("before the service: delivered %d, refused %d", times, refused)
	}
	service := f.start([]string{token}, "serve", "--interval", "0.1", "--sample-interval", "60", "--factory", f.dir)
	if !waitFor(func() bool { times, _ := demands.delivered("ONLY-ONCE"); return times > 0 }) {
		service.end(t)
		t.Fatalf("the service did not deliver:\n%s", service.output.String())
	}
	time.Sleep(time.Second) // clock-bound: several more passes
	service.end(t)
	if times, _ := demands.delivered("ONLY-ONCE"); times != 1 {
		t.Fatalf("delivered %d times", times)
	}
}

// TestLaunchSafetyR2AC7: in a round with a stored choice a command that the
// round cannot account for runs with telemetry off.
func TestLaunchSafetyR2AC7(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	removed := func(register *round.Register) {
		register.Past = append(register.Past, round.Interval{
			Name: "wf-impl", LaunchID: launchID, Role: "implementer", Kind: "pi", Address: "t1", CreatedMS: 1, FinishedMS: 2,
		})
	}
	cases := []struct {
		name, id, cause string
		damage          func()
	}{
		{"corrupt choice", launchID, "the stored choice cannot be read", func() {
			f.write("state/telemetry-choice/active.json", "{")
		}},
		{"a folder without its file", launchID, "the stored choice cannot be read", func() {
			f.unstore()
			f.write("state/telemetry-choice/other", "")
		}},
		{"corrupt registrations", launchID, "the registrations cannot be read", func() {
			f.write("state/terminals.json", "{")
		}},
		{"no registrations", launchID, "no registrations", func() {
			if err := os.Remove(filepath.Join(f.dir, "state", "terminals.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"unregistered", otherID, "not registered", func() {}},
		{"removed worker", launchID, "not registered", func() { f.saveRegister(removed) }},
		{"unregistered, with a tentative choice", otherID, "not registered", func() {
			f.store(round.StoredParts{Confirmed: on(col.URL, "full"), Tentative: &round.TentativeChoice{Choice: *on(col.URL, "metadata"), File: ".start-1-x"}})
		}},
	}
	for _, c := range cases {
		f.reset()
		col.Reset()
		f.yes(col.URL, "full")
		f.confirm(on(col.URL, "full"))
		f.register()
		f.record(col.URL, "pending")
		// What the command prints and returns when nothing is wrong.
		working := f.run(worker(), "notify", "title", "body")

		c.damage()
		before := f.telemetryBytes()
		for _, server := range [][]string{{endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=full"}, nil} {
			env := append([]string{round.LaunchEnv + "=" + c.id}, server...)
			if got := f.run(env, "notify", "title", "body"); got != working {
				t.Fatalf("%s: the notification gave %+v, without damage %+v", c.name, got, working)
			}
			f.ok(env, "telemetry", "export")
			f.ok(env, "telemetry", "export", "--final")
			mustContain(t, f.ok(env, "telemetry", "status").out, "telemetry: disabled (", c.cause)
		}
		if requests(col) != 0 || f.telemetryBytes() != before {
			t.Fatalf("%s: %d requests, state/telemetry: %s", c.name, requests(col), f.telemetryBytes())
		}
		// Without a launch ID a command reads its own environment.
		mustContain(t, f.ok([]string{endpointEnv(col.URL)}, "telemetry", "status").out, "telemetry: enabled\n")
	}
}

// disagreeing drives the four cases of a worker's command whose records or
// environment do not agree with the stored choice, so that a lesser choice
// could be supported where the active one is not. No request leaves before,
// during or after a start that does not succeed.
func disagreeing(t *testing.T, f *factory) {
	t.Helper()
	col := telemetrytest.NewCollector(t)
	tentative := &round.TentativeChoice{Choice: *on(col.URL, "metadata"), File: ".start-1-x"}
	prepare := func() {
		f.reset()
		f.yes(col.URL, "metadata")
		f.register()
		f.record(col.URL, "pending")
	}
	quiet := func(what string) {
		t.Helper()
		if requests(col) != 0 {
			t.Fatalf("%s: %d requests", what, requests(col))
		}
	}
	states := func(confirmed *round.Choice) []func() {
		before := func() {
			if confirmed == nil {
				f.unstore()
			} else {
				f.confirm(confirmed)
			}
		}
		during := func() { f.store(round.StoredParts{Confirmed: confirmed, Tentative: tentative}) }
		return []func(){before, during, before}
	}

	// 1. No stored choice, and full left in the environment.
	prepare()
	for i, state := range states(nil) {
		state()
		f.ok(worker("FACTORY_OTEL_CAPTURE=full"), "telemetry", "export")
		f.ok(worker(endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=full"), "telemetry", "export")
		quiet("no stored choice, state " + string(rune('1'+i)))
	}

	// 2 and 3. The records lowered to metadata under an active full.
	f.children()
	prepare()
	for i, state := range states(on(col.URL, "full")) {
		state()
		f.ok(worker(), "telemetry", "export")
		f.ok(worker(), "telemetry", "export", "--final")
		loop := f.start(worker(), "telemetry", "daemon", "--foreground", "--interval", "0.05", "--sample-interval", "60", "--factory", f.dir)
		time.Sleep(500 * time.Millisecond) // clock-bound: several passes
		loop.end(t)
		quiet("records lowered, state " + string(rune('1'+i)))
	}

	// 4. The same records with no start at all, and an environment that says
	// metadata.
	prepare()
	f.confirm(on(col.URL, "full"))
	f.ok(worker("FACTORY_OTEL_CAPTURE=metadata"), "telemetry", "export")
	quiet("records lowered, the environment says metadata")

	// Control: with the choice that the records support, the export delivers.
	f.confirm(on(col.URL, "metadata"))
	f.ok(worker(), "telemetry", "export")
	if requests(col) == 0 {
		t.Fatal("the control delivers nothing")
	}
}

// TestLaunchSafetyR2AC8: without a stored choice a worker's command sends only
// a choice that is supported.
func TestLaunchSafetyR2AC8(t *testing.T) {
	f := newFactory(t)
	for _, id := range []string{launchID, otherID} {
		f.reset()
		f.register()
		col := telemetrytest.NewCollector(t)
		env := []string{round.LaunchEnv + "=" + id, endpointEnv(col.URL)}
		f.record(col.URL, "DELIVERED")
		f.ok(env, "telemetry", "export")
		f.ok(env, "telemetry", "export", "--final")
		f.ok([]string{round.LaunchEnv + "=" + id}, "telemetry", "export")
		if requests(col) != 0 {
			t.Fatalf("%s: %d requests without a yes", id, requests(col))
		}
		f.yes(col.URL, "metadata")
		f.ok(env, "telemetry", "export")
		if !strings.Contains(sentText(col, 0), "notify") {
			t.Fatalf("%s: the records did not arrive", id)
		}
		// With every OTEL_* name removed the line of factory.env gives the same.
		sent := requests(col)
		f.record(col.URL, "AGAIN")
		f.ok([]string{round.LaunchEnv + "=" + id}, "telemetry", "export")
		if requests(col) == sent {
			t.Fatalf("%s: no request with every OTEL_* name removed", id)
		}
	}
	disagreeing(t, f)
}

// The values of version 0.10.0 were recorded once, on 2026-12-24, from the
// binary built from the tag v0.10.0: in a round that its init made, with no
// yes, the endpoint once in the environment and once only on a line of
// factory.env, for a launch ID that was not registered and without one. status
// is what `telemetry status` printed, and the two records are what `notify`
// and `lock scratch -- true` added to state/telemetry/events.jsonl.
const status0100 = "telemetry: enabled\n" +
	"endpoint: ENDPOINT\n" +
	"capture: metadata\n" +
	"daemon: not running\n" +
	"pending: events.jsonl 0 bytes\n" +
	"last export: never\n"

var records0100 = []string{
	"log  [event.name notify.channel] [notify.body]",
	"span lock.run [dirty exit_code hold_ms lock.contended lock.outcome lock.resource timed_out wait_ms] [command]",
}

// shapes gives the kind, the name and the names of attributes and contents of
// every record of the spool.
func shapes(t *testing.T, spool string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(strings.TrimSpace(spool), "\n") {
		var record struct {
			Kind, Name string
			Attrs      map[string]any
			Content    map[string]any
		}
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		keys := func(m map[string]any) string {
			var names []string
			for name := range m {
				names = append(names, name)
			}
			slices.Sort(names)
			return "[" + strings.Join(names, " ") + "]"
		}
		out = append(out, record.Kind+" "+record.Name+" "+keys(record.Attrs)+" "+keys(record.Content))
	}
	return out
}

// TestLaunchSafetyR2AC9: without a stored choice a worker's command reads its
// settings as 0.10.0 does.
func TestLaunchSafetyR2AC9(t *testing.T) {
	f := newFactory(t)
	const endpoint = "http://127.0.0.1:4318"
	for _, source := range []string{"environment", "factory.env"} {
		for _, id := range []string{launchID, otherID, ""} {
			f.reset()
			f.register()
			var env []string
			if id != "" {
				env = append(env, round.LaunchEnv+"="+id)
			}
			if source == "environment" {
				env = append(env, endpointEnv(endpoint))
			} else {
				f.appendEnv(`OTEL_EXPORTER_OTLP_ENDPOINT="` + endpoint + `"`)
			}
			status := f.ok(env, "telemetry", "status")
			if want := strings.Replace(status0100, "ENDPOINT", endpoint, 1); status.out != want {
				t.Fatalf("%s, id %q: status\n%s\n0.10.0 printed\n%s", source, id, status.out, want)
			}
			f.ok(env, "notify", "title", "body")
			if got := f.run(env, "lock", "scratch", "--", "true"); got.code != 0 {
				t.Fatalf("lock: %+v", got)
			}
			if got := shapes(t, f.spool()); !slices.Equal(got, records0100) {
				t.Fatalf("%s, id %q: records %q, 0.10.0 wrote %q", source, id, got, records0100)
			}
		}
	}
}
