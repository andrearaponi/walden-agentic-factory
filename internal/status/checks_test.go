package status

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func writeCheck(t *testing.T, factoryDir, name, script string) string {
	t.Helper()
	dir := filepath.Join(factoryDir, "checks")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestStatus_R7_AC1_CheckOrderAndEnv(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	t.Setenv("CUSTOM_CHECK_ENV", "custom-value-42")
	writeCheck(t, f.dir, "beta.status.sh", "echo \"beta $CUSTOM_CHECK_ENV\"\n")
	writeCheck(t, f.dir, "alpha.status.sh", "echo \"$ROOT|$(pwd -P)\"\necho \"\"\necho \"second\"\n")
	writeCheck(t, f.dir, "quiet.status.sh", "true\n")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	realDir, err := filepath.EvalSymlinks(f.dir)
	if err != nil {
		realDir = f.dir
	}
	want := []string{
		"alpha: " + f.dir + "|" + realDir,
		"alpha: second",
		"beta: beta custom-value-42",
	}
	if len(res.Data.Attention) != len(want) {
		t.Fatalf("Attention = %v, want %v", res.Data.Attention, want)
	}
	for i := range want {
		if res.Data.Attention[i] != want[i] {
			t.Errorf("Attention[%d] = %q, want %q", i, res.Data.Attention[i], want[i])
		}
	}
}

func TestStatus_R7_AC2_CheckSanitizeAndCap(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	writeCheck(t, f.dir, "bytes.status.sh", "printf 'caf\\351\\tchanged\\n'\n")
	writeCheck(t, f.dir, "colour.status.sh", "printf '\\033[31mred\\033[0m and a bell\\a\\n'\n")
	writeCheck(t, f.dir, "long.status.sh", "printf '%0400d\\n' 7\n")
	writeCheck(t, f.dir, "many.status.sh", "n=0; while [ $n -lt 25 ]; do n=$((n + 1)); echo \"line $n\"; done\n")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(res.Data.Attention, "\n")

	if !containsStr(res.Data.Attention, "bytes: caf\uFFFD changed") {
		t.Errorf("missing sanitized invalid UTF-8 / tab line:\n%s", joined)
	}
	if !containsStr(res.Data.Attention, "colour: [31mred[0m and a bell") {
		t.Errorf("missing sanitized control char line:\n%s", joined)
	}

	foundLong := false
	manyLines := 0
	foundMore := false
	for _, line := range res.Data.Attention {
		if rest, ok := strings.CutPrefix(line, "long: "); ok {
			foundLong = true
			runes := []rune(rest)
			if len(runes) != 300 || runes[299] != '…' {
				t.Errorf("long line len=%d last=%q, want 300 ending with …", len(runes), string(runes[len(runes)-1]))
			}
		}
		if strings.HasPrefix(line, "many: line ") {
			manyLines++
		}
		if strings.HasPrefix(line, "many: and 5 more line(s), which are not shown") {
			foundMore = true
		}
	}
	if !foundLong {
		t.Error("missing long line")
	}
	if manyLines != 20 || !foundMore {
		t.Errorf("manyLines=%d foundMore=%v, want 20 and true", manyLines, foundMore)
	}
}

func TestStatus_R7_AC3_CheckTimeoutAndByteLimit(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	pidFile := filepath.Join(f.dir, "slow.pid")
	writeCheck(t, f.dir, "01-slow.status.sh", "sleep 120 &\necho $! > \""+pidFile+"\"\nwait\n")
	writeCheck(t, f.dir, "02-flood.status.sh", "while :; do echo 'the same line again and again and again and again'; done\n")
	writeCheck(t, f.dir, "03-after.status.sh", "echo 'still ran'\n")

	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.CheckSeconds = 1

	start := time.Now()
	res, err := Read(context.Background(), f.dir, opts)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "01-slow: this check of the factory took more than 1 seconds and was stopped") {
		t.Errorf("missing slow check timeout line:\n%s", joined)
	}
	if !strings.Contains(joined, "02-flood: this check of the factory printed more than 64 KB and was stopped") {
		t.Errorf("missing flood check byte-limit line:\n%s", joined)
	}
	if !containsStr(res.Data.Attention, "03-after: still ran") {
		t.Errorf("subsequent check did not run:\n%s", joined)
	}
	if elapsed > 10*time.Second { // clock-bound
		t.Errorf("took %v, expected bounded completion", elapsed)
	}

	// Verify slow check's child process was created and killed with the process group.
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("expected slow check pidFile %s to be written: %v", pidFile, err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 0 {
		t.Fatalf("invalid pid in %s: %q (%v)", pidFile, string(raw), err)
	}
	deadline := time.Now().Add(2 * time.Second) // clock-bound
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(pid, 0); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Errorf("child pid %d of timed-out check is still alive", pid)
	}
}

