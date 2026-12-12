package closing

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestClose_R1_AC1_InvalidFactoryRefused(t *testing.T) {
	product := filepath.Join(t.TempDir(), "product")
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	telCalls := filepath.Join(t.TempDir(), "tel.calls")

	installStandinTelemetry := func(dir string) {
		binDir := filepath.Join(dir, "bin")
		_ = os.MkdirAll(binDir, 0o755)
		script := "#!/bin/sh\necho \"$*\" >> '" + telCalls + "'\n"
		_ = os.WriteFile(filepath.Join(binDir, "factory"), []byte(script), 0o755)
	}

	cases := []struct {
		name  string
		setup func() string
	}{
		{
			name: "missing team.tsv",
			setup: func() string {
				d := t.TempDir()
				_ = os.MkdirAll(filepath.Join(d, "board"), 0o755)
				installStandinTelemetry(d)
				return d
			},
		},
		{
			name: "team.tsv is directory",
			setup: func() string {
				d := t.TempDir()
				_ = os.MkdirAll(filepath.Join(d, "board"), 0o755)
				_ = os.MkdirAll(filepath.Join(d, "team.tsv"), 0o755)
				installStandinTelemetry(d)
				return d
			},
		},
		{
			name: "missing board dir",
			setup: func() string {
				d := t.TempDir()
				writeTestFile(t, filepath.Join(d, "team.tsv"), "wf-orch\torchestrator\tpi\n")
				installStandinTelemetry(d)
				return d
			},
		},
		{
			name: "board is regular file",
			setup: func() string {
				d := t.TempDir()
				writeTestFile(t, filepath.Join(d, "team.tsv"), "wf-orch\torchestrator\tpi\n")
				writeTestFile(t, filepath.Join(d, "board"), "not a dir\n")
				installStandinTelemetry(d)
				return d
			},
		},
	}

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.setup()
			absD, _ := filepath.Abs(d)
			beforeDir := snapshotDir(t, d)
			beforeProd := snapshotDir(t, product)

			var stdout, stderr bytes.Buffer
			_, err := Run(context.Background(), d, Options{
				Product: product,
				Stdout:  &stdout,
				Stderr:  &stderr,
			})
			if err == nil {
				t.Fatal("expected refusal error")
			}
			if !strings.Contains(err.Error(), absD) {
				t.Fatalf("error %q does not name %q", err.Error(), absD)
			}
			if stdout.Len() != 0 {
				t.Fatalf("expected empty stdout, got %q", stdout.String())
			}
			if !reflect.DeepEqual(beforeDir, snapshotDir(t, d)) {
				t.Fatal("factory folder was modified on refusal")
			}
			if !reflect.DeepEqual(beforeProd, snapshotDir(t, product)) {
				t.Fatal("product folder was modified on refusal")
			}
			if _, statErr := os.Stat(telCalls); !os.IsNotExist(statErr) {
				t.Fatal("bin/factory was invoked on refusal")
			}
			if _, statErr := os.Stat(filepath.Join(d, "state", "telemetry")); !os.IsNotExist(statErr) {
				t.Fatal("state/telemetry was created on refusal")
			}
		})
	}
}

