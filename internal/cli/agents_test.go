package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
)

func setupCLIAgentsFactory(t *testing.T) string {
	t.Helper()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	t.Setenv("HERDR_ENV", "")
	t.Setenv("HERDR_PANE_ID", "")
	t.Setenv("HERDR_WORKSPACE_ID", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "roles"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{"orchestrator", "spec", "implementer", "reviewer"} {
		if err := os.WriteFile(filepath.Join(dir, "roles", r+".md"), []byte("# "+r+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	team := "" +
		"t-orch\torchestrator\tpi\tall\t--append-system-prompt {role_file}\n" +
		"t-impl\timplementer\tpi\tall\t--append-system-prompt {role_file}\n"
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(team), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=wf-r7\nAGENT_PREFIX=\"t-\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func runCLIAgents(exe string, fake *herdrtest.Fake, argv ...string) (code int, stdout, stderr string) {
	var out, errBuf bytes.Buffer
	code = Main(Env{
		Args:   argv,
		Stdout: &out,
		Stderr: &errBuf,
		Exe:    exe,
		Herdr:  fake,
	})
	return code, out.String(), errBuf.String()
}

func TestAgents_R1_AC1_MissingFactoryOrTeamRefused(t *testing.T) {
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")

	missingPath := filepath.Join(t.TempDir(), "does-not-exist")
	regFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(regFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	emptyDir := t.TempDir()

	targets := []struct {
		label string
		path  string
	}{
		{"missing path", missingPath},
		{"regular file", regFile},
		{"dir without team.tsv", emptyDir},
	}
	subcmds := [][]string{
		{"agents", "up"},
		{"agents", "add", "t-orch"},
		{"agents", "remove", "t-orch"},
		{"agents", "list"},
	}

	for _, target := range targets {
		for _, sub := range subcmds {
			fake := &herdrtest.Fake{}
			argv := append(append([]string(nil), sub...), "--factory", target.path)
			code, stdout, stderr := runCLIAgents("/unused/bin/factory", fake, argv...)
			if code != 1 {
				t.Errorf("%s %v: exit = %d, want 1 (stderr=%q)", target.label, sub, code, stderr)
			}
			if stdout != "" {
				t.Errorf("%s %v: expected empty stdout, got %q", target.label, sub, stdout)
			}
			if !strings.HasPrefix(stderr, "agents: ") || !strings.Contains(stderr, target.path) {
				t.Errorf("%s %v: stderr = %q, want 'agents: ' prefix naming %s", target.label, sub, stderr, target.path)
			}
			if len(fake.Calls()) != 0 {
				t.Errorf("%s %v: expected 0 Herdr calls, got %+v", target.label, sub, fake.Calls())
			}
		}
	}
	if _, err := os.Stat(missingPath); err == nil {
		t.Fatal("missing factory path must not be created")
	}
	entries, _ := os.ReadDir(emptyDir)
	if len(entries) != 0 {
		t.Fatalf("emptyDir must stay untouched, got %v", entries)
	}
}

func TestAgents_R5_AC5_CLIKinds(t *testing.T) {
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")

	missing := filepath.Join(t.TempDir(), "nonexistent")
	fake := &herdrtest.Fake{}

	code, stdout, stderr := runCLIAgents("/unused/bin/factory", fake, "agents", "kinds", "--factory", missing)
	if code != 0 || stderr != "" {
		t.Fatalf("agents kinds: code=%d stderr=%q", code, stderr)
	}
	if !strings.Contains(stdout, "claude") || !strings.Contains(stdout, "pi") {
		t.Fatalf("agents kinds plain output unexpected:\n%s", stdout)
	}

	code, stdout, stderr = runCLIAgents("/unused/bin/factory", fake, "agents", "kinds", "--json", "--factory", missing)
	if code != 0 || stderr != "" {
		t.Fatalf("agents kinds --json: code=%d stderr=%q", code, stderr)
	}
	var parsed map[string]struct {
		Label       string   `json:"label"`
		RoleOption  string   `json:"role_option"`
		FileOptions []string `json:"file_options"`
	}
	if err := json.Unmarshal([]byte(stdout), &parsed); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if parsed["claude"].RoleOption != "--append-system-prompt-file" || len(parsed["claude"].FileOptions) != 1 || parsed["claude"].FileOptions[0] != "--settings" {
		t.Fatalf("unexpected claude kind: %+v", parsed["claude"])
	}
	if parsed["pi"].RoleOption != "--append-system-prompt" || !strings.Contains(stdout, `"file_options": []`) {
		t.Fatalf("unexpected pi kind: %+v\n%s", parsed["pi"], stdout)
	}
	if len(fake.Calls()) != 0 {
		t.Fatalf("kinds must make 0 Herdr calls, got %+v", fake.Calls())
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("kinds must not create --factory dir")
	}
}

func TestAgents_R7_AC1_HelpAndMissingFactory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-dir")
	helpCases := []struct {
		args      []string
		wantUsage string
	}{
		{[]string{"agents", "--help"}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "-h"}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "--factory", missing, "--help"}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "--factory", missing, "-h"}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "--factory=" + missing, "--help"}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "--help", "--factory", missing}, "usage: factory agents <command> [options]"},
		{[]string{"agents", "up", "--help"}, "usage: factory agents up"},
		{[]string{"agents", "up", "-h"}, "usage: factory agents up"},
		{[]string{"agents", "up", "--factory", missing, "--help"}, "usage: factory agents up"},
		{[]string{"agents", "add", "--help"}, "usage: factory agents add"},
		{[]string{"agents", "add", "--factory", missing, "-h"}, "usage: factory agents add"},
		{[]string{"agents", "remove", "--help"}, "usage: factory agents remove"},
		{[]string{"agents", "remove", "--factory", missing, "--help"}, "usage: factory agents remove"},
		{[]string{"agents", "list", "--help"}, "usage: factory agents list"},
		{[]string{"agents", "list", "--factory", missing, "-h"}, "usage: factory agents list"},
		{[]string{"agents", "kinds", "--help"}, "usage: factory agents kinds"},
		{[]string{"agents", "kinds", "--factory", missing, "--help"}, "usage: factory agents kinds"},
	}

	for _, tc := range helpCases {
		fake := &herdrtest.Fake{}
		code, stdout, stderr := runCLIAgents("/unused/bin/factory", fake, tc.args...)
		if code != 0 {
			t.Errorf("%v: exit = %d, want 0 (stderr=%q)", tc.args, code, stderr)
		}
		if stderr != "" {
			t.Errorf("%v: expected empty stderr, got %q", tc.args, stderr)
		}
		if !strings.HasPrefix(stdout, tc.wantUsage) {
			t.Errorf("%v: stdout = %q, want prefix %q", tc.args, stdout, tc.wantUsage)
		}
		if len(fake.Calls()) != 0 {
			t.Errorf("%v: expected 0 Herdr calls, got %+v", tc.args, fake.Calls())
		}
	}
	if _, err := os.Stat(missing); err == nil {
		t.Fatal("help must not create missing --factory dir")
	}

	// Negative checks: non-help group calls with --factory or unknown flags before --help still exit 2.
	for _, bad := range [][]string{
		{"agents", "--factory", missing, "up"},
		{"agents", "--bogus", "--help"},
		{"agents", "--factory", missing, "--bogus", "--help"},
		{"agents", "--factory", "--help"},
		{"agents", "--factory", missing, "--", "--help"},
	} {
		fake := &herdrtest.Fake{}
		code, stdout, stderr := runCLIAgents("/unused/bin/factory", fake, bad...)
		if code != 2 || stdout != "" || !strings.Contains(stderr, "usage: factory agents") {
			t.Errorf("negative %v: code=%d stdout=%q stderr=%q, want exit 2 + usage", bad, code, stdout, stderr)
		}
	}
}

