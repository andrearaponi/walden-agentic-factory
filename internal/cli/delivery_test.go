package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

// integrateItem puts item id into phase integrated in repo using its worktree
// and _integration worktree, returning the merge commit hash.
func (f *fixture) integrateItem(id, repo, name string) string {
	f.t.Helper()
	dir := f.worktree(repo, name)
	integration := f.at("wt", repo, "_integration")
	if _, err := os.Stat(integration); os.IsNotExist(err) {
		integration = f.worktree(repo, "_integration")
	}
	f.addItem(id, name, name, repo)
	c := f.commit(dir, id+".txt", id+"\n")
	f.ok(pOrch, "merge", "request", id)
	f.mergeInto(integration, c)
	f.ok(noPane, "merge", "done", id)
	return f.head(integration)
}

func TestCommands_R2_AC11_DeliveryMergedOnlyAssistant(t *testing.T) {
	f := newFixture(t)
	head := f.integrateItem("A", "walden-factory", "event-log")

	for _, tc := range []struct {
		pane, role string
	}{
		{pOrch, "orchestrator"},
		{pSpec, "spec"},
		{pImpl, "implementer"},
		{pRev, "reviewer"},
		{pTester, "tester"},
	} {
		r := f.refused(tc.pane, []string{"delivery", "merged", head})
		wantNext := "\nnext: factory help " + tc.role + "\n"
		if !strings.HasSuffix(r.stderr, wantNext) {
			t.Errorf("pane %s (%s): stderr:\n%s\nwant suffix %q", tc.pane, tc.role, r.stderr, wantNext)
		}
	}

	r := f.refused("w9:p9", []string{"delivery", "merged", head}, "identity")
	if !strings.HasSuffix(r.stderr, "\nnext: factory --help\n") {
		t.Errorf("foreign pane stderr:\n%s\nwant suffix next: factory --help", r.stderr)
	}

	f.ok(noPane, "delivery", "merged", head)
	wantEvent(t, f.last(), "delivery.merged", "assistant", "", `{"head":"`+head+`"}`)
}

func TestCommands_R14_AC1_DeliveryMergedFieldsAndFiles(t *testing.T) {
	t.Run("full options and state transition", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		f.addItem("B", "board-views", "board-views", "walden-factory")
		f.assigned("B", "wf-reviewer", "review", "code")

		r := f.ok(noPane, "delivery", "merged", head[:7],
			"--outcome", "merged",
			"--link", "https://example.test/pr/7",
			"--text", "PR #7")
		if r.stderr != "" {
			t.Fatalf("unexpected stderr: %q", r.stderr)
		}
		ev := f.last()
		wantEvent(t, ev, "delivery.merged", "assistant", "",
			`{"head":"`+head+`","outcome":"merged","link":"https://example.test/pr/7"}`)
		if ev.Text != "PR #7" {
			t.Fatalf("text = %q, want %q", ev.Text, "PR #7")
		}
		if got := f.item("A").Phase; got != "delivered" {
			t.Fatalf("item A phase = %q, want delivered", got)
		}
		if got := f.item("B").Phase; got != "review" {
			t.Fatalf("item B phase = %q, want review", got)
		}
	})

	t.Run("optional fields omitted", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")

		// Uppercase hex prefix still resolves to lowercase 40-digit commit hash.
		f.ok(noPane, "delivery", "merged", strings.ToUpper(head[:7]))
		ev := f.last()
		wantEvent(t, ev, "delivery.merged", "assistant", "", `{"head":"`+head+`"}`)
		if ev.Text != "" {
			t.Fatalf("text = %q, want empty", ev.Text)
		}
		data := dataOf(t, ev)
		if _, hasOutcome := data["outcome"]; hasOutcome {
			t.Fatalf("unexpected outcome in data: %v", data)
		}
		if _, hasLink := data["link"]; hasLink {
			t.Fatalf("unexpected link in data: %v", data)
		}
	})

	t.Run("view error warns and exits 0", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		testHook = func(c *Context) {
			c.views = func(board.Event, *board.State) error {
				return errors.New("board/STATUS.md: write failed; event is in the log and must not be written again")
			}
		}
		defer func() { testHook = nil }()

		r := f.ok(noPane, "delivery", "merged", head[:7])
		if r.stdout != "delivered: A\n" {
			t.Fatalf("stdout = %q, want delivered: A", r.stdout)
		}
		if !strings.Contains(r.stderr, "board/STATUS.md") || !strings.Contains(r.stderr, "not be written again") {
			t.Fatalf("stderr missing view warning: %q", r.stderr)
		}
		wantEvent(t, f.last(), "delivery.merged", "assistant", "", `{"head":"`+head+`"}`)
	})

	t.Run("file verbatim and survives removal", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		body := "Merged `v0.6.0` with $VAR | \"quotes\" and UTF-8: caffè.\n\nSecond paragraph.\n"
		path := f.file("delivery.md", body)

		f.ok(noPane, "delivery", "merged", head, "--file", path)
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if got := f.last().Text; got != body {
			t.Fatalf("text = %q, want %q", got, body)
		}
	})

	t.Run("stdin verbatim", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		body := "From stdin: `cmd` $HOME | café\n\nLine 2.\n"
		f.stdin = body

		f.ok(noPane, "delivery", "merged", head, "--file", "-")
		if got := f.last().Text; got != body {
			t.Fatalf("text = %q, want %q", got, body)
		}
	})

	t.Run("wrong text flags", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		path := f.file("note.md", "hi")
		f.wrong(noPane, []string{"delivery", "merged", head, "--text", "a", "--file", path}, "usage: factory delivery merged")
		missing := filepath.Join(t.TempDir(), "missing.md")
		f.wrong(noPane, []string{"delivery", "merged", head, "--file", missing}, missing, "usage: factory delivery merged")
	})
}