func TestClose_R1_AC2_ProductResolution(t *testing.T) {
	f := newTestFixture(t, "wf-r1-ac2")

	// Without --product: resolves from state/origin.
	var stdout, stderr bytes.Buffer
	res, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err != nil {
		t.Fatalf("Run via state/origin: %v", err)
	}
	if res.Product != f.product {
		t.Fatalf("Product = %q, want %q", res.Product, f.product)
	}
	if _, err := os.Stat(filepath.Join(f.product, "rounds", "wf-r1-ac2", "PLAN.md")); err != nil {
		t.Fatalf("expected kept PLAN.md in origin product: %v", err)
	}

	// With explicit --product <other>: overrides state/origin.
	other := filepath.Join(t.TempDir(), "other-product")
	if err := os.MkdirAll(filepath.Join(other, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Product = other
	res2, err := Run(context.Background(), f.dir, opts)
	if err != nil {
		t.Fatalf("Run via --product: %v", err)
	}
	if res2.Product != other {
		t.Fatalf("Product = %q, want %q", res2.Product, other)
	}
	if _, err := os.Stat(filepath.Join(other, "rounds", "wf-r1-ac2", "PLAN.md")); err != nil {
		t.Fatalf("expected kept PLAN.md in --product override: %v", err)
	}

	// Finding 1.5: when ROUND is unset in factory.env, round name falls back to log.opened.
	t.Run("round name fallback from log.opened", func(t *testing.T) {
		fl := newTestFixture(t, "ignored")
		writeTestFile(t, filepath.Join(fl.dir, "factory.env"), "LOCK_DIR=\""+fl.locks+"\"\n")
		writeTestFile(t, filepath.Join(fl.dir, "board", "events.jsonl"),
			`{"seq":1,"at":"2026-12-09T09:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"wf-from-log","version":"0.5.0"},"text":""}`+"\n")
		var outL, errL bytes.Buffer
		resL, err := Run(context.Background(), fl.dir, fl.defaultOpts(&outL, &errL))
		if err != nil {
			t.Fatalf("Run log.opened fallback: %v", err)
		}
		if resL.Round != "wf-from-log" {
			t.Fatalf("Round = %q, want wf-from-log", resL.Round)
		}
		if _, err := os.Stat(filepath.Join(fl.product, "rounds", "wf-from-log", "PLAN.md")); err != nil {
			t.Fatalf("expected kept PLAN.md under rounds/wf-from-log/: %v", err)
		}
	})
}

func TestClose_R1_AC3_MissingProductRefused(t *testing.T) {
	f := newTestFixture(t, "wf-r1-ac3")
	if err := os.Remove(filepath.Join(f.dir, "state", "origin")); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	_, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), "--product") {
		t.Fatalf("expected error naming --product, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(f.dir, "state", "closed")); !os.IsNotExist(statErr) {
		t.Fatal("state/closed must not be written when product is missing")
	}

	// Succeeds when --product is supplied.
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Product = f.product
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run with --product failed: %v", err)
	}
}

func TestClose_R1_AC4_MissingProductFactoryDir(t *testing.T) {
	f := newTestFixture(t, "wf-r1-ac4")
	missingProd := filepath.Join(t.TempDir(), "does-not-exist")
	emptyProd := t.TempDir()

	for _, target := range []string{missingProd, emptyProd} {
		var stdout, stderr bytes.Buffer
		opts := f.defaultOpts(&stdout, &stderr)
		opts.Product = target
		_, err := Run(context.Background(), f.dir, opts)
		if err == nil || !strings.Contains(err.Error(), target) {
			t.Fatalf("target %q: got err=%v, want error naming target", target, err)
		}
		if _, statErr := os.Stat(filepath.Join(f.dir, "state", "closed")); !os.IsNotExist(statErr) {
			t.Fatalf("target %q: state/closed written on refusal", target)
		}
	}
}

func TestClose_R1_AC5_InvalidRoundSlug(t *testing.T) {
	if got := SlugOf("—"); got != "" {
		t.Fatalf("SlugOf(—) = %q, want empty", got)
	}
	if got := SlugOf("."); got != "" {
		t.Fatalf("SlugOf(.) = %q, want empty", got)
	}
	if got := SlugOf("My Round 0.5!"); got != "my-round-0.5" {
		t.Fatalf("SlugOf(My Round 0.5!) = %q", got)
	}

	for _, badName := range []string{"—", "."} {
		f := newTestFixture(t, badName)
		var stdout, stderr bytes.Buffer
		_, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
		if err == nil {
			t.Fatalf("ROUND=%q: expected refusal", badName)
		}
		if !strings.Contains(err.Error(), badName) || !strings.Contains(err.Error(), "ROUND") || !strings.Contains(err.Error(), "factory.env") {
			t.Fatalf("ROUND=%q: error %q missing round name or ROUND in factory.env", badName, err.Error())
		}
		if _, statErr := os.Stat(filepath.Join(f.product, "rounds")); !os.IsNotExist(statErr) {
			t.Fatalf("ROUND=%q: created rounds/ on refusal", badName)
		}
		if _, statErr := os.Stat(filepath.Join(f.dir, "state", "closed")); !os.IsNotExist(statErr) {
			t.Fatalf("ROUND=%q: wrote state/closed on refusal", badName)
		}
	}
}

