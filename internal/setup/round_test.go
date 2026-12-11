package setup

import (
	"bufio"
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func fakeExe(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "factory")
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSetup_R2_AC1_RoundLayoutAndGitNote(t *testing.T) {
	skill := repoRoot(t)
	exe := fakeExe(t, "#!/bin/sh\necho fake\n")

	// Outside git repo.
	dir := filepath.Join(t.TempDir(), "r-plain")
	var out, errBuf bytes.Buffer
	err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Name:       "r-plain",
		Prefix:     "p1",
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
		Stderr:     &errBuf,
	})
	if err != nil {
		t.Fatalf("Run: %v (stderr=%s)", err, errBuf.String())
	}
	for _, sub := range []string{"board", "roles", "hooks", "bin", "state", "wt", "tools", "tmp"} {
		info, statErr := os.Stat(filepath.Join(dir, sub))
		if statErr != nil || !info.IsDir() {
			t.Fatalf("missing base dir %s", sub)
		}
	}
	// Every file in assets/factory/ must exist in dir.
	templatesDir := filepath.Join(skill, "assets", "factory")
	err = filepath.WalkDir(templatesDir, func(src string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(templatesDir, src)
		if _, statErr := os.Stat(filepath.Join(dir, rel)); statErr != nil {
			t.Errorf("missing copied template %s", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := out.String()
	for _, want := range []string{
		"factory-init: " + dir,
		"templates:",
		"scripts:",
		"p1-orchestrator",
		"bin/factory worktree",
		"bin/factory agents",
	} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}
	if strings.Contains(summary, "inside the repository") {
		t.Errorf("unexpected inside-repository note outside git:\n%s", summary)
	}

	// Inside a git repository prints the inside-repository note.
	repo := t.TempDir()
	cmd := exec.Command("git", "-C", repo, "init", "-q")
	if combined, gerr := cmd.CombinedOutput(); gerr != nil {
		t.Fatalf("git init: %v\n%s", gerr, combined)
	}
	inGit := filepath.Join(repo, "round-in-git")
	out.Reset()
	err = Run(Options{
		Mode:       ModeRound,
		Dir:        inGit,
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
		Stderr:     &errBuf,
	})
	if err != nil {
		t.Fatalf("Run inside git: %v", err)
	}
	if !strings.Contains(out.String(), "inside the repository") {
		t.Fatalf("expected inside-repository note in stdout:\n%s", out.String())
	}
}

func TestSetup_R2_AC2_PlaceholdersBinaryAndMode(t *testing.T) {
	skill := t.TempDir()
	tpl := filepath.Join(skill, "assets", "factory")
	if err := os.MkdirAll(filepath.Join(tpl, "hooks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(tpl, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "PLAN.md"), []byte("# {{NAME}}\nFactory folder: `{{FACTORY}}`\nAgent: {{PREFIX}}orchestrator\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "hooks", "README.md"), []byte("format='{{.Id}}' at {{FACTORY}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	isoData := []byte("caf\xe9 in {{FACTORY}} for {{NAME}} ({{PREFIX}}spec)\n")
	if err := os.WriteFile(filepath.Join(tpl, "docs", "latin.txt"), isoData, 0o644); err != nil {
		t.Fatal(err)
	}
	binData := []byte{0x01, 0x00, '{', '{', 'F', 'A', 'C', 'T', 'O', 'R', 'Y', '}', '}', 0xff}
	if err := os.WriteFile(filepath.Join(tpl, "docs", "blob.bin"), binData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "hooks", "run.sh"), []byte("#!/bin/sh\necho {{FACTORY}}\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tpl, "empty.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}

	dir := filepath.Join(t.TempDir(), "my-round")
	exe := fakeExe(t, "fakebin")
	var out bytes.Buffer
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Prefix:     "wf7",
		Skill:      skill,
		Executable: exe,
		Stdout:     &out,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Default name comes from basename of dir ("my-round").
	plan, _ := os.ReadFile(filepath.Join(dir, "PLAN.md"))
	wantPlan := "# my-round\nFactory folder: `" + dir + "`\nAgent: wf7-orchestrator\n"
	if string(plan) != wantPlan {
		t.Fatalf("PLAN.md =\n%q\nwant:\n%q", string(plan), wantPlan)
	}
	// Unrelated {{.Id}} preserved.
	hookReadme, _ := os.ReadFile(filepath.Join(dir, "hooks", "README.md"))
	if string(hookReadme) != "format='{{.Id}}' at "+dir+"\n" {
		t.Fatalf("hooks/README.md = %q", string(hookReadme))
	}
	// ISO-8859-1 bytes preserved.
	latin, _ := os.ReadFile(filepath.Join(dir, "docs", "latin.txt"))
	wantLatin := append([]byte("caf\xe9 in "), []byte(dir+" for my-round (wf7-spec)\n")...)
	if !bytes.Equal(latin, wantLatin) {
		t.Fatalf("latin.txt = %x, want %x", latin, wantLatin)
	}
	// Binary file copied verbatim without substitution.
	blob, _ := os.ReadFile(filepath.Join(dir, "docs", "blob.bin"))
	if !bytes.Equal(blob, binData) {
		t.Fatalf("blob.bin altered: %x != %x", blob, binData)
	}
	// Execute bit preserved on executable file, non-executable stays 0644.
	runInfo, _ := os.Stat(filepath.Join(dir, "hooks", "run.sh"))
	if runInfo.Mode()&0o111 == 0 {
		t.Fatalf("hooks/run.sh mode %o is not executable", runInfo.Mode())
	}
	planInfo, _ := os.Stat(filepath.Join(dir, "PLAN.md"))
	if planInfo.Mode()&0o111 != 0 {
		t.Fatalf("PLAN.md mode %o should not be executable", planInfo.Mode())
	}
	// Empty prefix leaves {{PREFIX}} empty.
	dirNoPrefix := filepath.Join(t.TempDir(), "plain")
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dirNoPrefix,
		Name:       "custom-name",
		Prefix:     "",
		Skill:      skill,
		Executable: exe,
	}); err != nil {
		t.Fatalf("Run empty prefix: %v", err)
	}
	plan2, _ := os.ReadFile(filepath.Join(dirNoPrefix, "PLAN.md"))
	wantPlan2 := "# custom-name\nFactory folder: `" + dirNoPrefix + "`\nAgent: orchestrator\n"
	if string(plan2) != wantPlan2 {
		t.Fatalf("PLAN.md empty prefix = %q, want %q", string(plan2), wantPlan2)
	}
}

func TestSetup_R2_AC3_IdempotentSecondRun(t *testing.T) {
	skill := makeMinimalSkill(t, "helper.sh")
	exe := fakeExe(t, "v1-bin")
	dir := filepath.Join(t.TempDir(), "r-idem")

	if err := Run(Options{Mode: ModeRound, Dir: dir, Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	customPlan := []byte("# Edited plan\n")
	customScript := []byte("#!/bin/sh\necho custom\n")
	if err := os.WriteFile(filepath.Join(dir, "PLAN.md"), customPlan, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bin", "helper.sh"), customScript, 0o755); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	exe2 := fakeExe(t, "v2-bin")
	if err := Run(Options{Mode: ModeRound, Dir: dir, Skill: skill, Executable: exe2, Stdout: &out}); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "PLAN.md")); !bytes.Equal(got, customPlan) {
		t.Fatalf("PLAN.md was overwritten: %q", string(got))
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "bin", "helper.sh")); !bytes.Equal(got, customScript) {
		t.Fatalf("bin/helper.sh was overwritten: %q", string(got))
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "bin", "factory")); string(got) != "v1-bin" {
		t.Fatalf("bin/factory was overwritten without --update-scripts: %q", string(got))
	}
	if !strings.Contains(out.String(), "0 created, 1 already there") {
		t.Fatalf("expected kept count in output:\n%s", out.String())
	}
}

func buildStandIn(t *testing.T, label string) string {
	t.Helper()
	srcDir := t.TempDir()
	code := `package main
import (
	"fmt"
	"io"
	"os"
)
func main() {
	if len(os.Args) > 1 && os.Args[1] == "hold" {
		fmt.Println("ready")
		_, _ = io.ReadAll(os.Stdin)
		fmt.Println("` + label + `")
		return
	}
	fmt.Println("` + label + `")
}
`
	if err := os.WriteFile(filepath.Join(srcDir, "main.go"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "go.mod"), []byte("module standin\ngo 1.22\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outBin := filepath.Join(srcDir, "factory")
	cmd := exec.Command("go", "build", "-o", outBin, ".")
	cmd.Dir = srcDir
	if combined, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build standin %s: %v\n%s", label, err, combined)
	}
	return outBin
}

func TestSetup_R2_AC4_SelfCopyNoGoAndRunningProcess(t *testing.T) {
	binV1 := buildStandIn(t, "standin-v1")
	binV2 := buildStandIn(t, "standin-v2")

	// Symlink to binV1 so copyExecutable must resolve symlink and copy regular bytes.
	linkV1 := filepath.Join(t.TempDir(), "factory-link")
	if err := os.Symlink(binV1, linkV1); err != nil {
		t.Fatal(err)
	}

	// Strip `go` from PATH for setup.Run calls.
	t.Setenv("PATH", t.TempDir())

	skill := makeMinimalSkill(t)
	dir := filepath.Join(t.TempDir(), "r-selfcopy")
	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Skill:      skill,
		Executable: linkV1,
	}); err != nil {
		t.Fatalf("Run without go: %v", err)
	}

	dstBin := filepath.Join(dir, "bin", "factory")
	linfo, err := os.Lstat(dstBin)
	if err != nil {
		t.Fatalf("lstat bin/factory: %v", err)
	}
	if linfo.Mode()&os.ModeSymlink != 0 || !linfo.Mode().IsRegular() || linfo.Mode()&0o111 == 0 {
		t.Fatalf("bin/factory should be regular executable, got mode %v", linfo.Mode())
	}
	wantV1, _ := os.ReadFile(binV1)
	gotV1, _ := os.ReadFile(dstBin)
	if !bytes.Equal(gotV1, wantV1) {
		t.Fatal("bin/factory bytes do not match v1 executable")
	}

	// Start child process from bin/factory holding until stdin closes.
	child := exec.Command(dstBin, "hold")
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdoutPipe, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	reader := bufio.NewReader(stdoutPipe)
	readyLine, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(readyLine) != "ready" {
		_ = child.Process.Kill()
		t.Fatalf("child ready line = %q, err = %v", readyLine, err)
	}

	// Replace bin/factory atomically with v2 while v1 child is running.
	if err := Run(Options{
		Mode:          ModeRound,
		Dir:           dir,
		UpdateScripts: true,
		Skill:         skill,
		Executable:    binV2,
	}); err != nil {
		_ = stdin.Close()
		_ = child.Wait()
		t.Fatalf("Run --update-scripts while running: %v", err)
	}

	// Let child finish cleanly.
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	labelLine, err := reader.ReadString('\n')
	if err != nil || strings.TrimSpace(labelLine) != "standin-v1" {
		t.Fatalf("child output = %q, err = %v", labelLine, err)
	}
	if err := child.Wait(); err != nil {
		t.Fatalf("child exited with error: %v", err)
	}

	// Disk bin/factory now holds v2 and runs v2.
	wantV2, _ := os.ReadFile(binV2)
	gotV2, _ := os.ReadFile(dstBin)
	if !bytes.Equal(gotV2, wantV2) {
		t.Fatal("bin/factory bytes do not match v2 after --update-scripts")
	}
	v2Out, err := exec.Command(dstBin).Output()
	if err != nil || strings.TrimSpace(string(v2Out)) != "standin-v2" {
		t.Fatalf("running updated bin/factory = %q, err = %v", string(v2Out), err)
	}
}

