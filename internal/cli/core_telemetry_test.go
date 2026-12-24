package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func coreTelemetryRound(t *testing.T) string {
	t.Helper()
	dir := makeStatusFactory(t, "proof", "wf-spec\tspec\tpi\tnone\t--append-system-prompt {role_file}\n#off wf-extra\tspec\tpi\tnone\t--model private-argument\n")
	if err := os.Mkdir(filepath.Join(dir, "roles"), 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "roles", "spec.md"), "role")
	write(t, filepath.Join(dir, "board", "events.jsonl"), opened(1))
	if err := os.WriteFile(filepath.Join(dir, "bin", "pi"), []byte("#!/bin/sh\nexit 97\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_COMPRESSION", "none")
	return dir
}

func coreAction(t *testing.T, dir string, client herdr.Client, code int, args ...string) result {
	t.Helper()
	got, out, se := runCLI(t, Env{Args: args, Exe: filepath.Join(dir, "bin", "factory"), Herdr: client, Now: time.Now})
	if got != code || code == 0 && se != "" {
		t.Fatalf("%v: exit %d: %s %s", args, got, out, se)
	}
	return result{got, out, se}
}

func TestCoreLifecycleSpoolAndDisabledRound(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			dir := coreTelemetryRound(t)
			c := herdrtest.NewCore("one")
			col := telemetrytest.NewCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			t.Setenv("OTEL_SDK_DISABLED", fmt.Sprint(!enabled))
			telemetrytest.Yes(t, dir, col.URL, "metadata")
			run := func(code int, args ...string) { t.Helper(); coreAction(t, dir, c, code, args...) }
			run(0, "agents", "add", "wf-spec")
			run(0, "agents", "remove", "wf-spec")
			c.Before = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.run" {
					return &herdr.RPCError{Method: q.Method, Kind: "name_taken"}
				}
				return nil
			}
			run(1, "agents", "add", "wf-extra")
			c.Before = nil
			c.InitialStatus = "blocked"
			run(1, "agents", "add", "wf-extra")
			run(0, "agents", "read", "wf-extra")
			run(0, "agents", "remove", "wf-extra")
			run(0, "notify", "Status")
			if len(col.Requests()) != 0 {
				t.Fatal("lifecycle made HTTP requests")
			}
			state := filepath.Join(dir, "state", "telemetry")
			if !enabled {
				if _, err := os.Stat(state); !os.IsNotExist(err) {
					t.Fatal("disabled round touched telemetry")
				}
				return
			}
			var got []string
			for _, line := range strings.Split(strings.TrimSpace(readFile(t, filepath.Join(state, "events.jsonl"))), "\n") {
				var r struct {
					Attrs    map[string]any
					Severity string
				}
				if err := json.Unmarshal([]byte(line), &r); err != nil {
					t.Fatal(err)
				}
				if r.Attrs["event.name"] != "agent.lifecycle" {
					continue
				}
				got = append(got, fmt.Sprint(r.Attrs["agent.action"], ":", r.Attrs["agent.name"], ":", r.Attrs["agent.pane"], ":", r.Severity))
			}
			want := []string{"start:wf-spec:t1:INFO", "remove:wf-spec:t1:INFO", "start-failed:wf-extra:<nil>:ERROR", "start-failed:wf-extra:t2:ERROR", "remove:wf-extra:t2:INFO"}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("spool: %v", got)
			}
			run(0, "telemetry", "export")
			got = nil
			for _, lg := range col.Logs() {
				a := telemetrytest.AttrMap(lg["attributes"])
				if a["event.name"]["stringValue"] == "agent.lifecycle" {
					got = append(got, fmt.Sprint(a["agent.action"]["stringValue"], ":", a["agent.name"]["stringValue"], ":", a["agent.pane"]["stringValue"], ":", lg["severityText"]))
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("exported: %v", got)
			}
		})
	}
}