func TestClose_R1_AC6_RoundMarkCreationAndReuse(t *testing.T) {
	f := newTestFixture(t, "wf-r1-ac6")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	mark1 := strings.TrimSpace(readTestFile(t, filepath.Join(f.dir, "state", "id")))
	if !regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(mark1) {
		t.Fatalf("state/id = %q, want 16 lowercase hex chars", mark1)
	}
	keptMark := strings.TrimSpace(readTestFile(t, filepath.Join(f.product, "rounds", "wf-r1-ac6", ".round")))
	if keptMark != mark1 {
		t.Fatalf(".round = %q, want %q", keptMark, mark1)
	}

	// Second close reuses the exact same mark.
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	mark2 := strings.TrimSpace(readTestFile(t, filepath.Join(f.dir, "state", "id")))
	if mark2 != mark1 {
		t.Fatalf("second Run changed state/id from %q to %q", mark1, mark2)
	}
}

func TestClose_R1_AC7_RoundConflictGuard(t *testing.T) {
	f1 := newTestFixture(t, "wf-shared-name")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first round Run: %v", err)
	}
	keptDir := filepath.Join(f1.product, "rounds", "wf-shared-name")
	beforeKept := readTestFile(t, filepath.Join(keptDir, "RETRO.md"))

	// Second distinct factory folder with same round name closing into f1.product.
	f2 := newTestFixture(t, "wf-shared-name")
	writeTestFile(t, filepath.Join(f2.dir, "RETRO.md"), "# DIFFERENT RETRO\n")
	opts2 := f2.defaultOpts(&stdout, &stderr)
	opts2.Product = f1.product
	_, err := Run(context.Background(), f2.dir, opts2)
	if err == nil {
		t.Fatal("expected conflict refusal for second factory with same round name")
	}
	if !strings.Contains(err.Error(), keptDir) || !strings.Contains(err.Error(), "ROUND") {
		t.Fatalf("error %q missing %q or ROUND", err.Error(), keptDir)
	}
	if afterKept := readTestFile(t, filepath.Join(keptDir, "RETRO.md")); afterKept != beforeKept {
		t.Fatal("first round's kept RETRO.md was overwritten")
	}
	if _, statErr := os.Stat(filepath.Join(f2.dir, "state", "closed")); !os.IsNotExist(statErr) {
		t.Fatal("second factory wrote state/closed on conflict refusal")
	}
}

