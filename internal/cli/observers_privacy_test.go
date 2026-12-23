package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/serve"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

// selectionMarkers are one mark for each value that selects a Core.
var selectionMarkers = map[string]string{
	"HC_SOCKET": "zqSOCKETzq", "HC_SESSION": "zqSESSIONzq", "HOME": "zqHOMEzq",
	"XDG_CONFIG_HOME": "zqCONFIGzq", "XDG_DATA_HOME": "zqDATAzq", "XDG_STATE_HOME": "zqSTATEzq",
	"XDG_CACHE_HOME": "zqCACHEzq", "XDG_RUNTIME_DIR": "zqRUNzq",
}

// controlMarker stands for content that only the full capture may export.
const controlMarker = "zqCONTROLzq"

// privacyRound is a round whose selection of the Core is marked, and which
// keeps every output of its commands.
type privacyRound struct {
	*returnRound
	home    string
	outputs []string // of each command, in order
	waited  []string
}

// said runs one command, keeps what it printed and says how it ended.
func (p *privacyRound) said(env []string, argv ...string) int {
	p.t.Helper()
	code, out, errOut := p.factory(env, argv...)
	p.outputs = append(p.outputs, "$ factory "+strings.Join(argv, " ")+"\n"+out+errOut)
	return code
}

func (p *privacyRound) must(env []string, argv ...string) {
	p.t.Helper()
	if code := p.said(env, argv...); code != 0 {
		p.t.Fatalf("%v: %d %s", argv, code, p.outputs[len(p.outputs)-1])
	}
}

func (p *privacyRound) last() string { return p.outputs[len(p.outputs)-1] }

func (p *privacyRound) waitSaw(w *ownWait, want string) {
	p.t.Helper()
	w.ends(want)
	p.waited = append(p.waited, w.out.String())
}

// page reads the page of a view that serves this round, and ends the view.
func (p *privacyRound) page(env []string) string {
	t := p.t
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	cmd := exec.CommandContext(ctx, builtProgram(t), "view", "--port", "0", "--factory", p.dir)
	cmd.Dir, cmd.Env = p.dir, env
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()
	line := make([]byte, 512)
	n, err := out.Read(line)
	fields := strings.Fields(string(line[:n]))
	if err != nil || len(fields) < 2 || !strings.HasPrefix(fields[1], "http://127.0.0.1:") {
		t.Fatalf("view: %v %q", err, line[:n])
	}
	client := http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{}} // clock-bound
	reply, err := client.Get(fields[1])
	if err != nil {
		t.Fatal(err)
	}
	defer reply.Body.Close()
	body, err := io.ReadAll(reply.Body)
	if err != nil || reply.StatusCode != 200 {
		t.Fatal(reply.StatusCode, err)
	}
	return string(body)
}

// record changes what Core keeps about a terminal and publishes it.
func (p *privacyRound) record(address string, fields map[string]any) {
	p.t.Helper()
	data, err := json.Marshal(fields)
	if err != nil {
		p.t.Fatal(err)
	}
	p.hc("record", address, string(data))
}

