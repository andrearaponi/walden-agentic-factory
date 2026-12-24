package sendtest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// The forms that the templates give, as they are written there.
const (
	yesForm      = "- **Telemetry:** on, <collector>, <capture mode>"
	offForm      = "- **Telemetry:** off"
	endpointForm = `OTEL_EXPORTER_OTLP_ENDPOINT="<collector>"`
	captureForm  = `FACTORY_OTEL_CAPTURE="<capture mode>"`
	offLine      = `OTEL_EXPORTER_OTLP_ENDPOINT=""`
)

// filled is a form of the templates with the answer of the operator in it.
func filled(form, collector, capture string) string {
	return strings.ReplaceAll(strings.ReplaceAll(form, "<collector>", collector), "<capture mode>", capture)
}

// The arguments of a service that samples and exports fast.
var detached = []string{"serve", "--detach", "--interval", "0.1", "--sample-interval", "0.1"}

// TestLaunchSafetyR5AC2: the templates say how to record each answer, and a
// round that follows them to the letter does what the answer says.
func TestLaunchSafetyR5AC2(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)

	plan, label := string(f.plan), ""
	for _, line := range strings.Split(plan, "\n") {
		if strings.HasPrefix(line, round.TelemetryLabel) {
			label = line
		}
	}
	// Nothing follows the placeholder, which names both settings and reads as off.
	if !strings.HasPrefix(label, round.TelemetryLabel+" <") || !strings.HasSuffix(label, ">") || strings.Count(label, ">") != 1 {
		t.Fatalf("the Telemetry line of the template is not a placeholder alone: %q", label)
	}
	for _, name := range []string{"OTEL_EXPORTER_OTLP_ENDPOINT", "FACTORY_OTEL_CAPTURE"} {
		if !strings.Contains(label, name) {
			t.Errorf("the placeholder does not name %s: %q", name, label)
		}
	}
	if round.PlanAnswerOf(plan).Yes {
		t.Error("the untouched plan reads as a yes")
	}
	env := string(f.read("factory.env"))
	words := func(text string) string {
		return strings.Join(strings.Fields(strings.NewReplacer("`", "", "\n#", " ").Replace(text)), " ")
	}
	for _, form := range []string{yesForm, endpointForm, captureForm, offLine} {
		if !strings.Contains(words(plan), form) || !strings.Contains(words(env), form) {
			t.Errorf("a template does not give the form %q", form)
		}
	}
	// The template of factory.env keeps its telemetry settings commented: what
	// init left has none, beyond the two lines that the test added.
	for _, line := range strings.Split(env, "\n") {
		if (strings.HasPrefix(line, "OTEL_") || strings.HasPrefix(line, "FACTORY_OTEL_")) &&
			line != `OTEL_EXPORTER_OTLP_COMPRESSION="none"` {
			t.Errorf("an uncommented telemetry setting in the template: %q", line)
		}
	}

	// A round with a yes: the placeholder replaced, and the two lines.
	f.telemetryLine(filled(yesForm, col.URL, "metadata"))
	f.appendEnv(filled(endpointForm, col.URL, "metadata"), filled(captureForm, col.URL, "metadata"))
	if got := f.run(nil, detached...); got.code != 0 {
		t.Fatalf("yes: serve --detach: %+v", got)
	}
	if !waitFor(func() bool { return requests(col) > 0 }) {
		t.Fatal("yes: the service sends nothing")
	}
	if got := round.ReadActiveChoice(f.dir).Parts.Confirmed; got == nil || !got.Same(*on(col.URL, "metadata")) {
		t.Fatalf("yes: the stored choice is %+v", got)
	}
	if got := f.run(nil, "serve", "--stop"); got.code != 0 {
		t.Fatalf("yes: serve --stop: %+v", got)
	}

	// A round with off.
	f.reset()
	f.telemetryLine(offForm)
	f.appendEnv(offLine)
	sent := requests(col)
	// A shell that names a collector gets no start: the plan says off.
	if got := f.run([]string{endpointEnv(col.URL)}, detached...); got.code != 1 || !strings.Contains(got.errOut, "telemetry not allowed") {
		t.Fatalf("off, from a shell with a collector: %+v", got)
	}
	if got := f.run(nil, detached...); got.code != 0 {
		t.Fatalf("off: serve --detach: %+v", got)
	}
	if got := round.ReadActiveChoice(f.dir).Parts.Confirmed; got == nil || got.On {
		t.Fatalf("off: the stored choice is %+v", got)
	}
	f.ok(nil, "telemetry", "export")
	if got := f.run(nil, "serve", "--stop"); got.code != 0 {
		t.Fatalf("off: serve --stop: %+v", got)
	}
	if requests(col) != sent {
		t.Fatalf("off: %d requests", requests(col)-sent)
	}
}

