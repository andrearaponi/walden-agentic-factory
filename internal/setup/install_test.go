package setup

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	skill "github.com/andrearaponi/walden-agentic-factory"
)

func copyTreeForInstallTest(t *testing.T, src, dst string, excludeScriptsFactory bool) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "__pycache__" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		if excludeScriptsFactory && filepath.ToSlash(rel) == "factory" {
			return nil
		}
		if strings.HasSuffix(d.Name(), ".pyc") {
			return nil
		}
		info, err := os.Lstat(p)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, filepath.Join(dst, rel))
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if info.Mode()&0o111 != 0 {
			mode = 0o755
		}
		return os.WriteFile(filepath.Join(dst, rel), data, mode)
	})
	if err != nil {
		t.Fatalf("copy %s -> %s: %v", src, dst, err)
	}
}

func stageWorkingTreeRepo(t *testing.T) string {
	t.Helper()
	srcRoot := repoRoot(t)
	dstRoot := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(dstRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	// Copy the exact working tree items needed by install.sh (matching tests/install.test.sh:269-277).
	for _, file := range []string{"SKILL.md", "install.sh", "go.mod"} {
		data, err := os.ReadFile(filepath.Join(srcRoot, file))
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		info, err := os.Stat(filepath.Join(srcRoot, file))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dstRoot, file), data, info.Mode().Perm()); err != nil {
			t.Fatal(err)
		}
	}
	rootEntries, err := os.ReadDir(srcRoot)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rootEntries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			data, err := os.ReadFile(filepath.Join(srcRoot, e.Name()))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dstRoot, e.Name()), data, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, dir := range []string{"assets", "references", "cmd", "internal"} {
		copyTreeForInstallTest(t, filepath.Join(srcRoot, dir), filepath.Join(dstRoot, dir), false)
	}
	if _, err := os.Stat(filepath.Join(srcRoot, "scripts")); err == nil {
		copyTreeForInstallTest(t, filepath.Join(srcRoot, "scripts"), filepath.Join(dstRoot, "scripts"), true)
	}

	runGitTest(t, dstRoot, "init", "-q")
	runGitTest(t, dstRoot, "config", "commit.gpgsign", "false")
	runGitTest(t, dstRoot, "add", ".")
	runGitTest(t, dstRoot, "commit", "-q", "-m", "working tree snapshot")
	return dstRoot
}

func currentGoCache(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("go", "env", "GOCACHE").Output()
	if err != nil {
		t.Fatalf("go env GOCACHE: %v", err)
	}
	return strings.TrimSpace(string(out))
}

func envWithOverrides(base []string, unsetPrefixes []string, unsetExact []string, set map[string]string) []string {
	exactSet := map[string]bool{}
	for _, k := range unsetExact {
		exactSet[k] = true
	}
	out := make([]string, 0, len(base)+len(set))
	for _, kv := range base {
		key, _, _ := strings.Cut(kv, "=")
		if exactSet[key] {
			continue
		}
		if _, replaced := set[key]; replaced {
			continue
		}
		skip := false
		for _, pref := range unsetPrefixes {
			if strings.HasPrefix(key, pref) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range set {
		out = append(out, k+"="+v)
	}
	return out
}

func TestSetup_R8_AC2_InstallNoticesDirtySkillGo(t *testing.T) {
	gocache := currentGoCache(t)
	stagedRepo := stageWorkingTreeRepo(t)
	scratchHome := t.TempDir()

	// Modify skill.go without committing so Version() would return a distinct sentinel.
	dirtySkillGo := `package skill

func Version() string { return "9.9.9-dirty" }
`
	if err := os.WriteFile(filepath.Join(stagedRepo, "skill.go"), []byte(dirtySkillGo), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", filepath.Join(stagedRepo, "install.sh"), "--no-claude")
	cmd.Env = envWithOverrides(os.Environ(), nil, nil, map[string]string{
		"HOME":    scratchHome,
		"GOCACHE": gocache,
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "what is not committed in ") {
		t.Fatalf("install.sh did not notice dirty skill.go:\n%s", out)
	}

	installedBin := filepath.Join(scratchHome, ".agents", "skills", "walden-agentic-factory", "scripts", "factory")
	verOut, err := exec.Command(installedBin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("installed factory version failed: %v\n%s", err, verOut)
	}
	wantVer := "factory " + skill.Version()
	if strings.TrimSpace(string(verOut)) != wantVer {
		t.Fatalf("installed version = %q, want %q (must build HEAD, not dirty skill.go)", strings.TrimSpace(string(verOut)), wantVer)
	}
}

func TestSetup_R8_AC3_InstalledInitWithoutGo(t *testing.T) {
	gocache := currentGoCache(t)
	stagedRepo := stageWorkingTreeRepo(t)
	scratchHome := t.TempDir()

	installCmd := exec.Command("bash", filepath.Join(stagedRepo, "install.sh"), "--no-claude")
	installCmd.Env = envWithOverrides(os.Environ(), nil, nil, map[string]string{
		"HOME":    scratchHome,
		"GOCACHE": gocache,
	})
	if out, err := installCmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh failed: %v\n%s", err, out)
	}

	// Build a PATH without `go`, providing only git and basic tools.
	noGoBin := t.TempDir()
	for _, tool := range []string{"git", "sh"} {
		if p, err := exec.LookPath(tool); err == nil {
			_ = os.Symlink(p, filepath.Join(noGoBin, tool))
		}
	}

	installedBin := filepath.Join(scratchHome, ".agents", "skills", "walden-agentic-factory", "scripts", "factory")
	roundDir := filepath.Join(t.TempDir(), "r-e2e")

	initCmd := exec.Command(installedBin, "init", roundDir, "--name", "r-e2e", "--prefix", "e2e")
	initCmd.Env = envWithOverrides(os.Environ(), nil, nil, map[string]string{
		"HOME": scratchHome,
		"PATH": noGoBin,
	})
	if out, err := initCmd.CombinedOutput(); err != nil {
		t.Fatalf("installed factory init without go failed: %v\n%s", err, out)
	}

	statusBin := filepath.Join(roundDir, "bin", "factory")
	statusCmd := exec.Command(statusBin, "status")
	statusCmd.Env = envWithOverrides(
		os.Environ(),
		[]string{"OTEL_"},
		[]string{"HERDR_ENV", "HERDR_PANE_ID", "FACTORY_OTEL_CAPTURE"},
		map[string]string{
			"HOME": scratchHome,
			"PATH": noGoBin,
		},
	)
	statusOut, err := statusCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("round bin/factory status failed: %v\n%s", err, statusOut)
	}
	if !strings.Contains(string(statusOut), "e2e-orchestrator") {
		t.Fatalf("bin/factory status missing e2e-orchestrator:\n%s", statusOut)
	}
}