func TestClose_R1_AC8_StateWriteFailureRefusesBeforeKeeping(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("chmod read-only test requires non-root user")
	}

	// Case 1: unwritable state/ prevents creating state/id.
	f1 := newTestFixture(t, "wf-r1-ac8-a")
	openLine := f1.dir + "\twf-r1-ac8-a\n"
	writeTestFile(t, filepath.Join(f1.product, ".open-rounds"), openLine)
	stateDir := filepath.Join(f1.dir, "state")
	if err := os.Chmod(stateDir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(stateDir, 0o755) })

	var stdout, stderr bytes.Buffer
	_, err := Run(context.Background(), f1.dir, f1.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), "state/") {
		t.Fatalf("unwritable state/: err=%v, want error naming state/", err)
	}
	if _, statErr := os.Stat(filepath.Join(f1.product, "rounds", "wf-r1-ac8-a")); !os.IsNotExist(statErr) {
		t.Fatal("kept dir created despite state/ write failure")
	}
	if got := readTestFile(t, filepath.Join(f1.product, ".open-rounds")); got != openLine {
		t.Fatalf(".open-rounds changed on failure: %q", got)
	}

	// Case 2: directory at state/close.checkouts prevents atomic write.
	f2 := newTestFixture(t, "wf-r1-ac8-b")
	openLine2 := f2.dir + "\twf-r1-ac8-b\n"
	writeTestFile(t, filepath.Join(f2.product, ".open-rounds"), openLine2)
	if err := os.Mkdir(filepath.Join(f2.dir, "state", "close.checkouts"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err = Run(context.Background(), f2.dir, f2.defaultOpts(&stdout, &stderr))
	if err == nil || !strings.Contains(err.Error(), "state/close.checkouts") {
		t.Fatalf("dir at close.checkouts: err=%v, want error naming state/close.checkouts", err)
	}
	if _, statErr := os.Stat(filepath.Join(f2.product, "rounds", "wf-r1-ac8-b")); !os.IsNotExist(statErr) {
		t.Fatal("kept dir created despite state/close.checkouts failure")
	}
	if _, statErr := os.Stat(filepath.Join(f2.dir, "state", "closed")); !os.IsNotExist(statErr) {
		t.Fatal("state/closed written despite state/close.checkouts failure")
	}
	if got := readTestFile(t, filepath.Join(f2.product, ".open-rounds")); got != openLine2 {
		t.Fatalf(".open-rounds changed on close.checkouts failure: %q", got)
	}
}

func TestClose_R2_AC1_CheckoutDiscoveryAndCheckoutsFile(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac1")
	_, checkout := makeBareAndCheckout(t, "app")
	realCheckout, _ := filepath.EvalSymlinks(checkout)
	wtPath := filepath.Join(f.dir, "wt", "app", "feat-a")
	addWorktree(t, checkout, wtPath, "feat-a", "origin/main")

	priorPath := filepath.Join(t.TempDir(), "prior-repo")
	planRepoPath := filepath.Join(t.TempDir(), "plan-repo")
	boldRepoPath := filepath.Join(t.TempDir(), "bold-repo")
	emptyRepoPath := filepath.Join(t.TempDir(), "anon-repo")

	writeTestFile(t, filepath.Join(f.dir, "state", "close.checkouts"), "prior\t"+priorPath+"/\n")
	plan := "# Plan\n\n" +
		"## Queue\n\n| Item | Name |\n| --- | --- |\n| A | /should/not/be/collected |\n\n" +
		"## Repositories\n\n" +
		"| Short name | Operator's checkout | Base |\n" +
		"| --- | --- | --- |\n" +
		"| `plan-app` | `" + planRepoPath + "/` | origin/main |\n" +
		"| **bold-app** | " + boldRepoPath + "/ | origin/main |\n" +
		"|| `" + emptyRepoPath + "/` | origin/main |\n" +
		"| skipped | relative/not-abs | origin/main |\n\n" +
		"Mentioning " + realCheckout + ", " + priorPath + ", " + planRepoPath + ", " + boldRepoPath + ", " + emptyRepoPath + "\n"
	writeTestFile(t, filepath.Join(f.dir, "PLAN.md"), plan)

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first Run: %v", err)
	}

	gotCheckouts := readTestFile(t, filepath.Join(f.dir, "state", "close.checkouts"))
	wantLines := []string{
		"app\t" + realCheckout,
		"prior\t" + priorPath,
		"plan-app\t" + planRepoPath,
		"bold-app\t" + boldRepoPath,
		"a repository\t" + emptyRepoPath,
	}
	if strings.TrimSuffix(gotCheckouts, "\n") != strings.Join(wantLines, "\n") {
		t.Fatalf("state/close.checkouts:\ngot:\n%s\nwant:\n%s", gotCheckouts, strings.Join(wantLines, "\n"))
	}
	if strings.Contains(gotCheckouts, "/should/not/be/collected") || strings.Contains(gotCheckouts, "relative/not-abs") {
		t.Fatalf("state/close.checkouts included non-checkout paths:\n%s", gotCheckouts)
	}

	// Remove the worktree from wt/ and re-close: scrubbing must still use state/close.checkouts.
	runGit(t, checkout, "worktree", "remove", "--", wtPath)
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("second Run after wt removal: %v", err)
	}
	keptPlan := readTestFile(t, filepath.Join(f.product, "rounds", "wf-r2-ac1", "PLAN.md"))
	for _, raw := range []string{realCheckout, priorPath, planRepoPath, boldRepoPath, emptyRepoPath} {
		if strings.Contains(keptPlan, raw) {
			t.Fatalf("kept PLAN.md still contains raw path %q:\n%s", raw, keptPlan)
		}
	}
	for _, want := range []string{"<the checkout of app>", "<the checkout of prior>", "<the checkout of plan-app>", "<the checkout of bold-app>", "<the checkout of a repository>"} {
		if !strings.Contains(keptPlan, want) {
			t.Fatalf("kept PLAN.md missing %q:\n%s", want, keptPlan)
		}
	}
}