const (
	orchestrator = "torchestrator"
	implementer  = "timplementer"
	roundTeam    = orchestrator + "\torchestrator\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n" +
		implementer + "\timplementer\tpi\tnone\t--name {name} --append-system-prompt {role_file}\n"
)

// workerOf is the environment of a command of the worker that is registered
// under name now.
func (f *factory) workerOf(name string) (round.Launch, []string) {
	f.t.Helper()
	folder, err := round.Open(f.dir)
	if err != nil {
		f.t.Fatal(err)
	}
	register, err := folder.Terminals()
	if err != nil {
		f.t.Fatal(err)
	}
	launch, ok := register.Members[name]
	if !ok {
		f.t.Fatalf("no worker %s", name)
	}
	return launch, f.rt.Caller(launch)
}

// lose takes the terminal at address out of the fake Core, under its lock.
func (f *factory) lose(address string) {
	f.t.Helper()
	lock, err := os.OpenFile(filepath.Join(f.rt.State, "lock"), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		f.t.Fatal(err)
	}
	path := filepath.Join(f.rt.State, "state.json")
	content, err := os.ReadFile(path)
	if err != nil {
		f.t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(content, &state); err != nil {
		f.t.Fatal(err)
	}
	terminals, _ := state["terminals"].(map[string]any)
	if _, ok := terminals[address]; !ok {
		f.t.Fatalf("the fake Core has no terminal %q", address)
	}
	delete(terminals, address)
	content, err = json.Marshal(state)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// TestLaunchSafetyRound is one round from the answer of the interview to its
// close, and what it takes to send more afterwards.
func TestLaunchSafetyRound(t *testing.T) {
	f := newFactory(t)
	col := telemetrytest.NewCollector(t)
	f.base = append(f.base, "HC_SESSION="+filepath.Base(f.rt.Root))
	f.write("team.tsv", roundTeam)
	does := func(extra []string, args ...string) result {
		t.Helper()
		got := f.run(extra, args...)
		if got.code != 0 {
			t.Fatalf("%v: %+v", args, got)
		}
		return got
	}
	arrives := func(what, text string, before int) {
		t.Helper()
		if !waitFor(func() bool { return strings.Count(sentText(col, 0), text) > before }) {
			t.Fatalf("%s: %q did not arrive; %d requests", what, text, requests(col))
		}
	}
	notified := func() int { return strings.Count(sentText(col, 0), "operator.notify") }
	stored := func(capture string) {
		t.Helper()
		if got := round.ReadActiveChoice(f.dir).Parts.Confirmed; got == nil || !got.Same(*on(col.URL, capture)) {
			t.Fatalf("the stored choice is %+v, want %s", got, capture)
		}
	}

	// The preview before the answer.
	preview := does(nil, "agents", "up", "--dry-run")
	if !strings.Contains(preview.out, "telemetry: off") || !strings.Contains(preview.out, "plan: off") {
		t.Fatalf("preview without an answer: %+v", preview)
	}

	// The yes and its lines, and the preview that the operator sees before the OK.
	f.telemetryLine(filled(yesForm, col.URL, "metadata"))
	f.appendEnv(filled(endpointForm, col.URL, "metadata"), filled(captureForm, col.URL, "metadata"))
	preview = does(nil, "agents", "up", "--dry-run")
	for _, part := range []string{"telemetry: on", "plan: on, " + col.URL + ", metadata"} {
		if !strings.Contains(preview.out, part) {
			t.Fatalf("preview with the answer does not say %q: %+v", part, preview)
		}
	}
	if requests(col) != 0 {
		t.Fatalf("%d requests before a start", requests(col))
	}

	does(nil, "agents", "up")
	stored("metadata")

	// A notification of a worker arrives.
	lost, worker := f.workerOf(implementer)
	first := notified()
	does(worker, "notify", "title", "from the worker")
	arrives("the notification of a worker", "operator.notify", first)

	// The worker is lost and replaced. What it left behind records nothing.
	f.lose(lost.Address)
	does(nil, "agents", "add", implementer)
	_, replaced := f.workerOf(implementer)
	recorded := strings.Count(f.spool(), "operator.notify")
	f.run(worker, "notify", "title", "from the lost worker")
	if got := strings.Count(f.spool(), "operator.notify"); got != recorded {
		t.Fatalf("a command of the lost worker left a record")
	}
	before := notified()
	does(replaced, "notify", "title", "from the new worker")
	arrives("the notification of the new worker", "operator.notify", before)

	// A service start from a shell with another choice is refused, beside the
	// service and without it: the workers run under the stored one.
	other := []string{"OTEL_SDK_DISABLED=true"}
	for _, running := range []bool{true, false} {
		if !running {
			does(nil, "serve", "--stop")
		}
		if got := f.run(other, detached...); got.code != 1 || strings.Contains(got.out, "serve: ") {
			t.Fatalf("serve --detach with another choice, service running %v: %+v", running, got)
		}
		stored("metadata")
	}
	if got := does(nil, "status"); strings.Contains(got.out, "serve: running") {
		t.Fatalf("a service is left after the refusal: %q", got.out)
	}

	// The close sends what the round recorded.
	before = notified()
	does(replaced, "notify", "title", "before the close")
	closed := f.closeRound(nil)
	if strings.Contains(closed.errOut, "was not exported") {
		t.Fatalf("close: %q", closed.errOut)
	}
	arrives("the export of close", "operator.notify", before)

	// Within the choice an export still sends: the record, without its content.
	before = notified()
	f.pending("MARKER-within")
	does(nil, "telemetry", "export")
	arrives("an export within the choice", "operator.notify", before)
	if strings.Contains(sentText(col, 0), "MARKER-within") {
		t.Fatal("an export within metadata sent the content of a record")
	}

	// A yes to more stays refused, for a command and for another close.
	f.telemetryLine(filled(yesForm, col.URL, "full"))
	f.appendEnv(filled(captureForm, col.URL, "full"))
	f.pending("MARKER-more")
	refused := func(what string) {
		t.Helper()
		sent, kept := requests(col), f.telemetryBytes()
		if got := f.run(nil, "telemetry", "export"); got.code != 1 {
			t.Fatalf("%s: export: %+v", what, got)
		}
		if requests(col) != sent || f.telemetryBytes() != kept {
			t.Fatalf("%s: %d requests", what, requests(col)-sent)
		}
	}
	refused("closed, with a yes to more")
	sent := requests(col)
	if got := f.closeRound(nil); !strings.Contains(got.errOut, "was not exported") || requests(col) != sent {
		t.Fatalf("a second close: %+v, %d requests", got, requests(col)-sent)
	}
	stored("metadata")

	// The operator asks to open the round again: the steps of the running guide.
	for _, name := range []string{implementer, orchestrator} {
		does(nil, "agents", "remove", name)
	}
	does(nil, "serve", "--stop")
	does(nil, "telemetry", "stop")
	if err := os.Remove(filepath.Join(f.dir, "state", "closed")); err != nil {
		t.Fatal(err)
	}
	refused("open again, without a start")

	// A new start with the wider choice, after which the export sends once.
	does(nil, detached...)
	stored("full")
	arrives("the export after the new start", "MARKER-more", 0)
	does(nil, "telemetry", "export")
	does(nil, "serve", "--stop")
	f.closeRound(nil)
	if got := strings.Count(sentText(col, 0), "MARKER-more"); got != 1 {
		t.Fatalf("the record was sent %d times", got)
	}
}
