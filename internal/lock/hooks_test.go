package lock

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeHook(t *testing.T, fac, res, kind, body string) {
	t.Helper()
	dir := filepath.Join(fac, "hooks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, res+"."+kind+".sh"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLock_R3_AC1_PostOwedOrder(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	seenFile := filepath.Join(t.TempDir(), "seen")

	// 1. Pre hook observes post-owed before its first command.
	writeHook(t, fac, "withpre", "pre", `if [ -e "$LOCK/post-owed" ]; then echo YES > "`+seenFile+`"; else echo NO > "`+seenFile+`"; fi`+"\n")
	var errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "withpre",
		Cwd:      fac,
		Stderr:   &errOut,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("withpre code=%d stderr=%q", code, errOut.String())
	}
	if strings.TrimSpace(readFileString(seenFile)) != "YES" {
		t.Fatalf("pre hook saw post-owed = %q, want YES", readFileString(seenFile))
	}

	// 2. Post-only resource also creates post-owed.
	writeHook(t, fac, "postonly", "post", "true\n")
	var out bytes.Buffer
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "postonly",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `if [ -e "$LOCK_STATE/../post-owed" ]; then echo YES; else echo NO; fi`},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "YES" {
		t.Fatalf("postonly: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}

	// 3. Plain resource without hooks does NOT create post-owed.
	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "nohooks",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `if [ -e "$LOCK_STATE/../post-owed" ]; then echo YES; else echo NO; fi`},
	})
	if code != 0 || strings.TrimSpace(out.String()) != "NO" {
		t.Fatalf("nohooks: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func TestLock_R3_AC2_SingleShellEnvAndHooks(t *testing.T) {
	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)

	// Configure factory.env with non-OTel product setting, OTel endpoint, and a malicious ROOT override.
	mockEngine := filepath.Join(t.TempDir(), "mock-engine")
	tagStore := filepath.Join(t.TempDir(), "tags.db")
	if err := os.WriteFile(tagStore, []byte("localhost/app:latest img-orig-1\nlocalhost/backend:latest img-orig-2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	engineScript := `#!/usr/bin/env bash
set -euo pipefail
store="` + tagStore + `"
if [ "$1" = image ] && [ "$2" = inspect ]; then
  awk -v img="$3" '$1 == img { print $2 }' "$store"
elif [ "$1" = tag ]; then
  id="$2"; name="$3"
  awk -v img="$name" -v id="$id" 'BEGIN{found=0} $1==img {print img, id; found=1; next} {print} END{if(!found) print img, id}' "$store" > "$store.tmp"
  mv "$store.tmp" "$store"
fi
`
	if err := os.WriteFile(mockEngine, []byte(engineScript), 0o755); err != nil {
		t.Fatal(err)
	}
	envContent := "LOCK_DIR=\"" + lockDir + "\"\n" +
		"PRODUCT_VAR=\"from-factory-env\"\n" +
		"CONTAINER_ENGINE=\"" + mockEngine + "\"\n" +
		"OTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n" +
		"ROOT=\"/evil/root\"\n"
	if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// Explicitly empty env OTEL_EXPORTER_OTLP_ENDPOINT must NOT be overwritten by factory.env.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")

	// 1. LOCK_STATE hooks (hooks/README.md container-tag example) + exported var + stdin + _WL_* unset.
	writeHook(t, fac, "e2e", "pre", `
export FROM_PRE="$PRODUCT_VAR"
export PRE_OTEL="${OTEL_EXPORTER_OTLP_ENDPOINT}"
export PRE_ROOT="$ROOT"
export PRE_WL="${_WL_ROOT:-unset}"
engine="${CONTAINER_ENGINE:-docker}"
echo "$engine" > "$LOCK_STATE/engine"
for image in localhost/app:latest localhost/backend:latest; do
  if id=$("$engine" image inspect "$image" --format '{{.Id}}' 2>/dev/null); then
    echo "$image $id" >> "$LOCK_STATE/tags"
  fi
done
`)
	writeHook(t, fac, "e2e", "post", `
engine=$(cat "$LOCK_STATE/engine" 2>/dev/null || echo docker)
failed=0
if [ -f "$LOCK_STATE/tags" ]; then
  while read -r name id; do
    "$engine" tag "$id" "$name" 2>/dev/null || failed=1
  done < "$LOCK_STATE/tags"
fi
[ "$failed" = 0 ]
`)

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "e2e",
		Cwd:      fac,
		Stdin:    strings.NewReader("stdin-data\n"),
		Stdout:   &out,
		Stderr:   &errOut,
		Command: []string{"sh", "-c", `
read -r line
"$1" tag img-branch-1 localhost/app:latest
printf '%s|%s|%s|%s|%s\n' "$FROM_PRE" "$PRE_OTEL" "$PRE_ROOT" "$PRE_WL" "$line"
`, "sh", mockEngine},
	})
	if code != 0 {
		t.Fatalf("e2e code=%d stderr=%q", code, errOut.String())
	}
	absFac, _ := filepath.Abs(fac)
	wantOut := "from-factory-env||" + absFac + "|unset|stdin-data\n"
	if out.String() != wantOut {
		t.Fatalf("e2e stdout = %q, want %q", out.String(), wantOut)
	}
	// Shared tag store must have been restored by post hook.
	if got := readFileString(tagStore); !strings.Contains(got, "localhost/app:latest img-orig-1") {
		t.Fatalf("post hook did not restore container tag:\n%s", got)
	}

	// 2. Legacy non-exported shell variable hooks (SAVED=$(mktemp)).
	shared := filepath.Join(t.TempDir(), "shared")
	if err := os.WriteFile(shared, []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeHook(t, fac, "old", "pre", `SAVED=$(mktemp); cp "`+shared+`" "$SAVED"`+"\n")
	writeHook(t, fac, "old", "post", `cp "$SAVED" "`+shared+`"; rm -f "$SAVED"`+"\n")

	out.Reset()
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "old",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `echo branch > "$1"`, "sh", shared},
	})
	if code != 0 {
		t.Fatalf("old hook code=%d stderr=%q", code, errOut.String())
	}
	if strings.TrimSpace(readFileString(shared)) != "main" {
		t.Fatalf("legacy non-exported hook did not restore shared state: %q", readFileString(shared))
	}
}

func TestLock_R3_AC3_ReadonlyGuard(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	precious := filepath.Join(t.TempDir(), "precious")
	if err := os.MkdirAll(precious, 0o755); err != nil {
		t.Fatal(err)
	}

	writeHook(t, fac, "names", "pre", "LOCK=\""+precious+"\"\ntrue\n")

	var errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "names",
		Cwd:      fac,
		Stderr:   &errOut,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	if !dirExists(precious) {
		t.Fatal("precious directory was removed!")
	}
	if fileExists(filepath.Join(lockDir, "names.lock")) {
		t.Fatal("names.lock was not removed")
	}

	// Match localized bash readonly message just like tests/with-lock.test.sh:855.
	roRaw, _ := exec.Command("bash", "-c", "readonly _ro=1; _ro=2").CombinedOutput()
	roMsg := strings.TrimSpace(string(roRaw))
	if idx := strings.LastIndex(roMsg, "_ro: "); idx >= 0 {
		roMsg = roMsg[idx+len("_ro: "):]
	}
	if roMsg == "" || !strings.Contains(errOut.String(), "LOCK: "+roMsg) {
		t.Fatalf("stderr did not contain readonly refusal %q:\n%s", "LOCK: "+roMsg, errOut.String())
	}
}

func TestLock_R3_AC4_PreHookFailure(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. Failing pre hook + succeeding post hook -> exit 70, command skipped, post ran, lock released.
	t.Run("post-ok", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		cmdMarker := filepath.Join(t.TempDir(), "cmd-ran")
		postMarker := filepath.Join(t.TempDir(), "post-ran")

		writeHook(t, fac, "prefail", "pre", "false\n")
		writeHook(t, fac, "prefail", "post", `echo ran > "`+postMarker+`"`+"\n")

		var errOut bytes.Buffer
		code := Execute(Options{
			Factory:  fac,
			Resource: "prefail",
			Cwd:      fac,
			Stderr:   &errOut,
			Command:  []string{"sh", "-c", `touch "$1"`, "sh", cmdMarker},
		})
		if code != 70 {
			t.Fatalf("code=%d, want 70 (stderr=%q)", code, errOut.String())
		}
		if !strings.Contains(errOut.String(), "with-lock: the pre hook of prefail failed") {
			t.Errorf("stderr missing pre-hook failure message: %q", errOut.String())
		}
		if fileExists(cmdMarker) {
			t.Fatal("command ran despite pre hook failure")
		}
		if !fileExists(postMarker) {
			t.Fatal("post hook did not run after pre hook failure")
		}
		if fileExists(filepath.Join(lockDir, "prefail.lock")) || fileExists(filepath.Join(lockDir, "prefail.dirty")) {
			t.Fatal("lock or dirty left behind when post hook succeeded")
		}
	})

	// 2. Failing pre hook + failing post hook -> exit 70, marked dirty.
	t.Run("post-fail", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "bothfail", "pre", "false\n")
		writeHook(t, fac, "bothfail", "post", "return 4\n")

		var errOut bytes.Buffer
		code := Execute(Options{
			Factory:  fac,
			Resource: "bothfail",
			Cwd:      fac,
			Notify:   func(string, string) {},
			Stderr:   &errOut,
			Command:  []string{"true"},
		})
		if code != 70 {
			t.Fatalf("code=%d, want 70 (stderr=%q)", code, errOut.String())
		}
		if !fileExists(filepath.Join(lockDir, "bothfail.dirty")) {
			t.Fatal("expected dirty mark when post hook failed")
		}
		if !fileExists(filepath.Join(lockDir, "bothfail.lock", "post-owed")) {
			t.Fatal("expected post-owed to remain intact")
		}
	})

	// 3. Pre hook calling exit directly -> fail-closed exit 70 and marked dirty.
	t.Run("pre-calls-exit", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "preexit", "pre", "exit 5\n")

		var errOut bytes.Buffer
		code := Execute(Options{
			Factory:  fac,
			Resource: "preexit",
			Cwd:      fac,
			Notify:   func(string, string) {},
			Stderr:   &errOut,
			Command:  []string{"true"},
		})
		if code != 70 {
			t.Fatalf("code=%d, want 70 (stderr=%q)", code, errOut.String())
		}
		if !fileExists(filepath.Join(lockDir, "preexit.dirty")) {
			t.Fatal("expected dirty mark when pre hook called exit")
		}
	})
}

func TestLock_R3_AC5_PostHookSuccess(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	writeHook(t, fac, "okhooks", "pre", `echo saved > "$LOCK_STATE/item"`+"\n")
	writeHook(t, fac, "okhooks", "post", `test "$(cat "$LOCK_STATE/item")" = saved`+"\n")

	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "okhooks",
		Cwd:      fac,
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", "echo cmd-out"},
	})
	if code != 0 || out.String() != "cmd-out\n" {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(errOut.String(), "with-lock: okhooks released") {
		t.Errorf("stderr missing released notice: %q", errOut.String())
	}
	if fileExists(filepath.Join(lockDir, "okhooks.lock")) || fileExists(filepath.Join(lockDir, "okhooks.dirty")) {
		t.Fatal("lock or dirty remains after successful post hook")
	}
}

func TestLock_R3_AC6_PostHookFailure(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	writeHook(t, fac, "pf", "post", "return 3\n")

	var notified int
	var errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "pf",
		Cwd:      fac,
		Notify:   func(string, string) { notified++ },
		Stderr:   &errOut,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("failing post hook must preserve command exit 0, got %d", code)
	}
	if !strings.Contains(errOut.String(), "with-lock: the post hook of pf failed") {
		t.Errorf("stderr missing post-hook failure line: %q", errOut.String())
	}
	dirtyRaw := readFileString(filepath.Join(lockDir, "pf.dirty"))
	if !strings.Contains(dirtyRaw, "its post hook failed with status 3") {
		t.Errorf("dirty mark missing status 3: %q", dirtyRaw)
	}
	if !fileExists(filepath.Join(lockDir, "pf.lock", "post-owed")) {
		t.Fatal("post-owed was removed on post hook failure")
	}
	if notified != 1 {
		t.Errorf("notified = %d, want 1", notified)
	}
	inc := readFileString(filepath.Join(lockDir, "incidents.log"))
	if !strings.Contains(inc, "\tpf\tdirty\tits post hook failed with status 3") {
		t.Errorf("incidents.log missing dirty entry: %q", inc)
	}

	// Next call exits 76 without running its command.
	marker := filepath.Join(t.TempDir(), "should-not-run")
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "pf",
		Cwd:      fac,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `touch "$1"`, "sh", marker},
	})
	if code != 76 || fileExists(marker) {
		t.Fatalf("subsequent call after dirty: code=%d marker=%v stderr=%q", code, fileExists(marker), errOut.String())
	}

	// Non-zero command status (7) is also preserved when post hook fails.
	writeHook(t, fac, "pf7", "post", "return 2\n")
	code = Execute(Options{
		Factory:  fac,
		Resource: "pf7",
		Cwd:      fac,
		Notify:   func(string, string) {},
		Command:  []string{"sh", "-c", "exit 7"},
	})
	if code != 7 {
		t.Fatalf("failing post hook must preserve command exit 7, got %d", code)
	}
}