func TestCommands_R14_AC2_DeliveryMergedPrintsDeliveredIDs(t *testing.T) {
	t.Run("alphabetical item order", func(t *testing.T) {
		f := newFixture(t)
		f.integrateItem("A", "walden-factory", "feat-a")
		f.addItem("B", "feat-b", "feat-b", "walden-factory")
		f.assigned("B", "wf-reviewer", "review", "code")
		headC := f.integrateItem("C", "walden-factory", "feat-c")

		r := f.ok(noPane, "delivery", "merged", headC)
		if r.stderr != "" {
			t.Fatalf("unexpected stderr: %q", r.stderr)
		}
		if r.stdout != "delivered: A, C\n" {
			t.Fatalf("stdout = %q, want %q", r.stdout, "delivered: A, C\n")
		}
		if strings.Contains(r.stdout, "B") {
			t.Fatalf("stdout unexpectedly names B: %q", r.stdout)
		}
	})

	t.Run("non-alphabetical item.added order", func(t *testing.T) {
		f := newFixture(t)
		f.integrateItem("C", "walden-factory", "feat-c")
		f.addItem("B", "feat-b", "feat-b", "walden-factory")
		f.assigned("B", "wf-reviewer", "review", "code")
		headA := f.integrateItem("A", "walden-factory", "feat-a")

		r := f.ok(noPane, "delivery", "merged", headA)
		if r.stderr != "" {
			t.Fatalf("unexpected stderr: %q", r.stderr)
		}
		if r.stdout != "delivered: C, A\n" {
			t.Fatalf("stdout = %q, want %q", r.stdout, "delivered: C, A\n")
		}
		if strings.Contains(r.stdout, "B") {
			t.Fatalf("stdout unexpectedly names B: %q", r.stdout)
		}
	})
}

func TestCommands_R14_AC3_DeliveryMergedWrongHead(t *testing.T) {
	f := newFixture(t)
	head := f.integrateItem("A", "walden-factory", "event-log")
	f.herdr.ResetCalls()
	outPath := filepath.Join(t.TempDir(), "x")

	for _, call := range [][]string{
		{"delivery", "merged", "HEAD"},
		{"delivery", "merged", "012345"},
		{"delivery", "merged", "--", "--output=" + outPath},
		{"delivery", "merged"},
		{"delivery", "merged", head, "extra"},
	} {
		// Use an unknown pane to also prove shape check runs before Herdr and git.
		f.wrong("w9:p9", call, "usage: factory delivery merged")
	}
	if _, err := os.Stat(outPath); !os.IsNotExist(err) {
		t.Fatalf("unexpected file %s created", outPath)
	}
	if got := f.herdr.Calls(); len(got) != 0 {
		t.Fatalf("wrong head called Herdr: %v", got)
	}
}

