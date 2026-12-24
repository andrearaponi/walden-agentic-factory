package closing

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/boundedexec/exectest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestSlimLifecycleCloseProcess(t *testing.T) {
	t.Run("owner", func(t *testing.T) { exectest.CheckOwner(t, "runBoundedCommand") })
	for name, limit := range map[string]time.Duration{"stop": 15500 * time.Millisecond, "export": 5500 * time.Millisecond} { // clock-bound
		t.Run(name, func(t *testing.T) {
			args := []string{"telemetry", name}
			if name == "export" {
				args = append(args, "--final")
			}
			exectest.Cases(t, limit, false, func(ctx context.Context, dir string, after exectest.After) (string, string) {
				return "", runBoundedCommand(ctx, after, limit, filepath.Join(dir, "bin", "factory"), args...)
			})
		})
	}
}

func TestSlimLifecycleShutdown(t *testing.T) {
	const (
		diagnostic = "last  detail"
		blank      = "status 7"
		missing    = "no bin/factory"
		cancelled  = "context canceled"
		stopCall   = "call|telemetry|stop\n"
		finalCall  = "call|telemetry|export|--final\n"
		notice     = "close: wf-impl has a Claude Code session still open: its cost reaches the export after the agent is stopped (bin/factory agents remove wf-impl) and factory close runs again with --remove-merged\n"
	)
	for _, tc := range []struct {
		name                    string
		held, enabled           bool
		stop, export, interrupt string
	}{
		{"off", false, false, "", "", ""}, {"off-held", true, false, "", "", ""},
		{"on", false, true, "", "", ""}, {"on-held", true, true, "", "", ""},
		{"stop", true, true, diagnostic, "", ""}, {"export", true, true, "", diagnostic, ""},
		{"both-open-session", true, true, diagnostic, diagnostic, ""},
		{"blank", true, true, blank, blank, ""},
		{"missing", true, true, missing, missing, ""}, {"permission", true, true, missing, missing, ""},
		{"stop-timeout", true, false, "no answer in 15.5 s", "", "timeout"},
		{"stop-cancel", true, false, cancelled, "", "cancel"},
		{"export-timeout", false, true, "", "no answer in 5.5 s", "timeout"},
		{"export-cancel", false, true, "", cancelled, "cancel"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestFixture(t, "shutdown")
			exectest.Environment(t, "")
			var out, warn bytes.Buffer
			opts := f.defaultOpts(&out, &warn)
			opts.Herdr = herdrtest.NewCore("one")
			session := tc.name == "both-open-session"
			if session {
				opts.Herdr = herdrtest.RegisterTeam(t, f.dir, nil).Core
				config := t.TempDir()
				t.Setenv("CLAUDE_CONFIG_DIR", config)
				encoded := reClaudeEncode.ReplaceAllString(f.dir, "-")
				if len(encoded) > 200 {
					encoded = encoded[:200] + "-suffix"
				}
				writeTestFile(t, filepath.Join(config, "projects", encoded, "open.jsonl"), `{"agentName":"wf-impl","type":"assistant"}`+"\n")
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
			defer cancel()
			clean, err := Run(ctx, f.dir, opts)
			if err != nil || clean == nil || out.Len() == 0 || warn.Len() != 0 {
				t.Fatalf("control: %v %q %q", err, out.String(), warn.String())
			}
			summary := out.String()
			out.Reset()
			marker := filepath.Join(f.dir, "state", "closed")
			if err := os.Rename(marker, marker+".control"); err != nil {
				t.Fatal(err)
			}
			if tc.enabled {
				exectest.Environment(t, "http://127.0.0.1:1")
				telemetrytest.Yes(t, f.dir, "http://127.0.0.1:1", "metadata")
			}
			if tc.held {
				holdDaemonLock(t, f.dir)
			}
			path := filepath.Join(f.dir, "order")
			file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
			if err != nil {
				t.Fatal(err)
			}
			defer file.Close()
			opts.Stderr = file
			t.Setenv("PROBE_RECEIPT", path)
			var res *Result
			if tc.interrupt != "" {
				limit := 5500 * time.Millisecond // clock-bound
				if tc.held {
					limit = 15500 * time.Millisecond // clock-bound
				}
				exectest.Drive(t, exectest.Python(t), f.dir, tc.interrupt, limit, func(ctx context.Context, _ string, after exectest.After) (string, string) {
					opts.After = after
					res, err = Run(ctx, f.dir, opts)
					return "", ""
				})
			} else {
				if tc.name != "missing" {
					t.Setenv("FAIL_STOP", tc.stop)
					t.Setenv("FAIL_EXPORT", tc.export)
					installStandinTelemetry(t, f.dir, `{
    printf 'call'
    printf '|%s' "$@"
    printf '\n'
} >> "$PROBE_RECEIPT"
echo noisy-output
case "$2" in
    stop) reason=$FAIL_STOP ;;
    export) reason=$FAIL_EXPORT ;;
    *) exit 99 ;;
esac
case "$reason" in
    '') exit 0 ;;
    'status 7') printf ' \n\t\n' >&2 ;;
    *) printf 'ignored\n  last  detail \n \n' >&2 ;;
esac
exit 7
`)
					if tc.name == "permission" {
						if err := os.Chmod(filepath.Join(f.dir, "bin", "factory"), 0600); err != nil {
							t.Fatal(err)
						}
					}
				}
				res, err = Run(ctx, f.dir, opts)
			}
			if err != nil || res == nil || *res != *clean || out.String() != summary || readTestFile(t, marker) == "" {
				t.Fatalf("close: %v %+v %q want %+v %q", err, res, out.String(), clean, summary)
			}
			var order, diagnostics string
			receipt := func(line string) {
				if tc.name != "missing" && tc.name != "permission" {
					order += line
				}
			}
			report := func(line string) { order += line; diagnostics += line }
			if tc.held {
				receipt(stopCall)
			}
			if tc.stop != "" {
				report(fmt.Sprintf("close: the telemetry daemon did not stop (%s)\n", tc.stop))
			}
			if session {
				report(notice)
			}
			if tc.enabled {
				receipt(finalCall)
			}
			if tc.export != "" {
				report(fmt.Sprintf("close: the telemetry of the round was not all exported (%s); bin/factory telemetry export sends the rest\n", tc.export))
			}
			got := readTestFile(t, path)
			stderr := strings.ReplaceAll(strings.ReplaceAll(got, stopCall, ""), finalCall, "")
			if got != order || stderr != diagnostics {
				t.Fatalf("order %q, stderr %q; want %q and %q", got, stderr, order, diagnostics)
			}
		})
	}
}
