package sendtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The four ways in which an assistant sends.
var sends = []string{"export", "export --final", "daemon", "daemon --foreground"}

// pending leaves a record with the marker at the end of the spool.
func (f *factory) pending(marker string) {
	f.t.Helper()
	line := fmt.Sprintf(`{"v":1,"kind":"log","time":%d,"body":"test","severity":"INFO","attrs":{"event.name":"operator.notify"},"content":{"notify.body":%q}}`,
		time.Now().Unix(), marker)
	f.write(filepath.Join("state", "telemetry", "events.jsonl"), f.spool()+line+"\n")
}

func (f *factory) daemonRuns() bool {
	return telemetry.ProbeDaemon(filepath.Join(f.dir, "state", "telemetry"))
}

type outcome struct {
	code   int
	errOut string
	// sent says that requests arrived, content that the marker was in them.
	sent, content bool
}

var markers int

// send leaves a record in the spool and runs one of the send commands. A daemon
// that starts is stopped as soon as it has sent.
func (f *factory) send(col *telemetrytest.Collector, env []string, how string) outcome {
	f.t.Helper()
	markers++
	marker := "MARKER-" + strconv.Itoa(markers)
	f.pending(marker)
	before := requests(col)
	arrived := func() bool { return requests(col) > before }

	var got outcome
	switch how {
	case "daemon --foreground":
		c := f.start(env, "telemetry", "daemon", "--foreground", "--interval", "0.1", "--sample-interval", "60", "--factory", f.dir)
		if !waitFor(func() bool { return c.ended() || arrived() }) {
			f.t.Fatalf("%s neither ended nor sent", how)
		}
		if c.ended() {
			got.code, got.errOut = c.cmd.ProcessState.ExitCode(), c.output.String()
		} else {
			c.end(f.t)
		}
	case "daemon":
		r := f.run(env, "telemetry", "daemon", "--interval", "0.1", "--sample-interval", "60", "--factory", f.dir)
		got.code, got.errOut = r.code, r.errOut
		if strings.Contains(r.out, "daemon started") {
			if !waitFor(arrived) {
				f.t.Fatalf("the daemon did not send")
			}
			f.ok(nil, "telemetry", "stop", "--factory", f.dir)
		}
		if f.daemonRuns() {
			f.t.Fatalf("a daemon is left")
		}
	default:
		args := append([]string{"telemetry"}, strings.Fields(how)...)
		r := f.run(env, args...)
		got.code, got.errOut = r.code, r.errOut
	}
	got.sent = arrived()
	got.content = strings.Contains(sentText(col, before), marker)
	return got
}

// expectRefused runs the four commands: each exits 1 with one line that holds
// every part and the form of a yes, sends and starts nothing and leaves
// state/telemetry/ as it was.
func (f *factory) expectRefused(what string, col *telemetrytest.Collector, env []string, parts ...string) {
	f.t.Helper()
	for _, how := range sends {
		f.pending("kept")
		before := f.telemetryBytes()
		// The record that send adds is part of what must stay.
		markers++
		n := requests(col)
		var got result
		args := append([]string{"telemetry"}, strings.Fields(how)...)
		if how != "export" && how != "export --final" {
			args = append(args, "--factory", f.dir)
		}
		got = f.run(env, args...)
		if got.code != 1 || got.out != "" || strings.Count(got.errOut, "\n") != 1 {
			f.t.Fatalf("%s, %s: exit %d, %q %q", what, how, got.code, got.out, got.errOut)
		}
		mustContain(f.t, got.errOut, append([]string{"telemetry not allowed: ", "A yes is the line `- **Telemetry:** on, <collector>, <capture mode>` under `## Goal`"}, parts...)...)
		if requests(col) != n || f.daemonRuns() || f.telemetryBytes() != before {
			f.t.Fatalf("%s, %s: %d new requests, daemon %v, state/telemetry changed: %v",
				what, how, requests(col)-n, f.daemonRuns(), f.telemetryBytes() != before)
		}
	}
}