func TestCommands_R14_AC4_DeliveryMergedNeedsIntegrated(t *testing.T) {
	const sha = "0123456"

	t.Run("empty log", func(t *testing.T) {
		f := newFixture(t)
		r := f.refused(noPane, []string{"delivery", "merged", sha}, "integrated")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}
	})

	t.Run("only review and ready", func(t *testing.T) {
		f := newFixture(t)
		dirA := f.worktree("walden-factory", "feat-a")
		f.worktree("walden-factory", "_integration")
		f.addItem("A", "feat-a", "feat-a", "walden-factory")
		f.assigned("A", "wf-reviewer", "review", "code")
		f.addItem("B", "feat-b", "feat-b", "walden-factory")
		dirB := f.worktree("walden-factory", "feat-b")
		f.commit(dirB, "b.txt", "b\n")
		f.ok(pOrch, "merge", "request", "B")
		_ = dirA

		r := f.refused(noPane, []string{"delivery", "merged", f.head(dirB)}, "integrated")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}
	})

	t.Run("second delivery merged after delivered", func(t *testing.T) {
		f := newFixture(t)
		head := f.integrateItem("A", "walden-factory", "event-log")
		f.ok(noPane, "delivery", "merged", head)

		r := f.refused(noPane, []string{"delivery", "merged", head}, "integrated")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}
	})
}

func TestCommands_R14_AC5_DeliveryMergedResolvesInGit(t *testing.T) {
	t.Run("single repo absent commit", func(t *testing.T) {
		f := newFixture(t)
		f.integrateItem("A", "walden-factory", "event-log")
		r := f.refused(noPane, []string{"delivery", "merged", "0123abc"}, "0123abc", "walden-factory")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}
	})

	t.Run("two repos commit in one and absent commit", func(t *testing.T) {
		f := newFixture(t)
		f.integrateItem("A", "walden", "feat-a")
		headWF := f.integrateItem("B", "walden-factory", "feat-b")

		r := f.refused(noPane, []string{"delivery", "merged", "0123abc"}, "0123abc", "walden", "walden-factory")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}

		// Commit present only in walden-factory resolves and records 40-digit hash.
		f.ok(noPane, "delivery", "merged", headWF[:7])
		wantEvent(t, f.last(), "delivery.merged", "assistant", "", `{"head":"`+headWF+`"}`)
	})

	t.Run("zero worktrees on disk names head and repos", func(t *testing.T) {
		f := newFixture(t)
		const sha = "0123456789abcdef0123456789abcdef01234567"
		const tree = "fedcba9876543210fedcba9876543210fedcba98"
		f.addItem("A", "event-log", "event-log", "walden-factory")
		f.put("wf-orchestrator", "merge.requested", "A", map[string]any{
			"repo": "walden-factory", "branch": "event-log", "commit": sha, "against": sha, "tree": tree,
		}, "")
		f.put("assistant", "merge.done", "A", map[string]any{
			"repo": "walden-factory", "commit": sha, "tree": tree, "as_predicted": true,
		}, "")

		r := f.refused(noPane, []string{"delivery", "merged", "0123abc"}, "0123abc", "walden-factory")
		if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
			t.Fatalf("stderr:\n%s", r.stderr)
		}
	})

	t.Run("resolves via _main when item and _integration worktrees are absent", func(t *testing.T) {
		f := newFixture(t)
		mainWT := f.worktree("walden-factory", "_main")
		mainHead := f.head(mainWT)
		const tree = "fedcba9876543210fedcba9876543210fedcba98"
		f.addItem("A", "event-log", "event-log", "walden-factory")
		f.put("wf-orchestrator", "merge.requested", "A", map[string]any{
			"repo": "walden-factory", "branch": "event-log", "commit": mainHead, "against": mainHead, "tree": tree,
		}, "")
		f.put("assistant", "merge.done", "A", map[string]any{
			"repo": "walden-factory", "commit": mainHead, "tree": tree, "as_predicted": true,
		}, "")

		f.ok(noPane, "delivery", "merged", mainHead[:7])
		wantEvent(t, f.last(), "delivery.merged", "assistant", "", `{"head":"`+mainHead+`"}`)
	})

	t.Run("resolves via item worktree when _main and _integration are absent", func(t *testing.T) {
		f := newFixture(t)
		itemWT := f.worktree("walden-factory", "event-log")
		itemHead := f.commit(itemWT, "item.txt", "item\n")
		const tree = "fedcba9876543210fedcba9876543210fedcba98"
		f.addItem("A", "event-log", "event-log", "walden-factory")
		f.put("wf-orchestrator", "merge.requested", "A", map[string]any{
			"repo": "walden-factory", "branch": "event-log", "commit": itemHead, "against": itemHead, "tree": tree,
		}, "")
		f.put("assistant", "merge.done", "A", map[string]any{
			"repo": "walden-factory", "commit": itemHead, "tree": tree, "as_predicted": true,
		}, "")

		f.ok(noPane, "delivery", "merged", itemHead[:7])
		wantEvent(t, f.last(), "delivery.merged", "assistant", "", `{"head":"`+itemHead+`"}`)
	})
}

