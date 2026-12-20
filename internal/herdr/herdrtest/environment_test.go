package herdrtest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCoreIsolatedProcessEnvironment(t *testing.T) {
	// Exercise the same process setup as TestMain without changing any
	// environment of the parent test process.
	if root := os.Getenv("TEST_CORE_GUARD_ROOT"); root != "" {
		if err := isolate(root); err != nil {
			t.Fatal(err)
		}
		for _, kv := range os.Environ() {
			if strings.Contains(kv, "host-marker") {
				t.Fatalf("host setting survived: %s", strings.SplitN(kv, "=", 2)[0])
			}
		}
		for _, key := range []string{"HOME", "XDG_STATE_HOME", "XDG_CONFIG_HOME", "XDG_RUNTIME_DIR", "LOCK_DIR", "HC_SOCKET"} {
			if !strings.HasPrefix(os.Getenv(key), root+"/") {
				t.Fatalf("%s is not private", key)
			}
		}
		if os.Getenv("HC_SESSION") != filepath.Base(root) || os.Getenv("FACTORY_NOTIFY_SILENT") != "1" {
			t.Fatal("unisolated session or notifications")
		}
		for _, name := range guarded {
			cmd := exec.Command(name)
			if cmd.Path != filepath.Join(root, "guard", name) {
				t.Fatalf("%s resolved outside guard", name)
			}
			if out, err := cmd.CombinedOutput(); err == nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != 97 || !strings.Contains(string(out), "no test double") {
				t.Fatalf("%s guard: %v %s", name, err, out)
			}
		}
		return
	}
	later := t.TempDir()
	if err := os.WriteFile(filepath.Join(later, "hc"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		cmd := exec.Command(os.Args[0], "-test.run=^TestCoreIsolatedProcessEnvironment$")
		cmd.Env = append(os.Environ(), "TEST_CORE_GUARD_ROOT="+t.TempDir(), "PATH="+later)
		for _, k := range []string{"HC_SOCKET", "HC_SESSION", "HC_TERMINAL_SOCKET", "HC_TERMINAL_ID", "HC_UNKNOWN", "FACTORY_LAUNCH_ID", "HERDR_ENV", "HERDR_PANE_ID", "HERDR_WORKSPACE_ID", "OTEL_EXPORTER_OTLP_HEADERS", "OTEL_EXPORTER_OTLP_ENDPOINT", "FACTORY_OTEL_CAPTURE", "PI_CODING_AGENT_DIR", "CLAUDE_CONFIG_DIR"} {
			cmd.Env = append(cmd.Env, k+"=host-marker")
		}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("isolation child: %v %s", err, out)
		}
	}
}
