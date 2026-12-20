package herdrtest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// RunIsolated is for TestMain in packages that run the CLI. Install guards
// before any LookPath, including lookups made by a compiled factory child.
// A test can prepend its own fakes. Without them a runtime call fails.
func RunIsolated(m *testing.M) int {
	root, err := os.MkdirTemp("", "factory-guard-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(root)
	if err := isolate(root); err != nil {
		panic(err)
	}
	return m.Run()
}

var guarded = []string{"hc", "herdr", "herdr-core", "herdr-app", "pi", "claude", "osascript", "notify-send"}

func isolate(root string) error {
	// Changing HOME must not rebuild the Go standard library for every
	// binary fixture. The build cache is not an agent/session directory.
	if os.Getenv("GOCACHE") == "" {
		if cache, err := os.UserCacheDir(); err == nil {
			if err := os.Setenv("GOCACHE", filepath.Join(cache, "go-build")); err != nil {
				return err
			}
		}
	}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "HC_") || strings.HasPrefix(key, "HERDR_") ||
			strings.HasPrefix(key, "OTEL_") || key == "FACTORY_LAUNCH_ID" ||
			key == "FACTORY_OTEL_CAPTURE" || key == "CLAUDE_CONFIG_DIR" || key == "PI_CODING_AGENT_DIR" {
			if err := os.Unsetenv(key); err != nil {
				return err
			}
		}
	}

	dirs := map[string]string{
		"HOME": "home", "XDG_CONFIG_HOME": "config", "XDG_STATE_HOME": "state",
		"XDG_RUNTIME_DIR": "run", "XDG_CACHE_HOME": "cache", "XDG_DATA_HOME": "data", "LOCK_DIR": "locks",
	}
	for key, sub := range dirs {
		path := filepath.Join(root, sub)
		if err := os.MkdirAll(path, 0700); err != nil {
			return err
		}
		if err := os.Setenv(key, path); err != nil {
			return err
		}
	}
	bin := filepath.Join(root, "guard")
	if err := os.Mkdir(bin, 0700); err != nil {
		return err
	}
	for _, name := range guarded {
		body := fmt.Sprintf("#!/bin/sh\necho 'no test double for %s' >&2\nexit 97\n", name)
		if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0700); err != nil {
			return err
		}
	}
	for key, value := range map[string]string{
		"PATH":       bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HC_SESSION": filepath.Base(root), "HC_SOCKET": filepath.Join(root, "run", "fake.sock"),
		"FACTORY_NOTIFY_SILENT": "1", "NO_PROXY": "127.0.0.1,localhost", "no_proxy": "127.0.0.1,localhost",
	} {
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return nil
}