func TestCommands_R14_AC6_DeliveryHelp(t *testing.T) {
	f := newFixture(t)
	before := f.logBytes()

	rGroup := f.ok(noPane, "delivery", "--help")
	if rGroup.stderr != "" {
		t.Fatalf("delivery --help stderr: %q", rGroup.stderr)
	}
	if !strings.Contains(rGroup.stdout, "usage: factory delivery <command> [options]") ||
		!strings.Contains(rGroup.stdout, "delivery merged") {
		t.Fatalf("delivery --help stdout:\n%s", rGroup.stdout)
	}

	rCmd := f.ok(noPane, "delivery", "merged", "--help")
	if rCmd.stderr != "" {
		t.Fatalf("delivery merged --help stderr: %q", rCmd.stderr)
	}
	if !strings.Contains(rCmd.stdout, "usage: factory delivery merged") {
		t.Fatalf("delivery merged --help stdout:\n%s", rCmd.stdout)
	}

	f.wrong(noPane, []string{"delivery"}, "usage: factory delivery")

	if f.logBytes() != before {
		t.Fatal("the log changed during --help")
	}
}

func TestCommands_R14_AC7_DeliveryHelpPerRole(t *testing.T) {
	f := newFixture(t)
	names, _, example := listed(t, f, "assistant")
	if !contains(names, "delivery merged") {
		t.Fatalf("help assistant missing delivery merged: %v", names)
	}
	if !strings.HasPrefix(example["delivery merged"], "factory delivery merged ") {
		t.Fatalf("help assistant delivery merged example = %q", example["delivery merged"])
	}
	f.ok(noPane, append(words(example["delivery merged"])[1:], "--help")...)

	for _, role := range []string{"orchestrator", "spec", "implementer", "reviewer", "tester"} {
		names, _, _ := listed(t, f, role)
		if contains(names, "delivery merged") {
			t.Errorf("help %s unexpectedly lists delivery merged: %v", role, names)
		}
	}
}

func TestCommands_R10_AC6_DeliveryMergedNoPrompt(t *testing.T) {
	f := newFixture(t)
	head := f.integrateItem("A", "walden-factory", "event-log")
	f.ok(noPane, "delivery", "merged", head)
	if got := f.herdr.Accepted(); len(got) != 0 {
		t.Fatalf("delivery merged sent Herdr prompts/notifications: %v", got)
	}
}

func TestCommands_R12_AC2_DeliveryMerged(t *testing.T) {
	f := newFixture(t)
	head := f.integrateItem("A", "walden-factory", "event-log")

	for _, tc := range []struct {
		name, pane string
		call       []string
		next       string
	}{
		{"orchestrator pane", pOrch, []string{"delivery", "merged", head}, "factory help orchestrator"},
		{"reviewer pane", pRev, []string{"delivery", "merged", head}, "factory help reviewer"},
		{"foreign pane", "w9:p9", []string{"delivery", "merged", head}, "factory --help"},
		{"absent commit", noPane, []string{"delivery", "merged", "0123abc"}, "factory help assistant"},
	} {
		r := f.refused(tc.pane, tc.call)
		if !strings.HasSuffix(r.stderr, "\nnext: "+tc.next+"\n") {
			t.Errorf("%s: stderr:\n%s\nwant next: %s", tc.name, r.stderr, tc.next)
		}
	}

	// After A is delivered, no integrated item remains.
	f.ok(noPane, "delivery", "merged", head)
	r := f.refused(noPane, []string{"delivery", "merged", head}, "integrated")
	if !strings.HasSuffix(r.stderr, "\nnext: factory help assistant\n") {
		t.Errorf("no integrated item: stderr:\n%s\nwant next: factory help assistant", r.stderr)
	}
}

func TestCommands_R12_AC3_DeliveryMergedHelp(t *testing.T) {
	f := newFixture(t)
	before := f.logBytes()
	r := f.ok(pRev, "delivery", "merged", "--help")
	if !strings.HasPrefix(r.stdout, "usage: factory delivery merged") {
		t.Fatalf("delivery merged --help: %q", r.stdout)
	}
	rGroup := f.ok(pRev, "delivery", "--help")
	if !strings.HasPrefix(rGroup.stdout, "usage: factory delivery") {
		t.Fatalf("delivery --help: %q", rGroup.stdout)
	}
	if f.logBytes() != before {
		t.Fatal("the log grew")
	}
}