func TestCoreDiagnosticPrivacy(t *testing.T) {
	for _, capture := range []string{"metadata", "full"} {
		t.Run(capture, func(t *testing.T) {
			dir := coreTelemetryRound(t)
			col := telemetrytest.NewCollector(t)
			t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", col.URL)
			t.Setenv("FACTORY_OTEL_CAPTURE", capture)
			telemetrytest.Yes(t, dir, col.URL, capture)
			t.Setenv("HC_SESSION", "private-session")
			team := herdrtest.RegisterTeam(t, dir, nil)
			worker := team.Records["wf-spec"]
			row, err := json.Marshal(map[string]any{"address": "t1", "name": worker.Name, "labels": worker.Labels, "pid": worker.PID, "created_ms": worker.CreatedMS, "argv": []string{worker.Program, "private-argument"}, "cwd": worker.CWD, "state": "live", "draft": "private-draft", "env": map[string]string{"X": "private-env"}, "status": map[string]string{"state": "idle", "msg": "private-msg"}})
			if err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, "row"), string(row)+"\n")
			t.Setenv("ROW", filepath.Join(dir, "row"))
			const fake = `#!/bin/sh
set -eu
printf '%s\n' private-stderr >&2
IFS= read -r hello
printf '%s\n' '{"jsonrpc":"2.0","id":1,"result":{"generation":1,"framed":false,"methods":["terminal.get","terminal.read","terminal.send","terminal.run","terminal.list","terminal.kill","terminal.rm","events.subscribe"],"core":{"id":"one"},"version":"0.1.23"}}'
IFS= read -r action
case "$action" in
 *'"method":"terminal.get"'*) IFS= read -r row < "$ROW"; printf '{"jsonrpc":"2.0","id":2,"result":%s}\n' "$row" ;;
 *'"method":"terminal.list"'*) printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"terminals":[]}}' ;;
 *'"method":"events.subscribe"'*) printf '%s\n' '{"jsonrpc":"2.0","id":2,"result":{"seq":1,"terminals":[]}}'; IFS= read -r wait;exit ;;
 *) exit 1;;
esac
IFS= read -r action
case "$action" in
 *'"method":"terminal.read"'*) printf '%s\n' '{"jsonrpc":"2.0","id":3,"result":{"text":"private-screen","how":"screen","complete":true}}';;
 *) printf '%s\n' '{"jsonrpc":"2.0","id":3,"error":{"code":-1,"message":"private-rpc","data":{"kind":"private-kind","hint":"private-hint"}}}' ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "bin", "hc"), []byte(fake), 0700); err != nil {
				t.Fatal(err)
			}
			c, err := herdr.FindCore()
			if err != nil {
				t.Fatal(err)
			}
			if got := coreAction(t, dir, c, 0, "agents", "read", "wf-spec"); got.stdout != "private-screen\n" {
				t.Fatal("explicit read did not see test marker")
			}
			for _, args := range [][]string{{"agents", "send", "wf-spec", "--text", "private-input"}, {"agents", "add", "wf-extra"}} {
				r := coreAction(t, dir, c, 1, args...)
				if strings.Contains(r.stderr+r.stdout, "private-") || !strings.Contains(r.stderr, "unknown") {
					t.Fatalf("unsafe or missing diagnostic %q", r.stderr)
				}
			}
			coreAction(t, dir, c, 0, "notify", "public title")
			spool := readFile(t, filepath.Join(dir, "state", "telemetry", "events.jsonl"))
			coreAction(t, dir, c, 0, "telemetry", "export")
			sent, err := json.Marshal(col.Requests())
			if err != nil {
				t.Fatal(err)
			}
			for name, data := range map[string]string{"spool": spool, "collector": string(sent)} {
				if !strings.Contains(data, "start-failed") || !strings.Contains(data, "operator.notify") || strings.Contains(data, "private-") || strings.Contains(data, team.Register.Members[worker.Name].ID) {
					t.Fatalf("%s lacks expected diagnostics or contains private fields", name)
				}
			}
		})
	}
}