func TestAgents_R7_AC2_WrongCallsExit2(t *testing.T) {
	dir := setupCLIAgentsFactory(t)
	exe := filepath.Join(dir, "bin", "factory")

	wrongCases := [][]string{
		{"agents"},
		{"agents", "bogus"},
		{"agents", "up", "--dryrun"},
		{"agents", "up", "extra"},
		{"agents", "add"},
		{"agents", "add", "a", "b"},
		{"agents", "add", "a", "--like"},
		{"agents", "add", "a", "--like", ""},
		{"agents", "remove"},
		{"agents", "remove", "a", "b"},
		{"agents", "remove", "a", "--dry-run"},
		{"agents", "list", "--dry-run"},
		{"agents", "list", "extra"},
		{"agents", "kinds", "extra"},
		{"agents", "kinds", "--unknown"},
	}

	for _, argv := range wrongCases {
		fake := &herdrtest.Fake{}
		code, stdout, stderr := runCLIAgents(exe, fake, argv...)
		if code != 2 {
			t.Errorf("%v: exit = %d, want 2 (stdout=%q stderr=%q)", argv, code, stdout, stderr)
		}
		if stdout != "" {
			t.Errorf("%v: expected empty stdout, got %q", argv, stdout)
		}
		if !strings.Contains(stderr, "usage: factory agents") {
			t.Errorf("%v: stderr missing usage: %q", argv, stderr)
		}
		if len(fake.Calls()) != 0 {
			t.Errorf("%v: expected 0 Herdr calls, got %+v", argv, fake.Calls())
		}
	}
}