func TestCommands_EndToEnd_DeliveryMerged(t *testing.T) {
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	shBin, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	binPath := filepath.Join(root, "bin-out", "factory")
	build(t, binPath)

	// Isolated git configuration for every git call and child binary call.
	gitConfig := filepath.Join(root, "gitconfig")
	if err := os.WriteFile(gitConfig, []byte("[user]\n\tname = Test\n\temail = test@example.invalid\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	childHome := t.TempDir()
	childPath := strings.Join([]string{filepath.Dir(gitBin), filepath.Dir(shBin)}, string(os.PathListSeparator))
	baseEnv := []string{
		"PATH=" + childPath,
		"HOME=" + childHome,
		"GIT_CONFIG_GLOBAL=" + gitConfig,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0",
		"OTEL_EXPORTER_OTLP_ENDPOINT=",
		"OTEL_SDK_DISABLED=",
	}

	runGit := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, append([]string{"-C", dir}, args...)...)
		cmd.Env = baseEnv
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}

	// Bare origin, operator checkout with origin/HEAD -> main, switched to scratch branch.
	gitRoot := filepath.Join(root, "git")
	bare := filepath.Join(gitRoot, "app.git")
	checkout := filepath.Join(gitRoot, "app")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(bare, "init", "--bare", "-b", "main")
	runGit(gitRoot, "clone", bare, checkout)
	if err := os.WriteFile(filepath.Join(checkout, "f.txt"), []byte("init\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(checkout, "add", "f.txt")
	runGit(checkout, "commit", "-m", "init")
	runGit(checkout, "push", "-u", "origin", "main")
	runGit(checkout, "remote", "set-head", "origin", "main")
	runGit(checkout, "checkout", "-b", "operator-work")

	// Factory folder and product folder.
	factoryDir := filepath.Join(root, "factory")
	productDir := filepath.Join(root, "product")
	for _, d := range []string{
		filepath.Join(factoryDir, "board"),
		filepath.Join(factoryDir, "state"),
		filepath.Join(factoryDir, "wt", "app"),
		filepath.Join(productDir, "factory"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(filepath.Join(factoryDir, "team.tsv"), fixtureTeam)
	rt := herdrtest.Install(t)
	team := herdrtest.RegisterTeam(t, factoryDir, nil)
	rt.SeedTeam(t, team, "idle")
	writeFile(filepath.Join(factoryDir, "factory.env"), "ROUND=\"wf-e2e-delivery\"\n")
	writeFile(filepath.Join(factoryDir, "state", "origin"), "product: "+productDir+"\n")
	writeFile(filepath.Join(factoryDir, "PLAN.md"), "# Plan\n\nFactory folder: `"+factoryDir+"`\n")
	writeFile(filepath.Join(factoryDir, "RETRO.md"), "# Retro\n\n## Actions\n\n| Action |\n| --- |\n| Record delivery merge |\n")

	// Two worktrees: wt/app/feat-a (with one feature commit) and wt/app/_integration.
	wtFeatA := filepath.Join(factoryDir, "wt", "app", "feat-a")
	wtIntegration := filepath.Join(factoryDir, "wt", "app", "_integration")
	runGit(checkout, "worktree", "add", "-b", "feat-a", wtFeatA, "origin/main")
	runGit(checkout, "worktree", "add", "-b", "integration-wf-e2e-delivery", wtIntegration, "origin/main")
	writeFile(filepath.Join(wtFeatA, "feat.txt"), "feature a\n")
	runGit(wtFeatA, "add", "feat.txt")
	runGit(wtFeatA, "commit", "-m", "feat a")
	featHead := runGit(wtFeatA, "rev-parse", "HEAD")

	otherCWD := t.TempDir()
	runFactory := func(pane string, args ...string) (string, string) {
		t.Helper()
		argv := append(append([]string(nil), args...), "--factory", factoryDir)
		cmd := exec.Command(binPath, argv...)
		cmd.Dir = otherCWD
		cmd.Env = append(append([]string(nil), baseEnv...), "PATH="+os.Getenv("PATH"))
		l := team.Register.Members[""]
		if pane == pOrch {
			l = team.Register.Members["wf-orchestrator"]
		}
		cmd.Env = append(cmd.Env, rt.Caller(l)...)
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout, cmd.Stderr = &outBuf, &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("factory %v failed: %v\nstdout:\n%s\nstderr:\n%s", argv, err, outBuf.String(), errBuf.String())
		}
		return outBuf.String(), errBuf.String()
	}

	// Drive item A to integrated.
	runFactory(pOrch, "item", "add", "A", "--title", "Feat A", "--kind", "feature", "--feature", "feat-a",
		"--source", "plan", "--worktree", "app=wt/app/feat-a")
	runFactory(pOrch, "merge", "request", "A")
	runGit(wtIntegration, "merge", "-q", "--no-ff", "-m", "merge A", featHead)
	runFactory(noPane, "merge", "done", "A")

	// Push _integration HEAD to bare origin refs/heads/main and fetch so both
	// worktrees are 0 commits ahead of origin/main before the first factory close.
	mergedHead := runGit(wtIntegration, "rev-parse", "HEAD")
	runGit(wtIntegration, "push", "origin", "HEAD:refs/heads/main")
	runGit(checkout, "fetch", "origin")

	// (1) First factory close: worktrees stay strictly because A is at integrated.
	closeOut1, closeErr1 := runFactory(noPane, "close")
	if closeErr1 != "" {
		t.Fatalf("first factory close stderr = %q", closeErr1)
	}
	for _, want := range []string{
		"wt/app/feat-a: stays. In the log its item, A at integrated, is not over",
		"wt/app/_integration: stays. The log has 1 item(s) that are not over",
		"worktrees of wt/: 2 still needed, 0 not needed and still there, 0 removed",
	} {
		if !strings.Contains(closeOut1, want) {
			t.Fatalf("first factory close missing %q:\n%s", want, closeOut1)
		}
	}
	if strings.Contains(closeOut1, "commit(s) that origin/main does not have") {
		t.Fatalf("first factory close unexpectedly reported unmerged commits:\n%s", closeOut1)
	}

	// (2) factory delivery merged with 7-digit prefix and --link.
	delivOut, delivErr := runFactory(noPane, "delivery", "merged", mergedHead[:7], "--link", "https://example.test/pr/1")
	if delivErr != "" {
		t.Fatalf("delivery merged stderr = %q", delivErr)
	}
	if delivOut != "delivered: A\n" {
		t.Fatalf("delivery merged stdout = %q, want %q", delivOut, "delivered: A\n")
	}

	// (3) factory log verify exits 0, events.jsonl holds delivery.merged with 40-digit mergedHead,
	// and board/STATUS.md shows A at delivered.
	_, verifyErr := runFactory(noPane, "log", "verify")
	if verifyErr != "" {
		t.Fatalf("log verify stderr = %q", verifyErr)
	}
	events, _, err := (&eventlog.Log{Dir: factoryDir}).Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(events) == 0 {
		t.Fatal("events.jsonl is empty")
	}
	last := events[len(events)-1]
	if last.Type != "delivery.merged" {
		t.Fatalf("last event type = %q, want delivery.merged", last.Type)
	}
	var lastData map[string]any
	if err := json.Unmarshal(last.Data, &lastData); err != nil {
		t.Fatal(err)
	}
	if lastData["head"] != mergedHead {
		t.Fatalf("delivery.merged head = %v, want %q", lastData["head"], mergedHead)
	}
	if lastData["link"] != "https://example.test/pr/1" {
		t.Fatalf("delivery.merged link = %v, want https://example.test/pr/1", lastData["link"])
	}
	statusMD := readFile(t, filepath.Join(factoryDir, "board", "STATUS.md"))
	if !strings.Contains(statusMD, "| A |") || !strings.Contains(statusMD, "| delivered |") {
		t.Fatalf("board/STATUS.md does not show A at delivered:\n%s", statusMD)
	}

	// (4) Second factory close: both worktrees are now 'not needed any more'.
	closeOut2, closeErr2 := runFactory(noPane, "close")
	if closeErr2 != "" {
		t.Fatalf("second factory close stderr = %q", closeErr2)
	}
	for _, want := range []string{
		"wt/app/feat-a: not needed any more",
		"wt/app/_integration: not needed any more",
		"worktrees of wt/: 0 still needed, 2 not needed and still there, 0 removed",
	} {
		if !strings.Contains(closeOut2, want) {
			t.Fatalf("second factory close missing %q:\n%s", want, closeOut2)
		}
	}
}