func TestStatus_R7_AC4_CheckNonZeroExit(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	writeCheck(t, f.dir, "broken.status.sh", "echo 'partial finding'\necho 'no such tool' >&2\nexit 3\n")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if !containsStr(res.Data.Attention, "broken: partial finding") {
		t.Errorf("missing stdout line: %v", res.Data.Attention)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "broken: this check of the factory ended with status 3 (no such tool)") {
		t.Errorf("missing exit 3 stderr line:\n%s", joined)
	}
}

func TestStatus_R7_AC5_CheckLeakedBackgroundChild(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	pidFile := filepath.Join(f.dir, "leaked.pid")
	writeCheck(t, f.dir, "leaves.status.sh", "sleep 60 &\necho $! > \""+pidFile+"\"\necho 'said before exit'\n")
	t.Cleanup(func() {
		if raw, err := os.ReadFile(pidFile); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil && pid > 0 {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	})

	opts := testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	opts.CheckSeconds = 20

	start := time.Now()
	res, err := Read(context.Background(), f.dir, opts)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if elapsed >= 2*time.Second { // clock-bound
		t.Fatalf("waited %v on leaked background child, want < 2s", elapsed)
	}
	if !containsStr(res.Data.Attention, "leaves: said before exit") {
		t.Errorf("missing stdout before exit: %v", res.Data.Attention)
	}
	for _, line := range res.Data.Attention {
		if strings.Contains(line, "was stopped") || strings.Contains(line, "took more than") {
			t.Errorf("leaked child should not be reported as timed out: %q", line)
		}
	}
}

func TestStatus_R7_AC6_CheckNonFile(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	checksDir := filepath.Join(f.dir, "checks")
	if err := os.MkdirAll(filepath.Join(checksDir, "folder.status.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(checksDir, "does-not-exist"), filepath.Join(checksDir, "link.status.sh")); err != nil {
		t.Fatal(err)
	}

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(res.Data.Attention, "\n")
	if !strings.Contains(joined, "folder: checks/folder.status.sh is not a file") {
		t.Errorf("missing folder not-a-file line:\n%s", joined)
	}
	if !strings.Contains(joined, "link: checks/link.status.sh is not a file") {
		t.Errorf("missing broken symlink not-a-file line:\n%s", joined)
	}
}

func TestStatus_R7_AC8_CheckZeroIgnoresStderr(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	writeCheck(t, f.dir, "warn.status.sh", "echo 'a warning' >&2\nexit 0\n")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("exit 0 with stderr produced Attention: %v", res.Data.Attention)
	}
}

func TestStatus_R7_AC9_CheckSkipsHiddenAndDelivery(t *testing.T) {
	f := newFactory(t, "t-orch\torchestrator\n")
	marker := filepath.Join(f.dir, "should-not-exist")
	writeCheck(t, f.dir, ".hidden.status.sh", "touch \""+marker+"\"\necho 'hidden'\n")
	writeCheck(t, f.dir, "gate.delivery.sh", "touch \""+marker+"\"\necho 'delivery'\n")

	res, err := Read(context.Background(), f.dir, testOpts(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Data.Attention) != 0 {
		t.Fatalf("hidden/delivery check ran: %v", res.Data.Attention)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("hidden or delivery check executed side effect")
	}
}
