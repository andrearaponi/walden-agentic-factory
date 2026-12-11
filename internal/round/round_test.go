package round

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
)

func makeFolder(t *testing.T, teamContent string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), []byte(teamContent), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func makeEventLine(t *testing.T, seq int64, at, actor, typ string, item *string, data map[string]any, text string) string {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	ev := board.Event{
		Seq:   seq,
		At:    at,
		Actor: actor,
		Type:  typ,
		Item:  item,
		Data:  raw,
		Text:  text,
	}
	b, err := json.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func ptr(s string) *string { return &s }

func TestRound_OpenAndReadLog(t *testing.T) {
	t.Run("missing team.tsv refused", func(t *testing.T) {
		empty := t.TempDir()
		_, err := Open(empty)
		if err == nil || !strings.Contains(err.Error(), empty) || !strings.Contains(err.Error(), "team.tsv") {
			t.Fatalf("Open(%s) = %v, want error naming folder and team.tsv", empty, err)
		}
	})

	t.Run("missing and empty events.jsonl", func(t *testing.T) {
		dir := makeFolder(t, "# comment\nwf-orch\torchestrator\tpi\nwf-spec\tspec\n")
		f, err := Open(dir)
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		snap, err := f.ReadLog()
		if err != nil {
			t.Fatalf("ReadLog missing: %v", err)
		}
		if snap.State.Status != "open" || len(snap.Events) != 0 || snap.Report.Events != 0 || snap.Report.Cut != 0 {
			t.Fatalf("missing log snapshot = %+v, state=%+v", snap, snap.State)
		}
		if err := snap.RequireClean(); err != nil {
			t.Fatalf("RequireClean missing: %v", err)
		}

		// Empty 0-byte file also returns Status == "open".
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		snap, err = f.ReadLog()
		if err != nil {
			t.Fatalf("ReadLog empty: %v", err)
		}
		if snap.State.Status != "open" || len(snap.Events) != 0 {
			t.Fatalf("empty log snapshot = %+v, state=%+v", snap, snap.State)
		}

		// Team and Panes parsing.
		team, err := f.Team()
		if err != nil {
			t.Fatalf("Team: %v", err)
		}
		if len(team) != 2 || team[0].Name != "wf-orch" || team[0].Role != "orchestrator" || team[0].Kind != "pi" ||
			team[1].Name != "wf-spec" || team[1].Role != "spec" || team[1].Kind != "" {
			t.Fatalf("Team = %+v", team)
		}
		panes, err := f.Panes()
		if err != nil || len(panes) != 0 {
			t.Fatalf("missing Panes = %v, %v", panes, err)
		}
		if err := os.WriteFile(filepath.Join(dir, "state", "panes.tsv"), []byte("wf-orch\tw1:p1\nwf-spec\tw1:p2\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		panes, err = f.Panes()
		if err != nil || panes["wf-orch"] != "w1:p1" || panes["wf-spec"] != "w1:p2" {
			t.Fatalf("Panes = %v, %v", panes, err)
		}
	})

	t.Run("corrupt line, cut trailing bytes, and RequireClean", func(t *testing.T) {
		dir := makeFolder(t, "wf-orch\torchestrator\n")
		f, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		l1 := makeEventLine(t, 1, "2026-12-09T10:00:00.000Z", "factory", "log.opened", nil,
			map[string]any{"format": 1, "round": "wf-r6", "version": "0.5.0"}, "")
		l3 := makeEventLine(t, 3, "2026-12-09T10:01:00.000Z", "wf-orch", "item.added", ptr("A"),
			map[string]any{
				"title":     "Status",
				"kind":      "feature",
				"feature":   "factory-status",
				"source":    "plan",
				"worktrees": []any{map[string]any{"repo": "walden-factory", "path": "wt/walden-factory/factory-status", "branch": "factory-status", "base": "origin/main"}},
			}, "")
		// Line 2 is corrupt JSON; line 4 is invalid; trailing cut bytes at end.
		raw := l1 + "\n{corrupt\n" + l3 + "\n{\"seq\":4}\n{\"seq\":5"
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(raw), 0o644); err != nil {
			t.Fatal(err)
		}
		snap, err := f.ReadLog()
		if err != nil {
			t.Fatalf("ReadLog: %v", err)
		}
		if len(snap.Events) != 2 || len(snap.State.Items) != 1 || snap.State.Items[0].ID != "A" {
			t.Fatalf("events=%d items=%v", len(snap.Events), snap.State.Items)
		}
		if len(snap.Report.Problems) != 2 || snap.Report.Problems[0].Line != 2 || snap.Report.Problems[1].Line != 4 {
			t.Fatalf("Problems = %+v", snap.Report.Problems)
		}
		if snap.Report.Cut != len(`{"seq":5`) {
			t.Fatalf("Cut = %d, want %d", snap.Report.Cut, len(`{"seq":5`))
		}
		if snap.State.LastSeq != 3 || snap.Report.LastSeq != 3 {
			t.Fatalf("LastSeq state=%d report=%d, want 3", snap.State.LastSeq, snap.Report.LastSeq)
		}
		if err := snap.RequireClean(); err == nil || !strings.Contains(err.Error(), "line 2") || !strings.Contains(err.Error(), "factory log verify") {
			t.Fatalf("RequireClean = %v", err)
		}

		// Trailing cut line alone passes RequireClean.
		if err := os.WriteFile(filepath.Join(dir, "board", "events.jsonl"), []byte(l1+"\n{\"seq\":2"), 0o644); err != nil {
			t.Fatal(err)
		}
		snap, err = f.ReadLog()
		if err != nil {
			t.Fatalf("ReadLog cut only: %v", err)
		}
		if snap.Report.Cut == 0 {
			t.Fatal("expected Cut > 0")
		}
		if err := snap.RequireClean(); err != nil {
			t.Fatalf("RequireClean with only cut line: %v", err)
		}
	})

	t.Run("unreadable events.jsonl directory returns error", func(t *testing.T) {
		dir := makeFolder(t, "wf-orch\torchestrator\n")
		if err := os.Mkdir(filepath.Join(dir, "board", "events.jsonl"), 0o755); err != nil {
			t.Fatal(err)
		}
		f, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.ReadLog(); err == nil || !strings.Contains(err.Error(), "board/events.jsonl") {
			t.Fatalf("ReadLog on directory = %v, want error naming board/events.jsonl", err)
		}
	})

	t.Run("read-only while state/events.lock is held", func(t *testing.T) {
		dir := makeFolder(t, "wf-orch\torchestrator\n")
		lockPath := filepath.Join(dir, "state", "events.lock")
		lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		defer lf.Close()
		if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			t.Fatal(err)
		}
		defer syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)

		f, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.ReadLog(); err != nil {
			t.Fatalf("ReadLog while locked: %v", err)
		}
	})
}

