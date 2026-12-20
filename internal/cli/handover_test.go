package cli

// One whole handover with the built binary, from the item to the record of its
// merge. hc and walden are scripts of the test, and each call gets an
// environment built whole, so that nothing of the machine answers it.

import (
	"crypto/sha256"
	"fmt"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommands_EndToEnd_Handover(t *testing.T) {
	f := newFixture(t)
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	binary := f.at("bin", "factory")
	build(t, binary)

	root := filepath.Dir(f.dir)
	rt := herdrtest.Install(t)
	rt.SeedTeam(t, f.rig, "idle")
	script := func(name, body string) {
		if err := os.WriteFile(f.at("bin", name), []byte("#!"+sh+"\n"+body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script("walden", `case "$1" in
status) printf '%s' '{"ok":true,"result":{"documents":[{"name":"requirements.md","status":"approved","fresh":true},{"name":"design.md","status":"in-review","fresh":false}]}}' ;;
review) echo "design approved" ;;
*) exit 1 ;;
esac
`)
	for _, name := range []string{"walden"} {
		if info, err := os.Stat(f.at("bin", name)); err != nil || info.Mode().Perm()&0o100 == 0 {
			t.Fatalf("no script %s in bin/: %v", name, err)
		}
	}

	item := f.worktree("walden-factory", "event-log")
	integration := f.worktree("walden-factory", "_integration")
	f.specify(item)
	commit := f.head(item)

	environment := []string{
		"PATH=" + strings.Join([]string{f.at("bin"), os.Getenv("PATH"), filepath.Dir(f.git), filepath.Dir(sh)}, string(os.PathListSeparator)),
		"HOME=" + t.TempDir(),
		"GIT_CONFIG_GLOBAL=" + os.Getenv("GIT_CONFIG_GLOBAL"),
		"GIT_CONFIG_NOSYSTEM=1",
	}
	factory := func(pane string, args ...string) string {
		t.Helper()
		cmd := exec.Command(binary, args...)
		cmd.Dir = root
		cmd.Env = append(append([]string(nil), environment...), rt.Caller(f.byAddress(pane))...)
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		if err := cmd.Run(); err != nil || stderr.Len() > 0 {
			t.Fatalf("factory %v: %v\n%s", args, err, stderr.String())
		}
		return stdout.String()
	}

	factory(pOrch, "item", "add", "A", "--title", "The log", "--kind", "feature", "--feature", "event-log",
		"--source", "plan", "--worktree", "walden-factory=wt/walden-factory/event-log")
	factory(pOrch, "assign", "A", "--to", "wf-spec", "--step", "design")
	factory(pSpec, "done", "A", "--step", "design", "--commit", commit)
	factory(pOrch, "assign", "A", "--to", "wf-reviewer", "--step", "round0", "--on", "design", "--commit", commit)
	submitted := factory(pRev, "review", "submit", "A", "--file", f.roundFile(round(0, commit)))
	closing := "DONE A round 0 @ walden-factory=" + commit[:7] + ": 0 blocker, 0 major, 0 minor"
	if submitted != closing+"\n" {
		t.Errorf("review submit printed %q, want %q", submitted, closing)
	}
	factory(pOrch, "ask", "--approval", "A", "design")
	factory(noPane, "approve", "A", "design")
	factory(pOrch, "merge", "request", "A")
	f.gitIn(integration, "merge", "-q", "--no-ff", "-m", "merge A", commit)
	factory(noPane, "merge", "done", "A")
	factory(noPane, "log", "verify")

	want := "log.opened item.added item.assigned step.done item.assigned review.round " +
		"question.asked approval question.answered merge.requested merge.done"
	if got := strings.Join(f.types(0), " "); got != want {
		t.Errorf("the events:\n%s\nwant:\n%s", got, want)
	}
	if shown := factory(pOrch, "show", "A"); !strings.Contains(shown, "\n"+closing+"\n") {
		t.Errorf("show A does not hold the closing line:\n%s", shown)
	}
	messages := [][2]string{
		{pSpec, "factory: A design is assigned to you by wf-orchestrator. Read it with: factory show A"},
		{pRev, "factory: A round0 is assigned to you by wf-orchestrator. Read it with: factory show A"},
		{pOrch, "factory: the design of A is approved. Read it with: factory show A"},
	}
	for _, q := range rt.Calls(t) {
		if q.Method != "terminal.send" {
			continue
		}
		if len(messages) == 0 || q.Address != messages[0][0] || q.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte(messages[0][1]))) || !q.Literal {
			t.Fatalf("wrong hand-off: %+v", q)
		}
		messages = messages[1:]
	}
	if len(messages) != 0 {
		t.Fatal("missing hand-offs", messages)
	}
}