func TestAgents_R7_AC3_FactoryFlagOverridesExeParent(t *testing.T) {
	other := setupCLIAgentsFactory(t)
	t.Setenv("HERDR_ENV", "1")
	unrelated := t.TempDir()
	fakeExe := filepath.Join(unrelated, "bin", "factory")

	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	serveArgsFile := filepath.Join(other, "serve-args.txt")
	otherBin := filepath.Join(other, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(otherBin), 0o755); err != nil {
		t.Fatal(err)
	}
	stubBody := "#!" + sh + "\nprintf '%s\\n' \"$*\" > '" + serveArgsFile + "'\nprintf 'serve: started (pid 7777)\\n'\n"
	if err := os.WriteFile(otherBin, []byte(stubBody), 0o755); err != nil {
		t.Fatal(err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(unrelated); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })

	fake := &herdrtest.Fake{}

	// up
	code, stdout, stderr := runCLIAgents(fakeExe, fake, "agents", "up", "--factory", other)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "t-orch") || !strings.Contains(stdout, "serve: started (pid 7777)") {
		t.Fatalf("up --factory: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	absOther, _ := filepath.Abs(other)
	gotArgs, err := os.ReadFile(serveArgsFile)
	if err != nil {
		t.Fatalf("read serve-args.txt: %v", err)
	}
	if wantArgs := "serve --detach --factory " + absOther + "\n"; string(gotArgs) != wantArgs {
		t.Fatalf("serve args = %q, want %q", string(gotArgs), wantArgs)
	}
	// list
	code, stdout, stderr = runCLIAgents(fakeExe, fake, "agents", "list", "--factory", other)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "t-impl") {
		t.Fatalf("list --factory: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// add
	code, stdout, stderr = runCLIAgents(fakeExe, fake, "agents", "add", "impl2", "--like", "impl", "--factory", other)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "started  t-impl2") {
		t.Fatalf("add --factory: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	// remove
	code, stdout, stderr = runCLIAgents(fakeExe, fake, "agents", "remove", "impl2", "--factory", other)
	if code != 0 || stderr != "" || !strings.Contains(stdout, "removed  t-impl2") {
		t.Fatalf("remove --factory: code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	// Nothing created in unrelated dir; state/panes.tsv exists only in other.
	if _, err := os.Stat(filepath.Join(unrelated, "state")); err == nil {
		t.Fatal("must not write under unrelated exe directory")
	}
	if _, err := os.Stat(filepath.Join(other, "state", "panes.tsv")); err != nil {
		t.Fatalf("expected state/panes.tsv under --factory dir: %v", err)
	}
}

func TestAgents_R7_AC4_HelpListingCallerAccessAndLockFree(t *testing.T) {
	dir := setupCLIAgentsFactory(t)
	exe := filepath.Join(dir, "bin", "factory")

	// 1. factory --help lists all five agents subcommands.
	code, stdout, stderr := runCLIAgents(exe, &herdrtest.Fake{}, "--help")
	if code != 0 || stderr != "" {
		t.Fatalf("factory --help: code=%d stderr=%q", code, stderr)
	}
	for _, name := range []string{"agents up", "agents add", "agents remove", "agents list", "agents kinds"} {
		if !strings.Contains(stdout, name) {
			t.Errorf("factory --help missing %q:\n%s", name, stdout)
		}
	}

	// 2. Hold an exclusive flock on state/events.lock and create a sentinel board/ file.
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(dir, "state", "events.lock")
	lockFile, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(lockFile.Fd()), syscall.LOCK_EX); err != nil {
		_ = lockFile.Close()
		t.Fatalf("flock state/events.lock: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
	})
	if err := os.MkdirAll(filepath.Join(dir, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(dir, "board", "sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("untouched\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("t-impl\tp2\tt1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Run agents list, agents kinds, and agents up --dry-run from implementer pane,
	// foreign pane, and unset HERDR_PANE_ID while state/events.lock is held.
	fake := &herdrtest.Fake{
		List: []herdr.Agent{
			{Name: "t-impl", PaneID: "p2", Status: "idle"},
			{Name: "other-agent", PaneID: "p99", Status: "working"},
		},
	}
	for _, pane := range []string{"p2", "p99", ""} {
		t.Setenv("HERDR_PANE_ID", pane)
		for _, argv := range [][]string{
			{"agents", "list"},
			{"agents", "kinds", "--json"},
			{"agents", "up", "--dry-run"},
		} {
			code, _, stderr := runCLIAgents(exe, fake, argv...)
			if code != 0 || stderr != "" {
				t.Errorf("pane=%q %v: code=%d stderr=%q", pane, argv, code, stderr)
			}
		}
	}

	// board/ remains completely unchanged.
	entries, err := os.ReadDir(filepath.Join(dir, "board"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "sentinel.txt" {
		t.Fatalf("board/ was modified: %v (err=%v)", entries, err)
	}
}

func TestAgents_EndToEndBinary(t *testing.T) {
	dir := setupCLIAgentsFactory(t)

	// Compile ./cmd/factory into <dir>/bin/factory so `agents up` spawns it directly.
	binDir := t.TempDir()
	binPath := filepath.Join(dir, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(binPath), 0o755); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", ".."))
	build := exec.Command("go", "build", "-o", binPath, "./cmd/factory")
	build.Dir = repoRoot
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build ./cmd/factory failed: %v\n%s", err, out)
	}

	// Stateful fake `herdr` on PATH backed by a JSON file in t.TempDir().
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	python3, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	stateFile := filepath.Join(t.TempDir(), "herdr-state.json")
	herdrPath := filepath.Join(binDir, "herdr")
	herdrScript := "#!" + sh + "\nexec '" + python3 + "' -B - \"$@\" <<'PY'\n" + `
import json, os, sys, time
state_path = ` + `"` + stateFile + `"` + `
def load():
    if os.path.exists(state_path):
        with open(state_path) as f:
            return json.load(f)
    return {"seq": 0, "panes": {}, "agents": []}
def save(s):
    with open(state_path, "w") as f:
        json.dump(s, f)
args = sys.argv[1:]
s = load()
cmd = tuple(args[:2])
if cmd == ("agent", "list"):
    print(json.dumps({"result": {"agents": s["agents"]}}))
elif cmd == ("agent", "get"):
    name = args[2]
    found = next((a for a in s["agents"] if a["name"] == name), None)
    if found is None:
        sys.stderr.write('{"error":{"code":"not_found","message":"not found"}}\n')
        sys.exit(1)
    out = dict(found)
    out.setdefault("state_change_seq", 1)
    print(json.dumps({"result": {"agent": out}}))
elif cmd == ("agent", "wait"):
    time.sleep(60)
elif cmd == ("tab", "create"):
    s["seq"] += 1
    tid, pid = f"t{s['seq']}", f"p{s['seq']}"
    s["panes"][pid] = {"tab": tid, "width": 240, "height": 60}
    save(s)
    print(json.dumps({"result": {"tab": {"tab_id": tid}, "root_pane": {"pane_id": pid}}}))
elif cmd == ("pane", "layout"):
    pid = args[args.index("--pane") + 1]
    tab = s["panes"][pid]["tab"]
    panes = [{"pane_id": k, "rect": {"width": v["width"], "height": v["height"]}} for k, v in s["panes"].items() if v["tab"] == tab]
    print(json.dumps({"result": {"layout": {"panes": panes}}}))
elif cmd == ("pane", "split"):
    pid = args[args.index("--pane") + 1]
    d = args[args.index("--direction") + 1]
    p = s["panes"][pid]
    if d == "right":
        p["width"] //= 2
    else:
        p["height"] //= 2
    s["seq"] += 1
    npid = f"p{s['seq']}"
    s["panes"][npid] = {"tab": p["tab"], "width": p["width"], "height": p["height"]}
    save(s)
    print(json.dumps({"result": {"pane": {"pane_id": npid}}}))
elif cmd == ("agent", "start"):
    name = args[2]
    pid = args[args.index("--pane") + 1]
    s["agents"].append({"name": name, "pane_id": pid, "agent_status": "idle"})
    save(s)
    print(json.dumps({"result": {"ok": True}}))
elif cmd == ("pane", "close"):
    pid = args[2]
    s["panes"].pop(pid, None)
    s["agents"] = [a for a in s["agents"] if a["pane_id"] != pid]
    save(s)
    print(json.dumps({"result": {"ok": True}}))
else:
    sys.stderr.write("unexpected: " + " ".join(args) + "\n")
    sys.exit(1)
PY
`
	if err := os.WriteFile(herdrPath, []byte(herdrScript), 0o755); err != nil {
		t.Fatal(err)
	}

	xdgDir := filepath.Join(t.TempDir(), "xdg")
	lockDir := filepath.Join(t.TempDir(), "locks")
	if err := os.MkdirAll(xdgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(lockDir, 0o755); err != nil {
		t.Fatal(err)
	}

	childEnv := func() []string {
		var env []string
		for _, kv := range os.Environ() {
			k, _, _ := strings.Cut(kv, "=")
			if k == "HERDR_PANE_ID" {
				continue
			}
			env = append(env, kv)
		}
		return append(env,
			"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			"HERDR_ENV=1",
			"XDG_STATE_HOME="+xdgDir,
			"LOCK_DIR="+lockDir,
			"OTEL_EXPORTER_OTLP_ENDPOINT=",
			"OTEL_SDK_DISABLED=",
			"PYTHONDONTWRITEBYTECODE=1",
		)
	}

	t.Cleanup(func() {
		stop := exec.Command(binPath, "serve", "--stop", "--factory", dir)
		stop.Env = childEnv()
		_, _ = stop.CombinedOutput()
	})

	run := func(argv ...string) (string, string) {
		t.Helper()
		cmd := exec.Command(binPath, argv...)
		cmd.Env = childEnv()
		var out, errBuf bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			t.Fatalf("factory %v failed: %v\nstdout=%s\nstderr=%s", argv, err, out.String(), errBuf.String())
		}
		return out.String(), errBuf.String()
	}

	// 1. agents kinds --json
	out, stderr := run("agents", "kinds", "--json")
	if stderr != "" || !strings.Contains(out, `"claude"`) || !strings.Contains(out, `"pi"`) {
		t.Fatalf("kinds --json: out=%q stderr=%q", out, stderr)
	}

	// 2. agents up --dry-run
	out, stderr = run("agents", "up", "--dry-run", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "names: free in this Herdr session") {
		t.Fatalf("up --dry-run: out=%q stderr=%q", out, stderr)
	}

	// 3. agents up (starts detached factory serve)
	out, stderr = run("agents", "up", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "started  t-orch") || !strings.Contains(out, "started  t-impl") || !strings.Contains(out, "serve: started (pid ") {
		t.Fatalf("up: out=%q stderr=%q", out, stderr)
	}

	// 4. factory status reports serve: running (pid ...)
	out, stderr = run("status", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "serve: running (pid ") {
		t.Fatalf("status: out=%q stderr=%q", out, stderr)
	}

	// 5. agents list
	out, stderr = run("agents", "list", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "t-orch") || !strings.Contains(out, "idle") {
		t.Fatalf("list: out=%q stderr=%q", out, stderr)
	}

	// 6. agents add impl2 --like impl
	out, stderr = run("agents", "add", "impl2", "--like", "impl", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "started  t-impl2") {
		t.Fatalf("add: out=%q stderr=%q", out, stderr)
	}

	// 7. agents remove impl2
	out, stderr = run("agents", "remove", "impl2", "--factory", dir)
	if stderr != "" || !strings.Contains(out, "removed  t-impl2") {
		t.Fatalf("remove: out=%q stderr=%q", out, stderr)
	}
}
