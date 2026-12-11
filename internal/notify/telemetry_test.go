package notify

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func findScriptsDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Clean(filepath.Join(wd, "..", "..", "scripts"))
	if _, err := os.Stat(filepath.Join(dir, "telemetry_record.py")); err != nil {
		t.Fatalf("scripts/telemetry_record.py not found at %s: %v", dir, err)
	}
	return dir
}

func validateSpoolWithPython(t *testing.T, spoolPath string) {
	t.Helper()
	scriptsDir := findScriptsDir(t)
	pyCode := "import sys; sys.path.insert(0, sys.argv[1]); import telemetry_record\n" +
		"lines = [l for l in open(sys.argv[2], 'rb').read().splitlines() if l.strip()]\n" +
		"assert len(lines) >= 1, 'empty spool'\n" +
		"for l in lines:\n" +
		"    r = telemetry_record.parse_line(l)\n" +
		"    assert r['kind'] == 'log' and r['attrs']['event.name'] == 'operator.notify', r\n"
	cmd := exec.Command("python3", "-B", "-c", pyCode, scriptsDir, spoolPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("telemetry_record.py#parse_line failed: %v\n%s", err, out)
	}
}

func runTelemetryOnce(t *testing.T, factory, captureMode string) (logs []string) {
	t.Helper()
	scriptsDir := findScriptsDir(t)
	binDir := filepath.Join(factory, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(scriptsDir, "telemetry*.py"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range matches {
		data, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(binDir, filepath.Base(src)), data, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.URL.Path == "/v1/logs" {
			mu.Lock()
			logs = append(logs, string(body))
			mu.Unlock()
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	cmd := exec.Command("python3", "-B", filepath.Join(binDir, "telemetry.py"), "--once")
	cmd.Env = append(os.Environ(),
		"PYTHONDONTWRITEBYTECODE=1",
		"OTEL_EXPORTER_OTLP_ENDPOINT="+srv.URL,
		"OTEL_EXPORTER_OTLP_COMPRESSION=none",
		"OTEL_SDK_DISABLED=",
		"FACTORY_OTEL_CAPTURE="+captureMode,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("telemetry.py --once (%s) failed: %v\n%s", captureMode, err, out)
	}
	return logs
}

func TestNotify_R6_AC1_SpoolRecordInProcessAndPythonContract(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")

	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	fac := t.TempDir()
	// factory.env with inline '#' comment and NO trailing newline.
	envText := "ROUND=\"r7\"\nOTEL_EXPORTER_OTLP_ENDPOINT=" + srv.URL + " # inline comment"
	if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte(envText), 0o644); err != nil {
		t.Fatal(err)
	}

	// Sentinel bin/telemetry.py that fails if spawned as a subprocess.
	binDir := filepath.Join(fac, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subMarker := filepath.Join(fac, "telemetry-subprocess-called")
	if err := os.WriteFile(filepath.Join(binDir, "telemetry.py"), []byte("#!/bin/sh\ntouch '"+subMarker+"'\nexit 99\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create an item worktree + board/events.jsonl and run notify from inside that worktree
	// to prove operator.notify NEVER carries item or factory.item.id.
	wtDir := filepath.Join(fac, "wt", "app", "feat-a")
	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fac, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	itemID := "A"
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "r7", "version": "0.6.0"})
	openEv, _ := json.Marshal(board.Event{Seq: 1, At: "2026-12-10T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData})
	itemData, _ := json.Marshal(map[string]any{
		"title": "Feat A", "kind": "feature", "feature": "feat-a", "source": "plan",
		"worktrees": []any{map[string]any{"repo": "app", "path": "wt/app/feat-a", "branch": "feat-a", "base": "origin/main"}},
	})
	itemEv, _ := json.Marshal(board.Event{Seq: 2, At: "2026-12-10T10:01:00.000Z", Actor: "orch", Type: "item.added", Item: &itemID, Data: itemData})
	if err := os.WriteFile(filepath.Join(fac, "board", "events.jsonl"), append(append(openEv, '\n'), append(itemEv, '\n')...), 0o644); err != nil {
		t.Fatal(err)
	}
	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(wtDir); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chdir(origWD) }()

	fixedNow := time.Unix(1765360800, 123456000).UTC()
	var stdout, stderr bytes.Buffer
	if err := Send(Options{
		Factory: fac, Title: "Decision needed", Body: "Pick A",
		Stdout: &stdout, Stderr: &stderr,
		Now:     func() time.Time { return fixedNow },
		Zone:    time.UTC,
		Herdr:   &herdrtest.Fake{},
		Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP requests during Send, got %d", hits.Load())
	}
	if _, err := os.Stat(subMarker); !os.IsNotExist(err) {
		t.Fatalf("bin/telemetry.py subprocess was invoked")
	}

	spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")
	rawBytes, err := os.ReadFile(spoolPath)
	if err != nil {
		t.Fatal(err)
	}
	rawLine := strings.TrimSuffix(string(rawBytes), "\n")
	if !strings.Contains(rawLine, `"time":1765360800.123456`) {
		t.Fatalf("expected 6-decimal time 1765360800.123456 in %s", rawLine)
	}
	dec := json.NewDecoder(strings.NewReader(rawLine))
	dec.UseNumber()
	var rec map[string]any
	if err := dec.Decode(&rec); err != nil {
		t.Fatal(err)
	}
	if rec["v"] != json.Number("1") || rec["kind"] != "log" || rec["body"] != "[r7] Decision needed" || rec["severity"] != "INFO" {
		t.Fatalf("unexpected spool fields: %+v", rec)
	}
	if _, hasItem := rec["item"]; hasItem {
		t.Fatalf("operator.notify must omit item, got %+v", rec)
	}
	attrs := rec["attrs"].(map[string]any)
	if attrs["event.name"] != "operator.notify" || attrs["notify.channel"] != "herdr" {
		t.Fatalf("unexpected attrs: %+v", attrs)
	}
	if _, hasItemAttr := attrs["factory.item.id"]; hasItemAttr {
		t.Fatalf("operator.notify must omit factory.item.id, got %+v", attrs)
	}

	// Restore cwd before running python scripts relative to repo.
	if err := os.Chdir(origWD); err != nil {
		t.Fatal(err)
	}
	validateSpoolWithPython(t, spoolPath)
	logs := runTelemetryOnce(t, fac, "full")
	if len(logs) == 0 || !strings.Contains(strings.Join(logs, "\n"), "operator.notify") {
		t.Fatalf("telemetry.py --once did not export operator.notify: %v", logs)
	}
}

func TestNotify_R6_AC2_ContentBodyOnlyAndCaptureModes(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	marker := "marker-123"
	for _, mode := range []string{"metadata", "full"} {
		fac := t.TempDir()
		if err := Send(Options{
			Factory: fac, Title: "title", Body: marker,
			Now:     func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
			Zone:    time.UTC,
			Herdr:   &herdrtest.Fake{},
			Desktop: &fakeDesktop{},
		}); err != nil {
			t.Fatalf("Send(%s): %v", mode, err)
		}
		rec := readSpoolSingle(t, fac)
		if strings.Contains(rec["body"].(string), marker) {
			t.Fatalf("marker leaked into body: %+v", rec)
		}
		attrsJSON, _ := json.Marshal(rec["attrs"])
		if strings.Contains(string(attrsJSON), marker) {
			t.Fatalf("marker leaked into attrs: %s", attrsJSON)
		}
		content := rec["content"].(map[string]any)
		if content["notify.body"] != marker || len(content) != 1 {
			t.Fatalf("content = %+v, want {notify.body: %q}", content, marker)
		}

		logs := runTelemetryOnce(t, fac, mode)
		joined := strings.Join(logs, "\n")
		if mode == "metadata" && strings.Contains(joined, marker) {
			t.Fatalf("metadata export must omit marker, got:\n%s", joined)
		}
		if mode == "full" && !strings.Contains(joined, marker) {
			t.Fatalf("full export must include marker, got:\n%s", joined)
		}
	}
}

func TestNotify_R6_AC3_EmptyBodyOmitsContentKey(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	for _, tc := range []struct {
		name string
		body string
	}{
		{"omitted", ""},
		{"explicit-empty", ""},
	} {
		fac := t.TempDir()
		if err := Send(Options{
			Factory: fac, Title: "title", Body: tc.body,
			Now:     func() time.Time { return time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC) },
			Zone:    time.UTC,
			Herdr:   &herdrtest.Fake{},
			Desktop: &fakeDesktop{},
		}); err != nil {
			t.Fatalf("Send(%s): %v", tc.name, err)
		}
		spoolPath := filepath.Join(fac, "state", "telemetry", "events.jsonl")
		raw, err := os.ReadFile(spoolPath)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"content"`) {
			t.Fatalf("%s spool line must omit content key: %s", tc.name, string(raw))
		}
		validateSpoolWithPython(t, spoolPath)
	}
}

func TestNotify_R6_AC4_DisabledTelemetryNoOp(t *testing.T) {
	cases := []struct {
		name       string
		factoryEnv string
		setEnv     func(t *testing.T)
	}{
		{
			name:       "endpoint-unset",
			factoryEnv: "ROUND=r7\n",
			setEnv:     func(t *testing.T) {},
		},
		{
			name:       "empty-env-overrides-factory-env",
			factoryEnv: "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\n",
			setEnv: func(t *testing.T) {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
			},
		},
		{
			name:       "sdk-disabled-in-factory-env",
			factoryEnv: "OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318\nOTEL_SDK_DISABLED=TRUE # off\n",
			setEnv:     func(t *testing.T) {},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateNotifyEnv(t)
			t.Setenv("HERDR_ENV", "1")
			tc.setEnv(t)

			// Case A: state/telemetry/ missing -> stays missing.
			fac1 := t.TempDir()
			if err := os.WriteFile(filepath.Join(fac1, "factory.env"), []byte(tc.factoryEnv), 0o644); err != nil {
				t.Fatal(err)
			}
			binDir := filepath.Join(fac1, "bin")
			if err := os.MkdirAll(binDir, 0o755); err != nil {
				t.Fatal(err)
			}
			subMarker := filepath.Join(fac1, "sub-called")
			if err := os.WriteFile(filepath.Join(binDir, "telemetry.py"), []byte("#!/bin/sh\ntouch '"+subMarker+"'\nexit 99\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := Send(Options{
				Factory: fac1, Title: "t", Body: "b",
				Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
			}); err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(fac1, "state", "telemetry")); !os.IsNotExist(err) {
				t.Fatalf("state/telemetry created while disabled")
			}
			if _, err := os.Stat(subMarker); !os.IsNotExist(err) {
				t.Fatalf("telemetry.py subprocess started while disabled")
			}

			// Case B: existing events.jsonl stays unchanged.
			fac2 := t.TempDir()
			if err := os.WriteFile(filepath.Join(fac2, "factory.env"), []byte(tc.factoryEnv), 0o644); err != nil {
				t.Fatal(err)
			}
			telDir := filepath.Join(fac2, "state", "telemetry")
			if err := os.MkdirAll(telDir, 0o755); err != nil {
				t.Fatal(err)
			}
			spoolPath := filepath.Join(telDir, "events.jsonl")
			orig := "{\"existing\":true}\n"
			if err := os.WriteFile(spoolPath, []byte(orig), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := Send(Options{
				Factory: fac2, Title: "t", Body: "b",
				Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
			}); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(spoolPath)
			if err != nil || string(got) != orig {
				t.Fatalf("existing spool file changed: %q, %v", string(got), err)
			}
		})
	}
}

func TestNotify_R6_AC5_SpoolWriteErrorPreservesStdoutAndExitZero(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")

	// Reference disabled run stdout.
	facDisabled := t.TempDir()
	var wantOut bytes.Buffer
	if err := Send(Options{
		Factory: facDisabled, Title: "t", Body: "b",
		Stdout: &wantOut, Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatal(err)
	}

	// Enabled run with a regular file blocking state/telemetry.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	facBroken := t.TempDir()
	if err := os.MkdirAll(filepath.Join(facBroken, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(facBroken, "state", "telemetry"), []byte("blocker"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotOut, gotErr bytes.Buffer
	if err := Send(Options{
		Factory: facBroken, Title: "t", Body: "b",
		Stdout: &gotOut, Stderr: &gotErr,
		Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatalf("Send returned error %v, want nil (exit 0)", err)
	}
	if gotOut.String() != wantOut.String() {
		t.Fatalf("stdout = %q, want byte-identical %q", gotOut.String(), wantOut.String())
	}
	errLines := strings.Split(strings.TrimSuffix(gotErr.String(), "\n"), "\n")
	if len(errLines) != 1 || !strings.Contains(errLines[0], "state/telemetry") {
		t.Fatalf("stderr = %q, want 1 line naming state/telemetry", gotErr.String())
	}
	if strings.Contains(gotErr.String(), "Traceback") || strings.Contains(gotErr.String(), "goroutine") {
		t.Fatalf("stderr contains stack trace: %q", gotErr.String())
	}
}