// expectSends runs the four commands: each sends, with the content when the
// capture mode is full.
func (f *factory) expectSends(what string, col *telemetrytest.Collector, env []string, content bool) {
	f.t.Helper()
	for _, how := range sends {
		got := f.send(col, env, how)
		if got.code != 0 || !got.sent || got.content != content {
			f.t.Fatalf("%s, %s: %+v, content wanted %v", what, how, got, content)
		}
	}
}

// expectOff runs the four commands with telemetry off: exit 0, no message and
// no request.
func (f *factory) expectOff(what string, col *telemetrytest.Collector, env []string) {
	f.t.Helper()
	for _, how := range sends {
		got := f.send(col, env, how)
		if got.code != 0 || got.errOut != "" || got.sent {
			f.t.Fatalf("%s, %s: %+v", what, how, got)
		}
	}
}

// expectSample checks that a sample is taken and sends nothing.
func (f *factory) expectSample(what string, col *telemetrytest.Collector, env []string) {
	f.t.Helper()
	records, n := f.records(), requests(col)
	got := f.run(env, "telemetry", "sample")
	if got.code != 0 || f.records() <= records || requests(col) != n {
		f.t.Fatalf("%s: sample %+v, %d new records, %d new requests", what, got, f.records()-records, requests(col)-n)
	}
}

// closeRound closes the round with the command, in the environment of extra.
func (f *factory) closeRound(extra []string) result {
	f.t.Helper()
	product := filepath.Join(f.root, "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o700); err != nil {
		f.t.Fatal(err)
	}
	got := f.run(extra, "close", "--product", product)
	if got.code != 0 || !round.Closed(f.dir, nil) {
		f.t.Fatalf("close: %+v", got)
	}
	return got
}

func (f *factory) reopen() {
	f.t.Helper()
	if err := os.Remove(filepath.Join(f.dir, "state", "closed")); err != nil {
		f.t.Fatal(err)
	}
}

// activeState is a stored choice of a round that has the yes to full.
type activeState struct {
	name  string
	write func(f *factory, col string)
	// refused is what the refusal of a command at full names, or "".
	refused string
}

var (
	activeOff      = activeState{"off", func(f *factory, _ string) { f.confirm(off()) }, "the active choice of the round, off"}
	activeMetadata = activeState{"metadata", func(f *factory, col string) { f.confirm(on(col, "metadata")) }, "the active choice of the round, on, "}
	activeDamaged  = activeState{"damaged", func(f *factory, _ string) { f.write("state/telemetry-choice/active.json", "{") }, "state/telemetry-choice/active.json"}
	activeFolder   = activeState{"a folder", func(f *factory, _ string) {
		f.write("state/telemetry-choice/active.json/below", "")
	}, "state/telemetry-choice/active.json"}
	// Beside a confirmed full, what a start left without success.
	activeTentative = activeState{"tentative metadata", func(f *factory, col string) {
		f.store(round.StoredParts{Confirmed: on(col, "full"), Tentative: &round.TentativeChoice{Choice: *on(col, "metadata"), File: ".start-1-x"}})
	}, "the active choice of the round, on, "}
	activeLimit = activeState{"limit metadata", func(f *factory, col string) {
		f.store(round.StoredParts{Confirmed: on(col, "full"), Limit: on(col, "metadata")})
	}, "the active choice of the round, on, "}
	activeLimitOff = activeState{"limit off", func(f *factory, col string) {
		f.store(round.StoredParts{Confirmed: on(col, "full"), Limit: off()})
	}, "the active choice of the round, off"}
	activeEqual = activeState{"equal", func(f *factory, col string) { f.confirm(on(col, "full")) }, ""}
	activeNone  = activeState{"none", func(*factory, string) {}, ""}
)

