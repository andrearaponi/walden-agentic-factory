package lock

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

func seedDeadPostOwed(t *testing.T, lockDir, res, holderFac string, deadPID int) string {
	t.Helper()
	lp := filepath.Join(lockDir, res+".lock")
	if err := os.MkdirAll(filepath.Join(lp, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	owner := fmt.Sprintf("%d 2026-12-10T12:00:00Z %s cmd\n", deadPID, holderFac)
	if err := os.WriteFile(filepath.Join(lp, "owner"), []byte(owner), 0o644); err != nil {
		t.Fatal(err)
	}
	if holderFac != "" {
		if err := os.WriteFile(filepath.Join(lp, "root"), []byte(holderFac+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lp, "post-owed"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return lp
}

func TestLock_R6_AC1_DirtyRefusalAndStatusAttention(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	// Minimal team.tsv and board/events.jsonl for status.Read.
	if err := os.WriteFile(filepath.Join(fac, "team.tsv"), []byte("wf-impl\timplementer\tpi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fac, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	openData, _ := json.Marshal(map[string]any{"format": 1, "round": "wf-r7", "version": "0.6.0"})
	openEv, _ := json.Marshal(board.Event{Seq: 1, At: "2026-12-10T10:00:00.000Z", Actor: "factory", Type: "log.opened", Data: openData})
	if err := os.WriteFile(filepath.Join(fac, "board", "events.jsonl"), append(openEv, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}

	lp := seedDeadPostOwed(t, lockDir, "killed", fac, 99001)
	if err := os.WriteFile(filepath.Join(lp, "state", "saved"), []byte("val\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	marker := filepath.Join(t.TempDir(), "ran")
	var errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac,
		Resource: "killed",
		Cwd:      fac,
		PIDAlive: func(int) bool { return false },
		Notify:   func(string, string) {},
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `touch "$1"`, "sh", marker},
	})
	if code != 76 || fileExists(marker) {
		t.Fatalf("first call on dead post-owed: code=%d marker=%v stderr=%q", code, fileExists(marker), errOut.String())
	}
	if !strings.Contains(errOut.String(), "killed was left dirty:") || !strings.Contains(errOut.String(), "with-lock: killed is dirty: the command was not run") {
		t.Fatalf("unexpected stderr:\n%s", errOut.String())
	}
	dirtyRaw := readFileString(filepath.Join(lockDir, "killed.dirty"))
	if !strings.Contains(dirtyRaw, "bin/factory lock killed --recover") || !strings.Contains(dirtyRaw, "bin/factory lock killed --clear") {
		t.Fatalf("dirty mark missing factory lock instructions:\n%s", dirtyRaw)
	}
	if !fileExists(filepath.Join(lp, "owner")) || !fileExists(filepath.Join(lp, "state", "saved")) {
		t.Fatal("dead lock owner or state was removed when marked dirty")
	}

	// Subsequent call also exits 76 without running command.
	errOut.Reset()
	code = Execute(Options{
		Factory:  fac,
		Resource: "killed",
		Cwd:      fac,
		Stderr:   &errOut,
		Command:  []string{"sh", "-c", `touch "$1"`, "sh", marker},
	})
	if code != 76 || fileExists(marker) {
		t.Fatalf("second call on dirty resource: code=%d marker=%v", code, fileExists(marker))
	}

	// factory status reports killed as dirty under Attention.
	st, err := status.Read(context.Background(), fac, status.Options{Herdr: herdrtest.NewCore("one")})
	if err != nil {
		t.Fatalf("status.Read: %v", err)
	}
	foundRes := false
	for _, r := range st.Data.Resources {
		if r.Name == "killed" && r.State == "dirty" {
			foundRes = true
		}
	}
	if !foundRes {
		t.Errorf("status.Read missing dirty resource killed: %+v", st.Data.Resources)
	}
	foundAttn := false
	for _, a := range st.Data.Attention {
		if strings.Contains(a, "killed") && strings.Contains(a, "dirty") {
			foundAttn = true
		}
	}
	if !foundAttn {
		t.Errorf("status.Read Attention missing dirty notice for killed: %v", st.Data.Attention)
	}
}

func TestLock_R6_AC2_AtomicDirtyMarkConcurrency(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	seedDeadPostOwed(t, lockDir, "race", fac, 99002)

	const callers = 8
	var notifyCount atomic.Int32
	var gotTitle, gotBody string
	var notifyMu sync.Mutex

	startCh := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			<-startCh
			var out, errOut bytes.Buffer
			code := Execute(Options{
				Factory:  fac,
				Resource: "race",
				Cwd:      fac,
				PID:      71000 + id,
				PIDAlive: func(p int) bool { return p >= 71000 && p < 71000+callers },
				Notify: func(title, body string) {
					notifyCount.Add(1)
					notifyMu.Lock()
					gotTitle, gotBody = title, body
					notifyMu.Unlock()
				},
				Stdout:  &out,
				Stderr:  &errOut,
				Command: []string{"true"},
			})
			if code != 76 {
				t.Errorf("caller %d code = %d, want 76 (stderr=%q)", id, code, errOut.String())
			}
			if out.Len() != 0 {
				t.Errorf("caller %d wrote stdout: %q", id, out.String())
			}
		}(i)
	}
	close(startCh)
	wg.Wait()

	if notifyCount.Load() != 1 {
		t.Fatalf("Notify called %d times, want 1", notifyCount.Load())
	}
	if gotTitle != "race is dirty" || !strings.Contains(gotBody, "Nobody can use it until it is recovered or cleared.") {
		t.Fatalf("Notify args = (%q, %q)", gotTitle, gotBody)
	}

	// Zero leftover .race.dirty.* staging files.
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".race.dirty.") {
			t.Errorf("leftover staging file: %s", e.Name())
		}
	}

	// Exactly one dirty incident line.
	incLines := strings.Split(strings.TrimSpace(readFileString(filepath.Join(lockDir, "incidents.log"))), "\n")
	if len(incLines) != 1 || !strings.Contains(incLines[0], "\trace\tdirty\t") {
		t.Fatalf("incidents.log = %v, want 1 dirty line", incLines)
	}

	// Failing/noisy default notify.sh does not alter exit status 76 or stdout.
	lockDir2 := t.TempDir()
	fac2 := makeTestFactory(t, lockDir2)
	if err := os.MkdirAll(filepath.Join(fac2, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	noisyNotify := filepath.Join(fac2, "bin", "notify.sh")
	if err := os.WriteFile(noisyNotify, []byte("#!/usr/bin/env bash\necho NOISY_OUT\necho NOISY_ERR >&2\nexit 9\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	seedDeadPostOwed(t, lockDir2, "noisy", fac2, 99003)
	var out, errOut bytes.Buffer
	code := Execute(Options{
		Factory:  fac2,
		Resource: "noisy",
		Cwd:      fac2,
		PIDAlive: func(int) bool { return false },
		Stdout:   &out,
		Stderr:   &errOut,
		Command:  []string{"true"},
	})
	if code != 76 || out.Len() != 0 || strings.Contains(errOut.String(), "NOISY") {
		t.Fatalf("noisy notify leaked: code=%d stdout=%q stderr=%q", code, out.String(), errOut.String())
	}
}

func TestLock_R6_AC4_RecoverHappyPath(t *testing.T) {
	lockDir := t.TempDir()
	holderFac := makeTestFactory(t, lockDir)
	callerFac := makeTestFactory(t, lockDir)

	// Configure hooks/README.md container-tag example in holderFac, and verify OTel env preservation.
	tagStore := filepath.Join(t.TempDir(), "tags.db")
	if err := os.WriteFile(tagStore, []byte("localhost/app:latest img-branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mockEngine := filepath.Join(t.TempDir(), "mock-engine")
	engineScript := `#!/usr/bin/env bash
set -euo pipefail
store="` + tagStore + `"
if [ "$1" = tag ]; then
  echo "$3 $2" > "$store"
fi
`
	if err := os.WriteFile(mockEngine, []byte(engineScript), 0o755); err != nil {
		t.Fatal(err)
	}
	envContent := "LOCK_DIR=\"" + lockDir + "\"\nOTEL_EXPORTER_OTLP_ENDPOINT=\"http://127.0.0.1:4318\"\n"
	if err := os.WriteFile(filepath.Join(holderFac, "factory.env"), []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")

	otelSeen := filepath.Join(t.TempDir(), "otel-seen")
	writeHook(t, holderFac, "e2e", "post", `
printf '[%s]' "${OTEL_EXPORTER_OTLP_ENDPOINT}" > "`+otelSeen+`"
engine=$(cat "$LOCK_STATE/engine")
while read -r name id; do
  "$engine" tag "$id" "$name"
done < "$LOCK_STATE/tags"
`)

	lp := seedDeadPostOwed(t, lockDir, "e2e", holderFac, 99010)
	if err := os.WriteFile(filepath.Join(lp, "state", "engine"), []byte(mockEngine+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lp, "state", "tags"), []byte("localhost/app:latest img-orig\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, "e2e.dirty"), []byte("2026-12-10T12:00:00Z e2e was left dirty: killed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Run --recover from a DIFFERENT factory sharing LOCK_DIR: must use holderFac's post hook!
	var errOut bytes.Buffer
	code := Execute(Options{
		Factory:  callerFac,
		Resource: "e2e",
		Mode:     ModeRecover,
		Cwd:      callerFac,
		PIDAlive: func(int) bool { return false },
		Stderr:   &errOut,
	})
	if code != 0 {
		t.Fatalf("--recover code=%d, want 0 (stderr=%q)", code, errOut.String())
	}
	if strings.TrimSpace(readFileString(tagStore)) != "localhost/app:latest img-orig" {
		t.Fatalf("tagStore not restored: %q", readFileString(tagStore))
	}
	if readFileString(otelSeen) != "[]" {
		t.Fatalf("empty env OTEL_EXPORTER_OTLP_ENDPOINT was overwritten during --recover: %q", readFileString(otelSeen))
	}
	if fileExists(filepath.Join(lockDir, "e2e.dirty")) || fileExists(lp) {
		t.Fatal(".dirty or .lock still exists after --recover")
	}
	inc := readFileString(filepath.Join(lockDir, "incidents.log"))
	if !strings.Contains(inc, "\te2e\trecovered\t") {
		t.Errorf("incidents.log missing recovered line: %q", inc)
	}

	// Subsequent run succeeds.
	code = Execute(Options{
		Factory:  callerFac,
		Resource: "e2e",
		Cwd:      callerFac,
		Command:  []string{"true"},
	})
	if code != 0 {
		t.Fatalf("subsequent run after --recover exited %d", code)
	}
}

func TestLock_R6_AC5_RecoverRefusals(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. Not dirty.
	t.Run("not-dirty", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		var errOut bytes.Buffer
		code := Execute(Options{Factory: fac, Resource: "clean", Mode: ModeRecover, Cwd: fac, Stderr: &errOut})
		if code != 1 || !strings.Contains(errOut.String(), "not dirty") || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q inc=%v", code, errOut.String(), fileExists(filepath.Join(lockDir, "incidents.log")))
		}
	})

	// 2. Holder PID still running.
	t.Run("holder-alive", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedDeadPostOwed(t, lockDir, "live", fac, 88001)
		_ = os.WriteFile(filepath.Join(lockDir, "live.dirty"), []byte("dirty\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "live", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
			PIDAlive: func(p int) bool { return p == 88001 },
		})
		if code != 1 || !fileExists(filepath.Join(lockDir, "live.dirty")) || !dirExists(lp) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})

	// 3. Recorded command process group still running.
	t.Run("group-alive", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedDeadPostOwed(t, lockDir, "grp", fac, 88002)
		_ = os.WriteFile(filepath.Join(lp, "group"), []byte("88099\n"), 0o644)
		_ = os.WriteFile(filepath.Join(lockDir, "grp.dirty"), []byte("dirty\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "grp", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
			PIDAlive:  func(int) bool { return false },
			PGIDAlive: func(g int) bool { return g == 88099 },
		})
		if code != 1 || !strings.Contains(errOut.String(), "process group 88099") || !fileExists(filepath.Join(lockDir, "grp.dirty")) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})

	// 4. Missing root file.
	t.Run("missing-root", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedDeadPostOwed(t, lockDir, "noroot", "", 88003)
		_ = os.WriteFile(filepath.Join(lockDir, "noroot.dirty"), []byte("dirty\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "noroot", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
			PIDAlive: func(int) bool { return false },
		})
		if code != 1 || !strings.Contains(errOut.String(), "no post hook") || !fileExists(filepath.Join(lockDir, "noroot.dirty")) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})

	// 5. Missing post hook in holder factory.
	t.Run("missing-post", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		seedDeadPostOwed(t, lockDir, "nopost", fac, 88004)
		_ = os.WriteFile(filepath.Join(lockDir, "nopost.dirty"), []byte("dirty\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "nopost", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
			PIDAlive: func(int) bool { return false },
		})
		if code != 1 || !strings.Contains(errOut.String(), "no post hook") || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})

	// 6. Empty LOCK_STATE (legacy hooks that saved nothing there).
	t.Run("empty-lock-state", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		writeHook(t, fac, "old", "post", "true\n")
		seedDeadPostOwed(t, lockDir, "old", fac, 88005)
		_ = os.WriteFile(filepath.Join(lockDir, "old.dirty"), []byte("dirty\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "old", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
			PIDAlive: func(int) bool { return false },
		})
		if code != 1 || !strings.Contains(errOut.String(), "LOCK_STATE") || !fileExists(filepath.Join(lockDir, "old.dirty")) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})
}

func TestLock_R6_AC6_RecoverPostHookFails(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)
	writeHook(t, fac, "rfail", "post", "return 2\n")
	lp := seedDeadPostOwed(t, lockDir, "rfail", fac, 88010)
	_ = os.WriteFile(filepath.Join(lp, "state", "x"), []byte("1\n"), 0o644)
	dirtyPath := filepath.Join(lockDir, "rfail.dirty")
	_ = os.WriteFile(dirtyPath, []byte("dirty\n"), 0o644)

	var errOut bytes.Buffer
	code := Execute(Options{
		Factory: fac, Resource: "rfail", Mode: ModeRecover, Cwd: fac, Stderr: &errOut,
		PIDAlive: func(int) bool { return false },
	})
	if code != 1 {
		t.Fatalf("code=%d, want 1", code)
	}
	if !fileExists(dirtyPath) || !dirExists(lp) {
		t.Fatal(".dirty or .lock was removed when recovery post hook failed")
	}
	if !strings.Contains(errOut.String(), "failed again: it stays dirty") {
		t.Errorf("stderr = %q", errOut.String())
	}
	inc := readFileString(filepath.Join(lockDir, "incidents.log"))
	if !strings.Contains(inc, "\trfail\trecover-failed\t") {
		t.Errorf("incidents.log missing recover-failed: %q", inc)
	}
}

func TestLock_R6_AC7_ClearFreeDirtyAndDead(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	lockDir := t.TempDir()
	fac := makeTestFactory(t, lockDir)

	// 1. Free resource -> exit 0, no incident.
	var errOut bytes.Buffer
	code := Execute(Options{Factory: fac, Resource: "free", Mode: ModeClear, Cwd: fac, Stderr: &errOut})
	if code != 0 || !strings.Contains(errOut.String(), "is free: nothing to clear") || fileExists(filepath.Join(lockDir, "incidents.log")) {
		t.Fatalf("clear free: code=%d stderr=%q inc=%v", code, errOut.String(), fileExists(filepath.Join(lockDir, "incidents.log")))
	}

	// 2. Dirty resource -> removes .dirty and .lock, appends cleared incident, exits 0.
	lp := seedDeadPostOwed(t, lockDir, "dirtyres", fac, 88020)
	dirtyPath := filepath.Join(lockDir, "dirtyres.dirty")
	_ = os.WriteFile(dirtyPath, []byte("dirty\n"), 0o644)
	errOut.Reset()
	code = Execute(Options{
		Factory: fac, Resource: "dirtyres", Mode: ModeClear, Cwd: fac, Stderr: &errOut,
		PIDAlive: func(int) bool { return false },
	})
	if code != 0 || fileExists(dirtyPath) || dirExists(lp) {
		t.Fatalf("clear dirty: code=%d dirty=%v lock=%v stderr=%q", code, fileExists(dirtyPath), dirExists(lp), errOut.String())
	}
	if !strings.Contains(readFileString(filepath.Join(lockDir, "incidents.log")), "\tdirtyres\tcleared\t") {
		t.Fatalf("incidents.log missing cleared line: %q", readFileString(filepath.Join(lockDir, "incidents.log")))
	}

	// 3. Dead lock without .dirty -> removes .lock, appends cleared incident, exits 0.
	lp2 := seedDeadPostOwed(t, lockDir, "deadres", fac, 88021)
	errOut.Reset()
	code = Execute(Options{
		Factory: fac, Resource: "deadres", Mode: ModeClear, Cwd: fac, Stderr: &errOut,
		PIDAlive: func(int) bool { return false },
	})
	if code != 0 || dirExists(lp2) {
		t.Fatalf("clear dead lock: code=%d lock=%v stderr=%q", code, dirExists(lp2), errOut.String())
	}
	if !strings.Contains(readFileString(filepath.Join(lockDir, "incidents.log")), "\tdeadres\tcleared\t") {
		t.Fatalf("incidents.log missing second cleared line")
	}
}

func TestLock_R6_AC8_ClearRefusesLiveHolderOrGroup(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "true")

	// 1. Live holder PID.
	t.Run("live-pid", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "liveclear", 88030, fac)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "liveclear", Mode: ModeClear, Cwd: fac, Stderr: &errOut,
			PIDAlive: func(p int) bool { return p == 88030 },
		})
		if code != 1 || !strings.Contains(errOut.String(), "88030") || !fileExists(filepath.Join(lp, "owner")) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})

	// 2. Live orphaned process group.
	t.Run("live-pgid", func(t *testing.T) {
		lockDir := t.TempDir()
		fac := makeTestFactory(t, lockDir)
		lp := seedHeldLock(t, lockDir, "grpclear", 88031, fac)
		_ = os.WriteFile(filepath.Join(lp, "group"), []byte("88098\n"), 0o644)
		var errOut bytes.Buffer
		code := Execute(Options{
			Factory: fac, Resource: "grpclear", Mode: ModeClear, Cwd: fac, Stderr: &errOut,
			PIDAlive:  func(int) bool { return false },
			PGIDAlive: func(g int) bool { return g == 88098 },
		})
		if code != 1 || !strings.Contains(errOut.String(), "process group 88098") || !fileExists(filepath.Join(lp, "owner")) || fileExists(filepath.Join(lockDir, "incidents.log")) {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	})
}