// session is a synthetic transcript of an agent whose tool results are the
// outputs of the commands of this round, and one that holds the control mark.
func (p *privacyRound) session() {
	t := p.t
	t.Helper()
	folder := filepath.Join(p.home, ".pi", "agent", "sessions", "--"+strings.ReplaceAll(strings.Trim(p.dir, "/"), "/", "-")+"--")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	now := time.Now().UTC()
	line := func(id, role string, extra map[string]any) {
		message := map[string]any{"role": role, "timestamp": now.UnixMilli()}
		for key, value := range extra {
			message[key] = value
		}
		data, err := json.Marshal(map[string]any{"type": "message", "id": id, "timestamp": now.Format(time.RFC3339Nano), "message": message})
		if err != nil {
			t.Fatal(err)
		}
		out.Write(append(data, '\n'))
	}
	line("u0", "user", map[string]any{"content": "look at the workers"})
	results := append(append([]string{}, p.outputs...), "the control "+controlMarker)
	for i, result := range results {
		call := fmt.Sprintf("call-%d", i)
		line(fmt.Sprintf("a%d", i), "assistant", map[string]any{"model": "m1", "durationMs": 10, "usage": map[string]any{"output": 1},
			"content": []any{map[string]any{"type": "toolCall", "id": call, "name": "bash", "arguments": map[string]any{"command": "bin/factory"}}}})
		line(fmt.Sprintf("r%d", i), "toolResult", map[string]any{"toolCallId": call, "durationMs": 10, "isError": false, "content": result})
	}
	line("end", "user", map[string]any{"content": "done"})
	if err := os.WriteFile(filepath.Join(folder, "session.jsonl"), out.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
}

// filesUnder is the content of every file of a folder, by path.
func filesUnder(t *testing.T, pattern string) string {
	t.Helper()
	paths, err := filepath.Glob(pattern)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	for _, path := range paths {
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out.Write(data)
	}
	return out.String()
}

func TestObserversPrivacy(t *testing.T) {
	for _, capture := range []string{"metadata", "full"} {
		t.Run(capture, func(t *testing.T) { privacy(t, capture) })
	}
}

func privacy(t *testing.T, capture string) {
	collector := telemetrytest.NewCollector(t)
	p := &privacyRound{returnRound: newReturnRound(t)}
	// The factory folder lies outside every marked folder.
	marked, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var selection []string
	for name, marker := range selectionMarkers {
		value := filepath.Join(marked, marker)
		if err := os.MkdirAll(value, 0700); err != nil {
			t.Fatal(err)
		}
		if name == "HC_SESSION" {
			value = marker
		}
		if name == "HOME" {
			p.home = value
		}
		selection = append(selection, name+"="+value)
	}
	// The alerts reach a stand-in for each desktop notifier, first on the
	// path, which keeps what it was given.
	alerts := filepath.Join(p.core.Bin, "alerts.log")
	for _, name := range []string{"osascript", "notify-send"} {
		stub := "#!/bin/sh\nprintf '%s\\n' \"$@\" >> \"$(dirname \"$0\")/alerts.log\"\n"
		if err := os.WriteFile(filepath.Join(p.core.Bin, name), []byte(stub), 0700); err != nil {
			t.Fatal(err)
		}
		if found, err := exec.LookPath(name); err != nil || found != filepath.Join(p.core.Bin, name) {
			t.Fatalf("%s is not the stand-in: %s %v", name, found, err)
		}
	}
	selection = append(selection, "FACTORY_NOTIFY_SILENT=0")
	assistant := shell(selection...)
	// A terminal of Core keeps the socket that it comes from.
	actor := func(name string) []string {
		env := p.runtime.Caller(p.launch(name))
		for _, value := range selection {
			if !strings.HasPrefix(value, "HC_SOCKET=") {
				env = append(env, value)
			}
		}
		return shell(env...)
	}
	orch, impl := actor("wf-orch"), actor("wf-impl")
	settings := "ROUND=\"wf-test\"\nOTEL_EXPORTER_OTLP_ENDPOINT=" + collector.URL + "\nOTEL_EXPORTER_OTLP_COMPRESSION=none\nFACTORY_OTEL_CAPTURE=" + capture + "\n"
	plan := "# Plan\n\n- **Telemetry:** the collector " + collector.URL + " and FACTORY_OTEL_CAPTURE " + capture + ", that the operator chose. They are written in factory.env.\n"
	for path, content := range map[string]string{"factory.env": settings, "PLAN.md": plan} {
		if err := os.WriteFile(filepath.Join(p.dir, path), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// serve runs beside the round, in its own process, until it is stopped.
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second) // clock-bound
	defer cancel()
	watcher := exec.CommandContext(ctx, builtProgram(t), "serve", "--interval", "1", "--sample-interval", "1", "--factory", p.dir)
	watcher.Dir, watcher.Env = p.dir, assistant
	var served bytes.Buffer
	watcher.Stdout, watcher.Stderr = &served, &served
	if err := watcher.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		if err := watcher.Process.Signal(os.Interrupt); err != nil {
			t.Error(err)
		}
		if err := watcher.Wait(); err != nil {
			t.Errorf("serve: %v %s", err, served.String())
		}
	}
	defer stop()
	until(t, "serve", func() bool { return serve.ProbeServe(filepath.Join(p.dir, "state")) })

	pages := []string{}
	var statuses []string
	look := func() {
		t.Helper()
		p.said(assistant, "agents", "list")
		p.must(assistant, "status")
		statuses = append(statuses, p.last())
		p.said(assistant, "status", "--json")
		statuses = append(statuses, p.last())
		pages = append(pages, p.page(assistant))
	}
	p.must(orch, "assign", "A", "--to", "wf-impl", "--step", "implementation")
	p.must(impl, "inbox")
	p.must(assistant, "inbox")
	p.must(orch, "inbox")
	// A request for an observer.
	p.must(assistant, "agents", "commands", "wf-impl")
	p.must(assistant, "agents", "read", "wf-impl")

	// A keep.
	p.hc("report", "t2", "working")
	wait := p.waits(orch, "30")
	p.hc("keep", "t2")
	p.waitSaw(wait, "kept:")
	look()
	p.said(assistant, "agents", "send", "wf-impl", "--text", "go on")
	p.said(impl, "done", "A", "--step", "implementation", "--commit", p.head)
	p.must(assistant, "agents", "commands", "wf-impl")
	p.hc("keep", "t2", "--off")
	p.hc("report", "t2", "idle")

	// A loss, a replacement and an unverified worker.
	record := p.runtime.Terminal(t, "t2")
	pid := record["pid"]
	for _, state := range []struct {
		cause  string
		fields map[string]any
	}{
		{"was lost", map[string]any{"reason": "core_restart", "pid": pid}},
		{"is not the one that was registered", map[string]any{"reason": "", "pid": 9999}},
		{"could not be verified", map[string]any{"reason": "spawn_pending", "pid": pid}},
	} {
		p.record("t2", state.fields)
		look()
		p.said(assistant, "agents", "send", "wf-impl", "--text", "go on")
		if !strings.Contains(p.last(), state.cause) {
			t.Fatalf("no refusal of a worker that %s: %s", state.cause, p.last())
		}
		p.must(assistant, "agents", "commands", "wf-impl")
	}
	p.record("t2", map[string]any{"reason": "", "pid": pid})

	// A removal.
	p.must(assistant, "agents", "remove", "wf-impl", "--force")

	// A blocking question with its alert.
	heard := p.waits(assistant, "30")
	question := filepath.Join(t.TempDir(), "question.json")
	if err := os.WriteFile(question, []byte(`{"audience":"operator","blocking":true,"question":"Replace the worker?","options":["A yes","B no"],"recommended":"A","reason":"it was removed","risk":"none","waiting":"A"}`), 0600); err != nil {
		t.Fatal(err)
	}
	p.must(orch, "ask", "--file", question, "--item", "A")
	p.waitSaw(heard, "Replace the worker?")
	look()
	p.said(assistant, "show", "A")
	stop()

	p.session()
	collector.Reset()
	p.must(assistant, "telemetry", "export", "--final")

	// The search finds the marks where they belong.
	person := filesUnder(t, filepath.Join(p.dir, "state", "commands", "*"))
	for name, marker := range selectionMarkers {
		if !strings.Contains(person, marker) {
			t.Fatalf("the files for a person lack %s", name)
		}
	}
	var sent strings.Builder
	for _, request := range collector.Requests() {
		body, err := json.Marshal(request.Body)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&sent, "%s %s %v %s %s\n", request.Method, request.Path, request.Headers, request.RawBody, body)
	}
	if got := strings.Contains(sent.String(), controlMarker); got != (capture == "full") {
		t.Fatalf("the control mark in the %s export: %v", capture, got)
	}

	notifications := filesUnder(t, filepath.Join(p.dir, "state", "notifications.log"))
	alert := filesUnder(t, alerts)
	if !strings.Contains(alert, "Replace the worker?") || !strings.Contains(served.String(), "factory serve: warning:") {
		t.Fatalf("no alert or no warning of serve: %q %q", alert, served.String())
	}
	for source, content := range map[string]string{
		"output":               strings.Join(p.outputs, "\n"),
		"status":               strings.Join(statuses, "\n"),
		"the page":             strings.Join(pages, "\n"),
		"the waits":            strings.Join(p.waited, "\n"),
		"serve":                served.String(),
		"the event log":        filesUnder(t, filepath.Join(p.dir, "board", "events.jsonl")),
		"the boards":           filesUnder(t, filepath.Join(p.dir, "board", "*.md")),
		"the alerts":           alert,
		"the notification log": notifications,
		"the spool":            filesUnder(t, filepath.Join(p.dir, "state", "telemetry", "*.jsonl")),
		"the collector":        sent.String(),
	} {
		if content == "" {
			t.Errorf("%s: nothing to search", source)
		}
		for name, marker := range selectionMarkers {
			if strings.Contains(content, marker) {
				at := strings.Index(content, marker)
				t.Errorf("%s holds the value of %s: …%s…", source, name, content[max(0, at-200):min(len(content), at+60)])
			}
		}
	}
}