func TestSetup_R2_AC5_BinCopySkipsNonRegularAndFactoryDash(t *testing.T) {
	skill := makeMinimalSkill(t, "telemetry.py", "session-costs.py", "factory-init.sh", "factory-adopt.py", "factory")
	if err := os.MkdirAll(filepath.Join(skill, "scripts", "__pycache__"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skill, "scripts", "__pycache__", "telemetry.cpython-312.pyc"), []byte("pyc"), 0o644); err != nil {
		t.Fatal(err)
	}
	exe := fakeExe(t, "self-binary")
	dir := filepath.Join(t.TempDir(), "r-bin")

	if err := Run(Options{
		Mode:       ModeRound,
		Dir:        dir,
		Skill:      skill,
		Executable: exe,
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, mustExist := range []string{"telemetry.py", "session-costs.py", "factory"} {
		info, err := os.Stat(filepath.Join(dir, "bin", mustExist))
		if err != nil || !info.Mode().IsRegular() || info.Mode()&0o111 == 0 {
			t.Fatalf("bin/%s missing or not executable: err=%v", mustExist, err)
		}
	}
	// bin/factory must come from Executable, not scripts/factory.
	if got, _ := os.ReadFile(filepath.Join(dir, "bin", "factory")); string(got) != "self-binary" {
		t.Fatalf("bin/factory = %q, want self-binary", string(got))
	}
	for _, mustOmit := range []string{"__pycache__", "factory-init.sh", "factory-adopt.py"} {
		if _, err := os.Lstat(filepath.Join(dir, "bin", mustOmit)); !os.IsNotExist(err) {
			t.Fatalf("bin/%s should not be copied (err=%v)", mustOmit, err)
		}
	}

	// Missing scripts/ directory is tolerated cleanly.
	noScriptsSkill := t.TempDir()
	if err := os.MkdirAll(filepath.Join(noScriptsSkill, "assets", "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noScriptsSkill, "assets", "factory", "PLAN.md"), []byte("# P\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirNoScripts := filepath.Join(t.TempDir(), "r-noscripts")
	if err := Run(Options{Mode: ModeRound, Dir: dirNoScripts, Skill: noScriptsSkill, Executable: exe}); err != nil {
		t.Fatalf("Run without scripts/: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirNoScripts, "bin", "factory")); err != nil {
		t.Fatalf("bin/factory missing when scripts/ absent: %v", err)
	}
}

func TestSetup_R2_AC6_UpdateScriptsRestoresTelemetry(t *testing.T) {
	skill := repoRoot(t)
	exe1 := fakeExe(t, "factory-v1")
	exe2 := fakeExe(t, "factory-v2")
	dir := filepath.Join(t.TempDir(), "r-restore")

	if err := Run(Options{Mode: ModeRound, Dir: dir, Skill: skill, Executable: exe1}); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	editedPlan := []byte("# Custom round plan kept across --update-scripts\n")
	if err := os.WriteFile(filepath.Join(dir, "PLAN.md"), editedPlan, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"telemetry.py", "telemetry_core.py"} {
		if err := os.Remove(filepath.Join(dir, "bin", name)); err != nil {
			t.Fatalf("remove bin/%s: %v", name, err)
		}
	}

	if err := Run(Options{Mode: ModeRound, Dir: dir, UpdateScripts: true, Skill: skill, Executable: exe2}); err != nil {
		t.Fatalf("Run --update-scripts: %v", err)
	}

	if got, _ := os.ReadFile(filepath.Join(dir, "PLAN.md")); !bytes.Equal(got, editedPlan) {
		t.Fatalf("PLAN.md was overwritten on --update-scripts")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "bin", "factory")); string(got) != "factory-v2" {
		t.Fatalf("bin/factory not refreshed: %q", string(got))
	}
	for _, name := range []string{"telemetry.py", "telemetry_core.py"} {
		dst := filepath.Join(dir, "bin", name)
		info, err := os.Stat(dst)
		if err != nil || info.Mode()&0o111 == 0 {
			t.Fatalf("bin/%s not restored executable: err=%v", name, err)
		}
		want, err := os.ReadFile(filepath.Join(skill, "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(dst)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("bin/%s bytes differ from scripts/%s", name, name)
		}
	}
}

func TestSetup_OtelDocs_R2_AllTelemetryModules(t *testing.T) {
	skill := repoRoot(t)
	exe1 := fakeExe(t, "factory-v1")
	exe2 := fakeExe(t, "factory-v2")
	dir := filepath.Join(t.TempDir(), "r-all-telemetry")

	mods, err := filepath.Glob(filepath.Join(skill, "scripts", "telemetry_*.py"))
	if err != nil {
		t.Fatalf("glob telemetry modules: %v", err)
	}
	allFiles := append([]string{filepath.Join(skill, "scripts", "telemetry.py")}, mods...)
	if len(allFiles) < 16 {
		t.Fatalf("expected at least 16 scripts/telemetry*.py files, found %d", len(allFiles))
	}

	if err := Run(Options{Mode: ModeRound, Dir: dir, Skill: skill, Executable: exe1}); err != nil {
		t.Fatalf("initial Run: %v", err)
	}
	checkAll := func(stage string) {
		t.Helper()
		for _, src := range allFiles {
			name := filepath.Base(src)
			dst := filepath.Join(dir, "bin", name)
			info, err := os.Stat(dst)
			if err != nil || info.Mode()&0o111 == 0 {
				t.Fatalf("%s: bin/%s not executable: err=%v mode=%v", stage, name, err, info)
			}
			want, err := os.ReadFile(src)
			if err != nil {
				t.Fatalf("read %s: %v", src, err)
			}
			got, err := os.ReadFile(dst)
			if err != nil {
				t.Fatalf("%s: read bin/%s: %v", stage, name, err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("%s: bin/%s differs from scripts/%s", stage, name, name)
			}
		}
	}

	// R2.AC1: immediately after initial factory init, every telemetry script and module exists executable and byte-equal.
	checkAll("initial init")

	// R2.AC2: remove bin/telemetry.py and one telemetry_*.py module; --update-scripts restores both.
	removedMod := filepath.Base(mods[0])
	for _, name := range []string{"telemetry.py", removedMod} {
		if err := os.Remove(filepath.Join(dir, "bin", name)); err != nil {
			t.Fatalf("remove bin/%s: %v", name, err)
		}
	}
	if err := Run(Options{Mode: ModeRound, Dir: dir, UpdateScripts: true, Skill: skill, Executable: exe2}); err != nil {
		t.Fatalf("Run --update-scripts: %v", err)
	}
	checkAll("after --update-scripts")
}

func unsetEnvForTest(t *testing.T, keys ...string) {
	t.Helper()
	for _, k := range keys {
		prev, existed := os.LookupEnv(k)
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
		key, val, had := k, prev, existed
		t.Cleanup(func() {
			if had {
				_ = os.Setenv(key, val)
			} else {
				_ = os.Unsetenv(key)
			}
		})
	}
}

func TestSetup_R2_AC7_TelemetryEnvDefaultAndEnable(t *testing.T) {
	unsetEnvForTest(t,
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_SERVICE_NAME",
		"OTEL_RESOURCE_ATTRIBUTES",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
	)

	skill := repoRoot(t)
	exe := fakeExe(t, "factory-bin")
	dir := filepath.Join(t.TempDir(), "r-otel")

	if err := Run(Options{Mode: ModeRound, Dir: dir, Name: "r-otel", Prefix: "t", Skill: skill, Executable: exe}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	f, err := round.Open(dir)
	if err != nil {
		t.Fatalf("round.Open: %v", err)
	}
	if f.TelemetryEnabled() {
		t.Fatal("expected telemetry disabled by default")
	}

	pyCmd := exec.Command("python3", "-B", filepath.Join(dir, "bin", "telemetry.py"), "--status")
	pyOut, err := pyCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("telemetry.py --status (disabled): %v\n%s", err, pyOut)
	}
	if !strings.Contains(string(pyOut), "disabled") || !strings.Contains(string(pyOut), "OTEL_EXPORTER_OTLP_ENDPOINT") {
		t.Fatalf("unexpected disabled status output:\n%s", pyOut)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(statErr) {
		t.Fatalf("state/telemetry should not be created when disabled")
	}

	// Uncomment OTEL_EXPORTER_OTLP_ENDPOINT in factory.env with a loopback URL.
	envPath := filepath.Join(dir, "factory.env")
	rawEnv, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(rawEnv), "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "# OTEL_EXPORTER_OTLP_ENDPOINT=") {
			lines[i] = `OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"`
			replaced = true
			break
		}
	}
	if !replaced {
		t.Fatal("template factory.env did not have commented OTEL_EXPORTER_OTLP_ENDPOINT line")
	}
	if err := os.WriteFile(envPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}

	if !f.TelemetryEnabled() {
		t.Fatal("expected telemetry enabled after uncommenting OTEL_EXPORTER_OTLP_ENDPOINT")
	}
	if got := f.TelemetrySetting("OTEL_EXPORTER_OTLP_ENDPOINT"); got != "http://127.0.0.1:4318" {
		t.Fatalf("OTEL_EXPORTER_OTLP_ENDPOINT = %q, want http://127.0.0.1:4318", got)
	}

	pyCmd2 := exec.Command("python3", "-B", filepath.Join(dir, "bin", "telemetry.py"), "--status")
	pyOut2, err := pyCmd2.CombinedOutput()
	if err != nil {
		t.Fatalf("telemetry.py --status (enabled): %v\n%s", err, pyOut2)
	}
	if !strings.Contains(string(pyOut2), "enabled") || !strings.Contains(string(pyOut2), "http://127.0.0.1:4318") {
		t.Fatalf("unexpected enabled status output:\n%s", pyOut2)
	}
}