func TestClose_R2_AC2_ScrubberReplacesLocalPaths(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac2")
	fakeHome := filepath.Join(t.TempDir(), "home-user")
	t.Setenv("HOME", fakeHome+"/") // trailing slash must be stripped per finding 0.4

	checkoutReal := filepath.Join(fakeHome, "dev", "my-app")
	checkoutLink := filepath.Join(fakeHome, "dev", "my-app-link")
	if err := os.MkdirAll(checkoutReal, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkoutReal, checkoutLink); err != nil {
		t.Fatal(err)
	}
	aliasFactory := filepath.Join(fakeHome, "alias-factory")

	writeTestFile(t, filepath.Join(f.dir, "state", "close.checkouts"), "app\t"+checkoutLink+"\n")
	writeTestFile(t, filepath.Join(f.dir, "PLAN.md"),
		"Factory folder: `"+aliasFactory+"/`\n"+
			"Direct: "+f.dir+"\nCheckout link: "+checkoutLink+"\nCheckout real: "+checkoutReal+"\nHome file: "+fakeHome+"/notes.txt\n")
	writeTestFile(t, filepath.Join(f.dir, "RETRO.md"),
		"# Retro\nPath "+f.dir+" and "+checkoutReal+" and "+fakeHome+"/secret\n\n## Actions\n| Action |\n| --- |\n| Done |\n")

	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Metrics = func(_ context.Context, _ string) (string, error) {
		return "Numbers from " + f.dir + " checkout " + checkoutLink + " home " + fakeHome + "/x\n", nil
	}
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}

	keptDir := filepath.Join(f.product, "rounds", "wf-r2-ac2")
	for _, name := range []string{"PLAN.md", "RETRO.md", "numbers.txt"} {
		body := readTestFile(t, filepath.Join(keptDir, name))
		for _, forbidden := range []string{f.dir, aliasFactory, checkoutLink, checkoutReal, fakeHome} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("%s still contains raw path %q:\n%s", name, forbidden, body)
			}
		}
		if !strings.Contains(body, "<the folder of the round>") || !strings.Contains(body, "<the checkout of app>") || !strings.Contains(body, "~/") {
			t.Fatalf("%s missing expected scrubbed placeholders:\n%s", name, body)
		}
	}
}