// TestLaunchSafetyR3AC10: a send command whose choice is on sends only when it
// is allowed to, in an open round and in a closed one.
func TestLaunchSafetyR3AC10(t *testing.T) {
	f := newFactory(t)
	var col *telemetrytest.Collector
	// fresh makes the round with a yes to full and its lines.
	fresh := func() {
		f.reset()
		col = telemetrytest.NewCollector(t)
		f.yes(col.URL, "full")
	}
	shell := func() []string { return []string{endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=full"} }

	fresh()
	f.expectSends("control", col, nil, true)

	// The plan's answer is not a yes.
	plans := []struct {
		name string
		edit func()
	}{
		{"off", func() { f.telemetryLine("- **Telemetry:** off") }},
		{"the untouched line", func() {}},
		{"on hold.", func() { f.telemetryLine("- **Telemetry:** on hold.") }},
		{"no line", func() { f.telemetryLine("") }},
		{"under another heading", func() {
			f.telemetryLine("")
			plan := string(f.read("PLAN.md"))
			f.write("PLAN.md", strings.Replace(plan, "## Queue\n", "## Queue\n\n- **Telemetry:** on, "+col.URL+", full\n", 1))
		}},
		{"emptied", func() { f.write("PLAN.md", "") }},
		{"deleted", func() {
			if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	for _, plan := range plans {
		for _, recorded := range []bool{false, true} {
			f.reset()
			col = telemetrytest.NewCollector(t)
			env := shell()
			if recorded {
				f.appendEnv(`OTEL_EXPORTER_OTLP_ENDPOINT="`+col.URL+`"`, `FACTORY_OTEL_CAPTURE="full"`)
				env = nil
			}
			plan.edit()
			what := fmt.Sprintf("plan %s, recorded %v", plan.name, recorded)
			f.expectRefused(what, col, env, "PLAN.md")
			if !recorded {
				f.expectSample(what, col, env)
			}
		}
	}

	// A yes, and a record that is missing or in conflict.
	fresh()
	f.dropEnv("OTEL_EXPORTER_OTLP_ENDPOINT")
	f.dropEnv("FACTORY_OTEL_CAPTURE")
	f.expectRefused("no lines", col, shell(), `no line OTEL_EXPORTER_OTLP_ENDPOINT="`+col.URL+`"`, `no line FACTORY_OTEL_CAPTURE="full"`)
	f.reset()
	col = telemetrytest.NewCollector(t)
	f.yes(col.URL, "metadata")
	f.expectRefused("full beside a yes to metadata", col, []string{"FACTORY_OTEL_CAPTURE=full"}, "allows metadata, not full", `FACTORY_OTEL_CAPTURE`)
	fresh()
	other := telemetrytest.NewCollector(t)
	f.expectRefused("another port", other, []string{endpointEnv(other.URL)}, "names another collector than "+other.URL, "factory.env records another collector")
	fresh()
	f.appendEnv(`OTEL_SDK_DISABLED="true"`)
	f.expectRefused("disabled in the file", col, []string{"OTEL_SDK_DISABLED=false"}, "factory.env records OTEL_SDK_DISABLED as true")

	// The active choice of the open round.
	for _, state := range []activeState{activeOff, activeMetadata, activeTentative, activeLimit, activeLimitOff, activeDamaged, activeFolder} {
		fresh()
		state.write(f, col.URL)
		f.expectRefused("active "+state.name, col, nil, state.refused)
		f.expectSample("active "+state.name, col, nil)
	}
	fresh()
	activeMetadata.write(f, col.URL)
	f.expectSends("metadata beside active metadata", col, []string{"FACTORY_OTEL_CAPTURE=metadata"}, false)
	for _, state := range []activeState{activeTentative, activeLimit} {
		fresh()
		state.write(f, col.URL)
		f.expectSends("metadata beside "+state.name, col, []string{"FACTORY_OTEL_CAPTURE=metadata"}, false)
	}
	fresh()
	f.confirm(on(col.URL, "full"))
	f.expectSends("equal to the active choice", col, nil, true)
	for _, env := range [][]string{{endpointEnv("")}, {"OTEL_SDK_DISABLED=true"}} {
		fresh()
		f.confirm(on(col.URL, "full"))
		f.expectOff("off by the shell", col, env)
	}

	// An address that is not one of HTTP is refused for its scheme with a
	// yes, and for the yes without one.
	f.reset()
	col = telemetrytest.NewCollector(t)
	f.yes("ftp://127.0.0.1:1", "full")
	for _, how := range []string{"export", "export --final"} {
		got := f.send(col, nil, how)
		if got.code != 1 || !strings.Contains(got.errOut, "scheme must be http or https") || got.sent {
			t.Fatalf("scheme, %s: %+v", how, got)
		}
	}
	f.telemetryLine("- **Telemetry:** off")
	f.expectRefused("scheme without a yes", col, nil, "PLAN.md")

	// Just before and just after a close, and after a second one.
	for _, state := range []activeState{activeOff, activeMetadata, activeTentative, activeLimit, activeLimitOff, activeDamaged, activeEqual, activeNone} {
		fresh()
		state.write(f, col.URL)
		for _, moment := range []string{"open", "closed", "closed twice"} {
			if moment != "open" {
				f.closeRound(nil)
			}
			what := "active " + state.name + ", " + moment
			if state.refused != "" {
				f.expectRefused(what, col, nil, state.refused)
			} else {
				f.expectSends(what, col, nil, true)
			}
		}
	}

	// A close that cannot write state/closed changes no result.
	for _, state := range []activeState{activeEqual, activeMetadata} {
		fresh()
		state.write(f, col.URL)
		blocker := filepath.Join(f.dir, "state", "closed")
		if err := os.Mkdir(blocker, 0o700); err != nil {
			t.Fatal(err)
		}
		product := filepath.Join(f.root, "product")
		if got := f.run(nil, "close", "--product", product); got.code != 1 {
			t.Fatalf("close over a folder at state/closed: %+v", got)
		}
		if state.refused != "" {
			f.expectRefused("after a failed close", col, nil, state.refused)
		} else {
			f.expectSends("after a failed close", col, nil, true)
		}
		if err := os.Remove(blocker); err != nil {
			t.Fatal(err)
		}
	}

	// What was allowed stays allowed: an export that failed because the
	// collector did not answer sends its records after the close.
	fresh()
	f.confirm(on(col.URL, "full"))
	col.SetStatuses(503, 503, 503, 503, 503, 503)
	f.pending("LATE")
	if got := f.run(nil, "telemetry", "export"); got.code != 1 {
		t.Fatalf("export to a collector that fails: %+v", got)
	}
	f.closeRound(nil)
	col.Reset()
	col.SetStatuses()
	f.ok(nil, "telemetry", "export")
	if !strings.Contains(sentText(col, 0), "LATE") {
		t.Fatal("the records did not arrive after the close")
	}

	// What says less still wins in the closed round.
	f.telemetryLine("- **Telemetry:** off")
	f.expectRefused("closed, then the plan off", col, nil, "PLAN.md")
	less := func(setting string) {
		fresh()
		f.confirm(on(col.URL, "full"))
		f.closeRound(nil)
		f.dropEnv(setting)
		f.expectRefused("closed, without the line of "+setting, col, shell(), "no line "+setting)
	}
	less("OTEL_EXPORTER_OTLP_ENDPOINT")
	f.expectOff("closed, without the line of the endpoint", col, nil)
	less("FACTORY_OTEL_CAPTURE")
	f.expectSends("closed, without the line of the capture mode", col, nil, false)

	// Within the choice at the close a yes counts whenever it is written.
	fresh()
	f.confirm(on(col.URL, "full"))
	f.pending("SKIPPED")
	f.telemetryLine("- **Telemetry:** off")
	n := requests(col)
	f.closeRound(nil)
	if requests(col) != n {
		t.Fatal("close exported without a yes")
	}
	f.telemetryLine("- **Telemetry:** on, " + col.URL + ", full")
	f.ok(nil, "telemetry", "export")
	if !strings.Contains(sentText(col, n), "SKIPPED") {
		t.Fatal("the yes that was put back does not send")
	}

	// No yes lets a command send more than the choice at the close.
	closedWith := []struct {
		name string
		plan func()
	}{
		{"off", func() { f.telemetryLine("- **Telemetry:** off") }},
		{"off for this round", func() { f.telemetryLine("- **Telemetry:** off for this round") }},
		{"the untouched line", func() {}},
		{"no plan", func() {
			if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
				t.Fatal(err)
			}
		}},
	}
	lines := func() {
		f.appendEnv(`OTEL_EXPORTER_OTLP_ENDPOINT="`+col.URL+`"`, `FACTORY_OTEL_CAPTURE="full"`)
	}
	yesLater := func() {
		f.write("PLAN.md", string(f.plan))
		f.yes(col.URL, "full")
	}
	for _, plan := range closedWith {
		for _, state := range []activeState{activeOff, activeMetadata, activeDamaged, activeNone} {
			f.reset()
			col = telemetrytest.NewCollector(t)
			lines()
			state.write(f, col.URL)
			f.pending("held")
			plan.plan()
			f.closeRound(nil)
			yesLater()
			what := fmt.Sprintf("closed with %s and active %s", plan.name, state.name)
			if state.refused == "" {
				f.expectSends(what+" (control)", col, nil, true)
				continue
			}
			f.expectRefused(what, col, nil, state.refused)
			n := requests(col)
			f.closeRound(nil)
			if requests(col) != n {
				t.Fatalf("%s: the second close sent", what)
			}
			f.expectRefused(what+", closed twice", col, nil, state.refused)
		}
	}

	// To send more the round is opened again. The opening alone, and a close
	// without a start, change nothing.
	fresh()
	f.confirm(off())
	f.closeRound(nil)
	f.reopen()
	f.expectRefused("opened again", col, nil, activeOff.refused)
	f.closeRound(nil)
	f.expectRefused("closed again without a start", col, nil, activeOff.refused)
	f.reopen()
	f.expectRefused("opened a second time", col, nil, activeOff.refused)
	if round.Closed(f.dir, nil) {
		t.Fatal("an export closed the round")
	}
	// A start in the opened round raises the choice.
	f.ok(shell(), "serve", "--detach", "--interval", "0.1", "--sample-interval", "60")
	f.ok(nil, "serve", "--stop")
	f.expectSends("opened again, with a start", col, shell(), true)
}

// pauses counts the lines of daemon.log that say that the export paused, and
// returns the last one.
func (f *factory) pauses() (int, string) {
	content, _ := os.ReadFile(filepath.Join(f.dir, "state", "telemetry", "daemon.log"))
	count, last := 0, ""
	for _, line := range strings.Split(string(content), "\n") {
		if strings.Contains(line, "export paused: ") {
			count, last = count+1, line
		}
	}
	return count, last
}

// TestLaunchSafetyR3AC11: a daemon whose choice is not allowed to send sends
// nothing until it is allowed again.
func TestLaunchSafetyR3AC11(t *testing.T) {
	f := newFactory(t)
	var col *telemetrytest.Collector
	var plan, env []byte
	edits := []struct {
		name, cause string
		edit, undo  func()
	}{
		{"the plan off", "PLAN.md", func() { f.telemetryLine("- **Telemetry:** off") }, func() { f.write("PLAN.md", string(plan)) }},
		{"the plan emptied", "PLAN.md", func() { f.write("PLAN.md", "") }, func() { f.write("PLAN.md", string(plan)) }},
		{"the plan deleted", "PLAN.md", func() {
			if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
				t.Fatal(err)
			}
		}, func() { f.write("PLAN.md", string(plan)) }},
		{"the collector's line commented out", "OTEL_EXPORTER_OTLP_ENDPOINT", func() {
			f.write("factory.env", strings.ReplaceAll(string(env), "OTEL_EXPORTER_OTLP_ENDPOINT=", "# OTEL_EXPORTER_OTLP_ENDPOINT="))
		}, func() { f.write("factory.env", string(env)) }},
		// What a service start with an empty endpoint stores.
		{"the active choice off", "active choice", func() { f.confirm(off()) }, func() { f.confirm(on(col.URL, "metadata")) }},
		{"the stored choice corrupted", "state/telemetry-choice/active.json", func() {
			f.write("state/telemetry-choice/active.json", "{")
		}, func() { f.confirm(on(col.URL, "metadata")) }},
	}

	start := func(as []string) {
		f.reset()
		col = telemetrytest.NewCollector(t)
		f.yes(col.URL, "metadata")
		plan, env = f.read("PLAN.md"), f.read("factory.env")
		f.confirm(on(col.URL, "metadata"))
		f.register()
		f.ok(as, "telemetry", "daemon", "--interval", "0.1", "--sample-interval", "0.1", "--factory", f.dir)
		if !waitFor(func() bool { return requests(col) > 0 }) {
			t.Fatal("the daemon does not send")
		}
	}
	// paused waits for the line of the pause, leaves a record from a shell
	// that has the settings, and expects several passes without a request.
	paused := func(what, cause string, samples bool) {
		if !waitFor(func() bool { n, _ := f.pauses(); return n > 0 }) {
			t.Fatalf("%s: daemon.log has no pause", what)
		}
		n := requests(col)
		records := f.records()
		f.record(col.URL, "paused")
		if samples {
			if !waitFor(func() bool { return f.records() > records+3 }) {
				t.Fatalf("%s: the samples stopped", what)
			}
		}
		grown := f.records()
		time.Sleep(600 * time.Millisecond) // clock-bound: several passes
		if !samples && f.records() != grown {
			t.Fatalf("%s: a sample was taken", what)
		}
		if requests(col) != n || strings.Contains(sentText(col, 0), "operator.notify") {
			t.Fatalf("%s: %d requests while paused", what, requests(col)-n)
		}
		count, line := f.pauses()
		if count != 1 || !strings.Contains(line, cause) {
			t.Fatalf("%s: %d pauses, the last %q, want %q", what, count, line, cause)
		}
		if !f.daemonRuns() {
			t.Fatalf("%s: the daemon stopped", what)
		}
	}
	// The notification was left during the pause: its event arrives only if the
	// export resumed. Its text does not leave in the metadata mode.
	resumed := func(what string) {
		if !waitFor(func() bool { return strings.Contains(sentText(col, 0), "operator.notify") }) {
			t.Fatalf("%s: the records of the pause did not arrive", what)
		}
		f.ok(nil, "telemetry", "stop", "--factory", f.dir)
	}

	for _, starter := range []string{"assistant", "worker"} {
		for _, edit := range edits {
			what := starter + ", " + edit.name
			col = telemetrytest.NewCollector(t)
			// The loop's environment names the collector: an edit of
			// factory.env does not stop the samples of an assistant.
			environment := func() []string {
				settings := []string{endpointEnv(col.URL), "FACTORY_OTEL_CAPTURE=metadata", "OTEL_SDK_DISABLED=false"}
				if starter == "worker" {
					return worker(settings...)
				}
				return settings
			}
			f.reset()
			f.yes(col.URL, "metadata")
			plan, env = f.read("PLAN.md"), f.read("factory.env")
			f.confirm(on(col.URL, "metadata"))
			f.register()
			f.ok(environment(), "telemetry", "daemon", "--interval", "0.1", "--sample-interval", "0.1", "--factory", f.dir)
			if !waitFor(func() bool { return requests(col) > 0 }) {
				t.Fatalf("%s: the daemon does not send", what)
			}
			edit.edit()
			// A worker's daemon samples with the worker's choice, which the
			// edit turns off.
			paused(what, edit.cause, starter == "assistant")
			if edit.name == "the active choice off" {
				f.write("state/closed", "closed\n")
				n := requests(col)
				time.Sleep(400 * time.Millisecond) // clock-bound
				if requests(col) != n {
					t.Fatalf("%s: a request once state/closed exists", what)
				}
				f.reopen()
			}
			edit.undo()
			resumed(what)
		}
	}

	// The daemon has no settings of its own: with the line commented out its
	// telemetry is off, and it takes no sample.
	start(nil)
	edits[3].edit()
	paused("no settings of its own", "OTEL_EXPORTER_OTLP_ENDPOINT is not set", false)
	edits[3].undo()
	resumed("no settings of its own")
}