func TestRound_SettingsAndLockDir(t *testing.T) {
	dir := makeFolder(t, "wf-orch\torchestrator\n")
	envContent := strings.Join([]string{
		`ROUND="first"`,
		`  ROUND="second" # trailing comment`,
		`SINGLE='literal $HOME'`,
		`UNQUOTED=plain_val # comment`,
		`LOCK_DIR="~/my-locks"`,
		`OTEL_EXPORTER_OTLP_ENDPOINT="http://127.0.0.1:4318"`,
		`OTEL_SDK_DISABLED="false"`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte(envContent), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if got := f.Setting("ROUND"); got != "second" {
		t.Errorf("Setting(ROUND) = %q, want second", got)
	}
	if got := f.Setting("SINGLE"); got != "literal $HOME" {
		t.Errorf("Setting(SINGLE) = %q, want literal $HOME", got)
	}
	if got := f.Setting("UNQUOTED"); got != "plain_val" {
		t.Errorf("Setting(UNQUOTED) = %q, want plain_val", got)
	}
	if got := f.Round(&board.State{Round: "from-log"}); got != "second" {
		t.Errorf("Round with factory.env = %q, want second", got)
	}

	// TelemetrySetting: env wins even when empty.
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	t.Setenv("OTEL_SDK_DISABLED", "")
	if f.TelemetryEnabled() {
		t.Error("TelemetryEnabled should be false when env overrides endpoint to empty")
	}
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	if !f.TelemetryEnabled() {
		t.Error("TelemetryEnabled should be true")
	}
	t.Setenv("OTEL_SDK_DISABLED", "TRUE")
	if f.TelemetryEnabled() {
		t.Error("TelemetryEnabled should be false when OTEL_SDK_DISABLED=TRUE")
	}

	// LockDir precedence: LOCK_DIR (~) -> XDG_STATE_HOME -> HOME.
	fakeHome := t.TempDir()
	t.Setenv("HOME", fakeHome)
	t.Setenv("XDG_STATE_HOME", filepath.Join(fakeHome, "xdg"))
	if got, want := f.LockDir(), filepath.Join(fakeHome, "my-locks"); got != want {
		t.Errorf("LockDir with LOCK_DIR = %q, want %q", got, want)
	}

	if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := f.LockDir(), filepath.Join(fakeHome, "xdg", "agentic-factory", "locks"); got != want {
		t.Errorf("LockDir with XDG_STATE_HOME = %q, want %q", got, want)
	}
	t.Setenv("XDG_STATE_HOME", "")
	if got, want := f.LockDir(), filepath.Join(fakeHome, ".local", "state", "agentic-factory", "locks"); got != want {
		t.Errorf("LockDir default = %q, want %q", got, want)
	}

	// Round fallback chain: factory.env -> state.Round -> basename.
	if got := f.Round(&board.State{Round: "from-log"}); got != "from-log" {
		t.Errorf("Round fallback to log = %q, want from-log", got)
	}
	if got := f.Round(&board.State{}); got != filepath.Base(dir) {
		t.Errorf("Round fallback to basename = %q, want %q", got, filepath.Base(dir))
	}
}

func TestRound_HelpersAndLocks(t *testing.T) {
	// Phase predicates.
	for _, p := range []string{"ready", "integrated", "delivered", "merged", "done", "dropped"} {
		if !IsClosed(p) || IsOpen(p) {
			t.Errorf("phase %q: IsClosed=%v IsOpen=%v", p, IsClosed(p), IsOpen(p))
		}
	}
	for _, p := range []string{"queued", "spec", "round 0", "implementation", "review"} {
		if IsClosed(p) || !IsOpen(p) {
			t.Errorf("phase %q: IsClosed=%v IsOpen=%v", p, IsClosed(p), IsOpen(p))
		}
	}
	for _, p := range []string{"delivered", "merged", "done", "dropped"} {
		if !IsOver(p) {
			t.Errorf("IsOver(%q) = false", p)
		}
	}
	if IsOver("ready") || IsOver("integrated") || !IsReviewed("ready") || !IsReviewed("integrated") || IsReviewed("review") {
		t.Error("IsOver / IsReviewed mismatch")
	}

	// Item and question helpers.
	it := &board.Item{
		ID:        "A",
		Feature:   "factory-status",
		Phase:     "round 0",
		Worktrees: []board.Worktree{{Repo: "walden-factory", Path: "wt/walden-factory/status-wt"}},
		Track: board.Track{
			Step: &board.Step{Step: "round0", On: "design", Holder: "wf-reviewer", Status: "blocked"},
			Rounds: []board.Round{
				{Round: 0, Counts: board.Counts{Major: 1}},
				{Round: 1, Commits: map[string]string{"walden-factory": "1111111"}, Counts: board.Counts{Major: 1}},
				{Round: 2, Commits: map[string]string{"walden-factory": "2222222"}, Counts: board.Counts{Blocker: 1}},
			},
		},
	}
	if got := WorktreeName(it); got != "status-wt" {
		t.Errorf("WorktreeName = %q", got)
	}
	if got := FeatureLabel(it); got != "status-wt (Walden: factory-status)" {
		t.Errorf("FeatureLabel = %q", got)
	}
	if got := PhaseLabel(it); got != "round 0 (round0 on design, blocked)" {
		t.Errorf("PhaseLabel = %q", got)
	}
	if got := FailingStreak(it); got != 3 {
		t.Errorf("FailingStreak = %d, want 3", got)
	}
	if v := LastVerdict(it); v == nil || v.Round != 2 {
		t.Errorf("LastVerdict = %+v, want round 2", v)
	}

	q := &board.Question{
		Number:      2,
		Item:        "A",
		Audience:    "operator",
		Blocking:    true,
		Question:    "Decided by default? <tag> & \"q\"",
		Options:     []string{"Yes", "No"},
		Recommended: "Yes",
		Reason:      "safe",
		Default:     "keep",
		Risk:        "low",
		Waiting:     "A",
	}
	qText := QuestionText(q)
	if !strings.HasPrefix(qText, "for operator: Decided by default? <tag> & \"q\" Options: Yes; No. Recommended: Yes, because safe. Decided by default: keep. Risk: low. Waiting behind it: A.") {
		t.Errorf("QuestionText = %q", qText)
	}
	if strings.Contains(qText, "&#") {
		t.Errorf("QuestionText must not HTML-entity-escape: %q", qText)
	}

	// WaitingFor, LastItemEventTime, PausedSince, StatusEvents, EventSummary.
	blockedRaw, _ := json.Marshal(map[string]any{"step": "round0", "reason": "needs spec fix"})
	ansRaw, _ := json.Marshal(map[string]any{"number": 2, "answer": "yes", "by": "operator"})
	holdRaw, _ := json.Marshal(map[string]any{})
	sigRaw, _ := json.Marshal(map[string]any{"fact": "x", "source": "s"})
	noteRaw, _ := json.Marshal(map[string]any{"section": "log"})
	events := []board.Event{
		{Seq: 1, At: "2026-12-09T10:00:00.000Z", Actor: "wf-rev", Type: "step.blocked", Item: ptr("A"), Data: blockedRaw},
		{Seq: 2, At: "2026-12-09T10:05:00.000Z", Actor: "assistant", Type: "question.answered", Data: ansRaw},
		{Seq: 3, At: "2026-12-09T10:06:00.000Z", Actor: "wf-orch", Type: "signal", Data: sigRaw},
		{Seq: 4, At: "2026-12-09T10:07:00.000Z", Actor: "wf-orch", Type: "note", Item: ptr("A"), Data: noteRaw},
		{Seq: 5, At: "2026-12-09T10:08:00.000Z", Actor: "assistant", Type: "round.hold", Data: holdRaw},
	}
	st := &board.State{Status: "held", Questions: []*board.Question{q}}
	if got := WaitingFor(events, st, it); got != "needs spec fix; question 2" {
		t.Errorf("WaitingFor = %q", got)
	}
	if lastAt, ok := LastItemEventTime(events, st, "A"); !ok || !lastAt.Equal(time.Date(2026, 12, 9, 10, 7, 0, 0, time.UTC)) {
		t.Errorf("LastItemEventTime = %v, %v", lastAt, ok)
	}
	// Verify question.answered advances LastItemEventTime when it is the latest event of item A.
	eventsWithLaterAnswer := append(append([]board.Event(nil), events...),
		board.Event{Seq: 6, At: "2026-12-09T10:09:00.000Z", Actor: "assistant", Type: "question.answered", Data: ansRaw},
	)
	if lastAt, ok := LastItemEventTime(eventsWithLaterAnswer, st, "A"); !ok || !lastAt.Equal(time.Date(2026, 12, 9, 10, 9, 0, 0, time.UTC)) {
		t.Errorf("LastItemEventTime with later question.answered = %v, %v; want 10:09", lastAt, ok)
	}
	if pausedAt, ok := PausedSince(events, st); !ok || !pausedAt.Equal(time.Date(2026, 12, 9, 10, 8, 0, 0, time.UTC)) {
		t.Errorf("PausedSince = %v, %v", pausedAt, ok)
	}
	se := StatusEvents(events)
	if len(se) != 3 || se[0].Seq != 1 || se[1].Seq != 2 || se[2].Seq != 5 {
		t.Errorf("StatusEvents = %+v", se)
	}
	if got := EventSummary(events[4]); got != "factory paused" {
		t.Errorf("EventSummary(round.hold) = %q", got)
	}

	// Locks: held, dirty, unsigned, ReadLockHead, ProcessAlive.
	lockDir := t.TempDir()
	myDir := filepath.Join(t.TempDir(), "factory-a")
	otherDir := filepath.Join(t.TempDir(), "factory-b")
	for _, d := range []string{
		filepath.Join(lockDir, "e2e.lock"),
		filepath.Join(lockDir, "db.lock"),
		filepath.Join(lockDir, "unsigned.lock"),
		filepath.Join(lockDir, "stack.lock"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(lockDir, "e2e.lock", "owner"), []byte("123 2026-12-09T10:00:00Z "+myDir+"/wt/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, "e2e.lock", "head"), []byte(myDir+"/wt/app\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, "db.lock", "owner"), []byte("456 2026-12-09T10:00:00Z "+otherDir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(lockDir, "stack.dirty"), []byte("holder died\nsecond line\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	gotLocks, err := ReadLocks(lockDir, myDir, myDir)
	if err != nil {
		t.Fatalf("ReadLocks: %v", err)
	}
	wantLocks := []Lock{
		{Name: "db", State: "held", By: "another factory", Owner: "456 2026-12-09T10:00:00Z " + otherDir},
		{Name: "e2e", State: "held", By: "this factory", Owner: "123 2026-12-09T10:00:00Z " + myDir + "/wt/app"},
		{Name: "unsigned", State: "held", By: "another factory", Owner: "(unsigned)"},
		{Name: "stack", State: "dirty", Mark: "holder died"},
	}
	if !reflect.DeepEqual(gotLocks, wantLocks) {
		t.Fatalf("ReadLocks =\n%+v\nwant:\n%+v", gotLocks, wantLocks)
	}

	// ReadLockHead works even when root and commit are absent (reused by factory-close).
	root, wt, commit, pid, ok := ReadLockHead(lockDir, "e2e")
	if !ok || root != "" || wt != myDir+"/wt/app" || commit != "" || pid != 123 {
		t.Fatalf("ReadLockHead(e2e) = (%q, %q, %q, %d, %v)", root, wt, commit, pid, ok)
	}

	// ProcessAlive: own PID is alive, reaped child PID is dead.
	if !ProcessAlive(os.Getpid()) {
		t.Error("ProcessAlive(self) = false")
	}
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	if ProcessAlive(cmd.Process.Pid) {
		t.Errorf("ProcessAlive(exited %d) = true", cmd.Process.Pid)
	}
}

func TestRound_OTelSettingNamesAndProcessGroupAlive(t *testing.T) {
	want := []string{
		"OTEL_EXPORTER_OTLP_ENDPOINT",
		"OTEL_EXPORTER_OTLP_HEADERS",
		"OTEL_EXPORTER_OTLP_COMPRESSION",
		"OTEL_EXPORTER_OTLP_TIMEOUT",
		"OTEL_SERVICE_NAME",
		"OTEL_RESOURCE_ATTRIBUTES",
		"OTEL_SDK_DISABLED",
		"FACTORY_OTEL_CAPTURE",
	}
	got := OTelSettingNames()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("OTelSettingNames() = %v, want %v", got, want)
	}
	// Mutating the returned slice must not affect subsequent calls.
	got[0] = "MUTATED"
	if got2 := OTelSettingNames(); !reflect.DeepEqual(got2, want) {
		t.Fatalf("OTelSettingNames() was mutated across calls: %v", got2)
	}

	if ProcessGroupAlive(0) || ProcessGroupAlive(-1) {
		t.Fatal("ProcessGroupAlive must return false for non-positive pgid")
	}

	// Start a real process in its own process group, verify alive, kill it, verify dead.
	cmd := exec.Command("sh", "-c", "exec sleep 60")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pgid := cmd.Process.Pid
	t.Cleanup(func() {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
		_ = cmd.Wait()
	})
	if !ProcessGroupAlive(pgid) {
		t.Fatalf("ProcessGroupAlive(%d) = false while process group runs", pgid)
	}
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if ProcessGroupAlive(pgid) {
		t.Fatalf("ProcessGroupAlive(%d) = true after group exited", pgid)
	}
}