func TestClose_R2_AC2_ScrubberUnderSymlinkedParent(t *testing.T) {
	// Reproduce the macOS /var -> /private/var layout on Linux by placing
	// factory, HOME, and checkouts under a symlinked parent folder.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	realBase := filepath.Join(root, "private-root", "base")
	linkBase := filepath.Join(root, "base")
	if err := os.MkdirAll(realBase, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realBase, linkBase); err != nil {
		t.Fatal(err)
	}

	fakeHome := filepath.Join(linkBase, "home-user")
	realHome := filepath.Join(realBase, "home-user")
	if err := os.MkdirAll(fakeHome, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", fakeHome+"/")

	factoryDir := filepath.Join(linkBase, "factory-round")
	factoryReal := filepath.Join(realBase, "factory-round")
	for _, sub := range []string{"board", "state", "bin"} {
		if err := os.MkdirAll(filepath.Join(factoryDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	locks := filepath.Join(realBase, "locks")
	product := filepath.Join(realBase, "product")
	if err := os.MkdirAll(locks, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(product, "factory"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(factoryDir, "team.tsv"), "wf-orchestrator\torchestrator\tpi\n")
	writeTestFile(t, filepath.Join(factoryDir, "factory.env"), "ROUND=\"wf-r2-ac2-link\"\nLOCK_DIR=\""+locks+"\"\n")
	writeTestFile(t, filepath.Join(factoryDir, "state", "origin"), "product: "+product+"\n")

	// (1) Symlinked checkout under symlinked HOME (the exact macOS CI failure):
	// checkoutLink -> checkoutTarget (under linkBase), whose EvalSymlinks is checkoutReal (under realBase).
	checkoutTarget := filepath.Join(fakeHome, "dev", "my-app")
	checkoutReal := filepath.Join(realHome, "dev", "my-app")
	checkoutLink := filepath.Join(fakeHome, "dev", "my-app-link")
	if err := os.MkdirAll(checkoutTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(checkoutTarget, checkoutLink); err != nil {
		t.Fatal(err)
	}

	// (2) Real git checkout under symlinked HOME: git worktree list --porcelain
	// reports gitAppReal (under realBase), while docs may spell it via fakeHome.
	gitBare := filepath.Join(realBase, "git-app.git")
	gitAppLink := filepath.Join(fakeHome, "dev", "git-app")
	gitAppReal := filepath.Join(realHome, "dev", "git-app")
	if err := os.MkdirAll(gitBare, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, gitBare, "init", "--bare", "-b", "main")
	runGit(t, filepath.Dir(gitAppLink), "clone", gitBare, gitAppLink)
	writeTestFile(t, filepath.Join(gitAppLink, "README.md"), "hello\n")
	runGit(t, gitAppLink, "add", "README.md")
	runGit(t, gitAppLink, "commit", "-m", "init")
	runGit(t, gitAppLink, "push", "-u", "origin", "main")
	runGit(t, gitAppLink, "remote", "set-head", "origin", "main")
	addWorktree(t, gitAppLink, filepath.Join(factoryDir, "wt", "gitapp", "feat-a"), "feat-a", "origin/main")

	// (3) Relative symlinked checkout outside HOME under symlinked parent.
	extTarget := filepath.Join(linkBase, "repos", "ext-app")
	extReal := filepath.Join(realBase, "repos", "ext-app")
	extLink := filepath.Join(linkBase, "repos", "ext-app-link")
	if err := os.MkdirAll(extTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("ext-app", extLink); err != nil {
		t.Fatal(err)
	}

	aliasFactory := filepath.Join(fakeHome, "alias-factory")
	aliasFactoryReal := filepath.Join(realHome, "alias-factory")
	writeTestFile(t, filepath.Join(factoryDir, "state", "close.checkouts"),
		"app\t"+checkoutLink+"\next\t"+extLink+"\n")
	writeTestFile(t, filepath.Join(factoryDir, "PLAN.md"),
		"Factory folder: `"+aliasFactory+"/`\n"+
			"Factory alias real: "+aliasFactoryReal+"\n"+
			"Factory link: "+factoryDir+"\n"+
			"Factory real: "+factoryReal+"\n"+
			"App link: "+checkoutLink+"\n"+
			"App target: "+checkoutTarget+"\n"+
			"App real: "+checkoutReal+"\n"+
			"GitApp link: "+gitAppLink+"/README.md\n"+
			"GitApp real: "+gitAppReal+"/README.md\n"+
			"Ext link: "+extLink+"\n"+
			"Ext target: "+extTarget+"\n"+
			"Ext real: "+extReal+"\n"+
			"Home link: "+fakeHome+"/notes.txt\n"+
			"Home real: "+realHome+"/real-notes.txt\n")
	writeTestFile(t, filepath.Join(factoryDir, "RETRO.md"),
		"# Retro\n"+
			"Path "+factoryDir+" and "+factoryReal+"\n"+
			"App "+checkoutTarget+" and "+checkoutReal+" and "+checkoutLink+"\n"+
			"GitApp "+gitAppLink+"/README.md and "+gitAppReal+"/README.md\n"+
			"Ext "+extLink+" and "+extTarget+" and "+extReal+"\n"+
			"Home "+fakeHome+"/secret and "+realHome+"/real-secret\n\n"+
			"## Actions\n| Action |\n| --- |\n| Done |\n")

	var stdout, stderr bytes.Buffer
	opts := Options{
		Now:  func() time.Time { return time.Date(2026, 12, 9, 12, 34, 0, 0, time.UTC) },
		Zone: time.UTC,
		Fetch: func(_ context.Context, _, _ string) error {
			return nil
		},
		Metrics: func(_ context.Context, _ string) (string, error) {
			return "Metrics " + factoryDir + " " + factoryReal + " " + checkoutTarget + " " + gitAppLink + " " + extTarget + " " + fakeHome + "/x " + realHome + "/y\n", nil
		},
		Stdout: &stdout,
		Stderr: &stderr,
	}
	if _, err := Run(context.Background(), factoryDir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}

	keptDir := filepath.Join(product, "rounds", "wf-r2-ac2-link")
	forbidden := []string{
		factoryDir, factoryReal, aliasFactory, aliasFactoryReal,
		checkoutLink, checkoutTarget, checkoutReal,
		gitAppLink, gitAppReal,
		extLink, extTarget, extReal,
		fakeHome, realHome,
	}
	for _, name := range []string{"PLAN.md", "RETRO.md", "numbers.txt"} {
		body := readTestFile(t, filepath.Join(keptDir, name))
		for _, raw := range forbidden {
			if strings.Contains(body, raw) {
				t.Fatalf("%s still contains raw path %q:\n%s", name, raw, body)
			}
		}
	}

	wantRetro := "# Retro\n" +
		"Path <the folder of the round> and <the folder of the round>\n" +
		"App <the checkout of app> and <the checkout of app> and <the checkout of app>\n" +
		"GitApp <the checkout of gitapp>/README.md and <the checkout of gitapp>/README.md\n" +
		"Ext <the checkout of ext> and <the checkout of ext> and <the checkout of ext>\n" +
		"Home ~/secret and ~/real-secret\n\n" +
		"## Actions\n| Action |\n| --- |\n| Done |\n"
	if got := readTestFile(t, filepath.Join(keptDir, "RETRO.md")); got != wantRetro {
		t.Fatalf("RETRO.md scrubbed mismatch:\ngot:\n%s\nwant:\n%s", got, wantRetro)
	}

	wantPlan := "Factory folder: `<the folder of the round>/`\n" +
		"Factory alias real: <the folder of the round>\n" +
		"Factory link: <the folder of the round>\n" +
		"Factory real: <the folder of the round>\n" +
		"App link: <the checkout of app>\n" +
		"App target: <the checkout of app>\n" +
		"App real: <the checkout of app>\n" +
		"GitApp link: <the checkout of gitapp>/README.md\n" +
		"GitApp real: <the checkout of gitapp>/README.md\n" +
		"Ext link: <the checkout of ext>\n" +
		"Ext target: <the checkout of ext>\n" +
		"Ext real: <the checkout of ext>\n" +
		"Home link: ~/notes.txt\n" +
		"Home real: ~/real-notes.txt\n"
	if got := readTestFile(t, filepath.Join(keptDir, "PLAN.md")); got != wantPlan {
		t.Fatalf("PLAN.md scrubbed mismatch:\ngot:\n%s\nwant:\n%s", got, wantPlan)
	}

	wantNumbers := "Metrics <the folder of the round> <the folder of the round> <the checkout of app> <the checkout of gitapp> <the checkout of ext> ~/x ~/y\n"
	if got := readTestFile(t, filepath.Join(keptDir, "numbers.txt")); got != wantNumbers {
		t.Fatalf("numbers.txt scrubbed mismatch:\ngot:\n%s\nwant:\n%s", got, wantNumbers)
	}
}

func TestClose_R2_AC3_KeepAndOverwriteRetroAndPlan(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac3")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	writeTestFile(t, filepath.Join(f.dir, "RETRO.md"), "# Updated Retro\nFrom "+f.dir+"\n\n## Actions\n| Action |\n| --- |\n| Updated |\n")
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("second Run: %v", err)
	}
	kept := filepath.Join(f.product, "rounds", "wf-r2-ac3")
	gotRetro := readTestFile(t, filepath.Join(kept, "RETRO.md"))
	if !strings.Contains(gotRetro, "# Updated Retro") || !strings.Contains(gotRetro, "<the folder of the round>") {
		t.Fatalf("RETRO.md not updated/scrubbed:\n%s", gotRetro)
	}
	wantLine := "  kept in " + kept + ": RETRO.md PLAN.md numbers.txt\n"
	if !strings.Contains(stdout.String(), wantLine) {
		t.Fatalf("stdout missing %q:\n%s", wantLine, stdout.String())
	}
}

func TestClose_R2_AC4_MissingRetroOrPlanDeletesPriorCopy(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac4")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	keptRetro := filepath.Join(f.product, "rounds", "wf-r2-ac4", "RETRO.md")
	keptPlan := filepath.Join(f.product, "rounds", "wf-r2-ac4", "PLAN.md")
	if _, err := os.Stat(keptRetro); err != nil {
		t.Fatalf("first Run did not keep RETRO.md: %v", err)
	}
	if _, err := os.Stat(keptPlan); err != nil {
		t.Fatalf("first Run did not keep PLAN.md: %v", err)
	}

	if err := os.Remove(filepath.Join(f.dir, "RETRO.md")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(f.dir, "PLAN.md")); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("second Run without RETRO.md/PLAN.md: %v", err)
	}
	if _, err := os.Stat(keptRetro); !os.IsNotExist(err) {
		t.Fatalf("prior kept RETRO.md was not removed: %v", err)
	}
	if _, err := os.Stat(keptPlan); !os.IsNotExist(err) {
		t.Fatalf("prior kept PLAN.md was not removed: %v", err)
	}
	if !strings.Contains(stdout.String(), "RETRO.md is not in this folder: nothing of it is kept") {
		t.Fatalf("stdout missing missing-RETRO notice:\n%s", stdout.String())
	}
	if !strings.Contains(stdout.String(), "PLAN.md is not in this folder: nothing of it is kept") {
		t.Fatalf("stdout missing missing-PLAN notice:\n%s", stdout.String())
	}
}

func TestClose_R2_AC5_RetroHasActionNotice(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac5")
	writeTestFile(t, filepath.Join(f.dir, "RETRO.md"),
		"# Retro\n\n## Actions\n\n| Action | Owner | Check |\n| --- | --- | --- |\n| | | |\n")

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("empty actions Run: %v", err)
	}
	if !strings.Contains(stdout.String(), "RETRO.md has no action") {
		t.Fatalf("expected no-action notice when table empty:\n%s", stdout.String())
	}

	writeTestFile(t, filepath.Join(f.dir, "RETRO.md"),
		"# Retro\n\n## Actions\n\n| Action | Owner | Check |\n| --- | --- | --- |\n| Tighten lint | wf-impl | lint.sh |\n")
	stdout.Reset()
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("filled actions Run: %v", err)
	}
	if strings.Contains(stdout.String(), "RETRO.md has no action") {
		t.Fatalf("unexpected no-action notice when action exists:\n%s", stdout.String())
	}
}

func TestClose_R2_AC6_MetricsKeptAndScrubbed(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac6")
	var stdout, stderr bytes.Buffer
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Metrics = func(_ context.Context, gotDir string) (string, error) {
		if gotDir != f.dir {
			t.Errorf("Metrics dir = %q, want %q", gotDir, f.dir)
		}
		return "## Numbers of the round\n\nFrom " + f.dir + "\n", nil
	}
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("Run: %v", err)
	}
	keptNumbers := filepath.Join(f.product, "rounds", "wf-r2-ac6", "numbers.txt")
	got := readTestFile(t, keptNumbers)
	if got != "## Numbers of the round\n\nFrom <the folder of the round>\n" {
		t.Fatalf("kept numbers.txt:\n%s", got)
	}
	if !strings.Contains(stdout.String(), "numbers.txt") {
		t.Fatalf("stdout does not list numbers.txt:\n%s", stdout.String())
	}
}

func TestClose_R2_AC7_MetricsFailureDeletesPriorNumbers(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac7")
	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("first Run: %v", err)
	}
	keptNumbers := filepath.Join(f.product, "rounds", "wf-r2-ac7", "numbers.txt")
	if _, err := os.Stat(keptNumbers); err != nil {
		t.Fatalf("first Run did not keep numbers.txt: %v", err)
	}

	stdout.Reset()
	opts := f.defaultOpts(&stdout, &stderr)
	opts.Metrics = func(_ context.Context, _ string) (string, error) {
		return "", errors.New("line 3: corrupt event (run factory log verify)")
	}
	if _, err := Run(context.Background(), f.dir, opts); err != nil {
		t.Fatalf("second Run with failing metrics must still succeed, got: %v", err)
	}
	if _, err := os.Stat(keptNumbers); !os.IsNotExist(err) {
		t.Fatalf("prior numbers.txt was not removed on metrics failure: %v", err)
	}
	if !strings.Contains(stdout.String(), "numbers.txt was not kept:") || !strings.Contains(stdout.String(), "corrupt event") {
		t.Fatalf("stdout missing failure notice:\n%s", stdout.String())
	}
}

func TestClose_R2_AC8_ProductLeftUncommittedWithReminder(t *testing.T) {
	f := newTestFixture(t, "wf-r2-ac8")
	// Make product a real git repository.
	runGit(t, f.product, "init", "-b", "main")
	writeTestFile(t, filepath.Join(f.product, "factory", "README.md"), "product\n")
	runGit(t, f.product, "add", ".")
	runGit(t, f.product, "commit", "-m", "init product")
	headBefore := runGit(t, f.product, "rev-parse", "HEAD")

	var stdout, stderr bytes.Buffer
	if _, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	headAfter := runGit(t, f.product, "rev-parse", "HEAD")
	if headAfter != headBefore {
		t.Fatalf("product HEAD changed from %s to %s", headBefore, headAfter)
	}
	lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, f.product) || !strings.Contains(last, "not committed") {
		t.Fatalf("final line %q does not name %q and uncommitted changes", last, f.product)
	}
}
