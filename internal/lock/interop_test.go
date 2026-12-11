package lock

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLock_R4_AC10_Interop050(t *testing.T) {
	// Compile ./cmd/factory into t.TempDir() so real 0.6.0 binary runs alongside frozen 0.5.0 script.
	binDir := t.TempDir()
	factoryBin := filepath.Join(binDir, "factory")
	build := exec.Command("go", "build", "-o", factoryBin, "../../cmd/factory")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory: %v\n%s", err, out)
	}

	fixture050 := filepath.Join("testdata", "with-lock-0.5.0.sh")
	scriptBytes, err := os.ReadFile(fixture050)
	if err != nil {
		t.Fatalf("read 0.5.0 fixture: %v", err)
	}

	lockDir := t.TempDir()
	fac050 := makeTestFactory(t, lockDir)
	fac060 := makeTestFactory(t, lockDir)
	if err := os.MkdirAll(filepath.Join(fac050, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	script050 := filepath.Join(fac050, "bin", "with-lock.sh")
	if err := os.WriteFile(script050, scriptBytes, 0o755); err != nil {
		t.Fatal(err)
	}

	cleanEnv := func() []string {
		base := os.Environ()
		out := make([]string, 0, len(base)+3)
		for _, kv := range base {
			if strings.HasPrefix(kv, "OTEL_") || strings.HasPrefix(kv, "FACTORY_OTEL_") || strings.HasPrefix(kv, "FACTORY_NOTIFY_SILENT=") {
				continue
			}
			out = append(out, kv)
		}
		return append(out, "OTEL_EXPORTER_OTLP_ENDPOINT=", "OTEL_SDK_DISABLED=true", "FACTORY_NOTIFY_SILENT=1")
	}

	start050 := func(args ...string) (*exec.Cmd, *bytes.Buffer) {
		var errBuf bytes.Buffer
		cmd := exec.Command(script050, args...)
		cmd.Dir = fac050
		cmd.Env = cleanEnv()
		cmd.Stderr = &errBuf
		if err := cmd.Start(); err != nil {
			t.Fatalf("start 0.5.0 %v: %v", args, err)
		}
		return cmd, &errBuf
	}
	start060 := func(args ...string) (*exec.Cmd, *bytes.Buffer) {
		var errBuf bytes.Buffer
		full := append([]string{"lock", "--factory", fac060}, args...)
		cmd := exec.Command(factoryBin, full...)
		cmd.Dir = fac060
		cmd.Env = cleanEnv()
		cmd.Stderr = &errBuf
		if err := cmd.Start(); err != nil {
			t.Fatalf("start 0.6.0 %v: %v", args, err)
		}
		return cmd, &errBuf
	}
	runExit := func(cmd *exec.Cmd) int {
		err := cmd.Wait()
		if err == nil {
			return 0
		}
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		return -1
	}

	// 1. Mutual exclusion + 0.5.0 queued before 0.6.0: 0.6.0 wakes via OS watcher on release
	// but MUST NOT steal the free lock from live 0.5.0 at turn 1!
	t.Run("050-before-060-FIFO", func(t *testing.T) {
		orderFile := filepath.Join(t.TempDir(), "order1.txt")
		activeDir := filepath.Join(t.TempDir(), "active1")
		overlapFile := filepath.Join(t.TempDir(), "overlap1")
		ready := filepath.Join(t.TempDir(), "ready1")
		goFile := filepath.Join(t.TempDir(), "go1")

		holder, hErr := start060("interop1", "--", "sh", "-c",
			`mkdir "$1" || touch "$2"; echo holder >> "$3"; touch "$4"; while [ ! -e "$5" ]; do :; done; rmdir "$1"`,
			"sh", activeDir, overlapFile, orderFile, ready, goFile)
		waitForCondition(t, 10*time.Second, "holder1 ready", func() bool { return fileExists(ready) }) // clock-bound

		w050, err050 := start050("interop1", "--poll", "1", "--", "sh", "-c",
			`mkdir "$1" || touch "$2"; echo 050 >> "$3"; rmdir "$1"`,
			"sh", activeDir, overlapFile, orderFile)
		waitForCondition(t, 10*time.Second, "050 turn 1", func() bool { // clock-bound
			return fileExists(filepath.Join(lockDir, "interop1.queue", "1"))
		})

		w060, err060 := start060("interop1", "--poll", "30", "--", "sh", "-c",
			`mkdir "$1" || touch "$2"; echo 060 >> "$3"; rmdir "$1"`,
			"sh", activeDir, overlapFile, orderFile)
		waitForCondition(t, 10*time.Second, "060 turn 2", func() bool { // clock-bound
			return fileExists(filepath.Join(lockDir, "interop1.queue", "2"))
		})

		_ = os.WriteFile(goFile, []byte("go"), 0o644)
		if rc := runExit(holder); rc != 0 {
			t.Fatalf("holder rc=%d stderr=%q", rc, hErr.String())
		}
		if rc := runExit(w050); rc != 0 {
			t.Fatalf("w050 rc=%d stderr=%q", rc, err050.String())
		}
		if rc := runExit(w060); rc != 0 {
			t.Fatalf("w060 rc=%d stderr=%q", rc, err060.String())
		}
		if fileExists(overlapFile) {
			t.Fatal("mutual exclusion broken between 0.5.0 and 0.6.0")
		}
		got := strings.Join(strings.Fields(readFileString(orderFile)), " ")
		if got != "holder 050 060" {
			t.Fatalf("order = %q, want %q", got, "holder 050 060")
		}
	})

	// 2. 0.6.0 queued before 0.5.0: 0.6.0 wakes via OS watcher and runs ahead of 0.5.0.
	t.Run("060-before-050-FIFO", func(t *testing.T) {
		orderFile := filepath.Join(t.TempDir(), "order2.txt")
		ready := filepath.Join(t.TempDir(), "ready2")
		goFile := filepath.Join(t.TempDir(), "go2")

		holder, hErr := start050("interop2", "--", "sh", "-c",
			`echo holder >> "$1"; touch "$2"; while [ ! -e "$3" ]; do :; done`,
			"sh", orderFile, ready, goFile)
		waitForCondition(t, 10*time.Second, "holder2 ready", func() bool { return fileExists(ready) }) // clock-bound

		w060, err060 := start060("interop2", "--poll", "30", "--", "sh", "-c",
			`echo 060 >> "$1"`, "sh", orderFile)
		waitForCondition(t, 10*time.Second, "060 turn 1", func() bool { // clock-bound
			return fileExists(filepath.Join(lockDir, "interop2.queue", "1"))
		})

		w050, err050 := start050("interop2", "--poll", "1", "--", "sh", "-c",
			`echo 050 >> "$1"`, "sh", orderFile)
		waitForCondition(t, 10*time.Second, "050 turn 2", func() bool { // clock-bound
			return fileExists(filepath.Join(lockDir, "interop2.queue", "2"))
		})

		_ = os.WriteFile(goFile, []byte("go"), 0o644)
		if rc := runExit(holder); rc != 0 {
			t.Fatalf("holder2 rc=%d stderr=%q", rc, hErr.String())
		}
		if rc := runExit(w060); rc != 0 {
			t.Fatalf("w060 rc=%d stderr=%q", rc, err060.String())
		}
		if rc := runExit(w050); rc != 0 {
			t.Fatalf("w050 rc=%d stderr=%q", rc, err050.String())
		}
		got := strings.Join(strings.Fields(readFileString(orderFile)), " ")
		if got != "holder 060 050" {
			t.Fatalf("order = %q, want %q", got, "holder 060 050")
		}
	})

	// 3. Killed 0.5.0 holder with LOCK_STATE hooks -> 0.6.0 refuses (76) -> 0.6.0 --recover (0) restores state.
	t.Run("050-killed-060-refuse-and-recover", func(t *testing.T) {
		shared := filepath.Join(t.TempDir(), "shared-050")
		_ = os.WriteFile(shared, []byte("orig\n"), 0o644)
		ready := filepath.Join(t.TempDir(), "ready-k50")
		cmdPIDFile := filepath.Join(t.TempDir(), "cmd-k50.pid")

		writeHook(t, fac050, "k50", "pre", `cp "`+shared+`" "$LOCK_STATE/orig"`+"\n")
		writeHook(t, fac050, "k50", "post", `cp "$LOCK_STATE/orig" "`+shared+`"`+"\n")

		h50, _ := start050("k50", "--", "sh", "-c", `echo $$ > "$3"; echo dirty > "$1"; touch "$2"; exec sleep 60 </dev/null >/dev/null 2>&1`, "sh", shared, ready, cmdPIDFile)
		waitForCondition(t, 10*time.Second, "k50 ready", func() bool { return fileExists(ready) }) // clock-bound
		_ = h50.Process.Signal(syscall.SIGKILL)
		_ = h50.Wait()
		if p, err := strconv.Atoi(strings.TrimSpace(readFileString(cmdPIDFile))); err == nil && p > 0 {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}

		c60, err60 := start060("k50", "--", "true")
		if rc := runExit(c60); rc != 76 {
			t.Fatalf("0.6.0 after killed 0.5.0: rc=%d, want 76 (stderr=%q)", rc, err60.String())
		}
		rec60, recErr := start060("k50", "--recover")
		if rc := runExit(rec60); rc != 0 {
			t.Fatalf("0.6.0 --recover of 0.5.0 dirty lock: rc=%d stderr=%q", rc, recErr.String())
		}
		if strings.TrimSpace(readFileString(shared)) != "orig" {
			t.Fatalf("shared state not restored by 0.6.0 --recover: %q", readFileString(shared))
		}
	})

	// 4. Killed 0.6.0 holder with LOCK_STATE hooks -> 0.5.0 refuses (76) -> 0.5.0 --recover (0) restores state.
	t.Run("060-killed-050-refuse-and-recover", func(t *testing.T) {
		shared := filepath.Join(t.TempDir(), "shared-060")
		_ = os.WriteFile(shared, []byte("orig\n"), 0o644)
		ready := filepath.Join(t.TempDir(), "ready-k60")
		cmdPIDFile := filepath.Join(t.TempDir(), "cmd-k60.pid")

		writeHook(t, fac060, "k60", "pre", `cp "`+shared+`" "$LOCK_STATE/orig"`+"\n")
		writeHook(t, fac060, "k60", "post", `cp "$LOCK_STATE/orig" "`+shared+`"`+"\n")

		h60, _ := start060("k60", "--", "sh", "-c", `echo $$ > "$3"; echo dirty > "$1"; touch "$2"; exec sleep 60 </dev/null >/dev/null 2>&1`, "sh", shared, ready, cmdPIDFile)
		waitForCondition(t, 10*time.Second, "k60 ready", func() bool { return fileExists(ready) }) // clock-bound
		_ = h60.Process.Signal(syscall.SIGKILL)
		if p, err := strconv.Atoi(strings.TrimSpace(readFileString(cmdPIDFile))); err == nil && p > 0 {
			_ = syscall.Kill(p, syscall.SIGKILL)
		}
		_ = h60.Wait()

		c50, err50 := start050("k60", "--", "true")
		if rc := runExit(c50); rc != 76 {
			t.Fatalf("0.5.0 after killed 0.6.0: rc=%d, want 76 (stderr=%q)", rc, err50.String())
		}
		rec50, recErr := start050("k60", "--recover")
		if rc := runExit(rec50); rc != 0 {
			t.Fatalf("0.5.0 --recover of 0.6.0 dirty lock: rc=%d stderr=%q", rc, recErr.String())
		}
		if strings.TrimSpace(readFileString(shared)) != "orig" {
			t.Fatalf("shared state not restored by 0.5.0 --recover: %q", readFileString(shared))
		}
	})

	// 5. Cross-binary --clear in both directions.
	t.Run("cross-binary-clear", func(t *testing.T) {
		// 0.5.0 leaves dirty lock -> 0.6.0 --clear frees it.
		writeHook(t, fac050, "clr50", "post", "return 1\n")
		c50, _ := start050("clr50", "--", "true")
		_ = runExit(c50)
		clr60, clr60Err := start060("clr50", "--clear")
		if rc := runExit(clr60); rc != 0 || fileExists(filepath.Join(lockDir, "clr50.dirty")) {
			t.Fatalf("0.6.0 --clear of 0.5.0 dirty: rc=%d stderr=%q", rc, clr60Err.String())
		}

		// 0.6.0 leaves dirty lock -> 0.5.0 --clear frees it.
		writeHook(t, fac060, "clr60", "post", "return 1\n")
		c60, _ := start060("clr60", "--", "true")
		_ = runExit(c60)
		clr50, clr50Err := start050("clr60", "--clear")
		if rc := runExit(clr50); rc != 0 || fileExists(filepath.Join(lockDir, "clr60.dirty")) {
			t.Fatalf("0.5.0 --clear of 0.6.0 dirty: rc=%d stderr=%q", rc, clr50Err.String())
		}
	})
}
