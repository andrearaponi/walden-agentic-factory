package sessions

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSessions_StateLoadAndUpgrade(t *testing.T) {
	// 1. NewSessionState JSON parity: pi omits cost/cost_added, claude has cost_added="0", non-nil slices/maps.
	piNew := NewSessionState("pi")
	piRaw, err := MarshalState(piNew)
	if err != nil {
		t.Fatalf("MarshalState pi: %v", err)
	}
	if strings.Contains(string(piRaw), `"cost"`) || strings.Contains(string(piRaw), `"cost_added"`) {
		t.Fatalf("pi state must omit cost/cost_added: %s", string(piRaw))
	}
	if !strings.Contains(string(piRaw), `"calls":[]`) || !strings.Contains(string(piRaw), `"traces":{}`) {
		t.Fatalf("pi state must marshal empty collections as []/{}: %s", string(piRaw))
	}

	clNew := NewSessionState("claude")
	clRaw, err := MarshalState(clNew)
	if err != nil {
		t.Fatalf("MarshalState claude: %v", err)
	}
	if !strings.Contains(string(clRaw), `"cost_added":"0"`) {
		t.Fatalf("claude state must initialize cost_added to 0: %s", string(clRaw))
	}

	// 2. DispatchRun custom JSON array marshaling: "" <-> null.
	runs := []DispatchRun{
		{Agent: "wf-spec", Digest: "0123456789abcdef"},
		{Agent: "wf-impl", Digest: ""},
	}
	rb, err := json.Marshal(runs)
	if err != nil {
		t.Fatalf("marshal DispatchRun: %v", err)
	}
	if string(rb) != `[["wf-spec","0123456789abcdef"],["wf-impl",null]]` {
		t.Fatalf("DispatchRun JSON = %s", string(rb))
	}
	var roundTripped []DispatchRun
	if err := json.Unmarshal(rb, &roundTripped); err != nil {
		t.Fatalf("unmarshal DispatchRun: %v", err)
	}
	if len(roundTripped) != 2 || roundTripped[0] != runs[0] || roundTripped[1] != runs[1] {
		t.Fatalf("DispatchRun roundtrip mismatch: %+v", roundTripped)
	}

	// 3. Cost validation: accept scientific notation, reject rational/hex/NaN/Infinity/null cost_added/pi cost.
	for _, valid := range []string{"0", "1.25", "1.5e-5", "2E+3", "-0.5"} {
		if !IsCostText(valid) {
			t.Fatalf("IsCostText(%q) = false, want true", valid)
		}
	}
	for _, invalid := range []string{"1/2", "0x10", "NaN", "Infinity", "-Inf", "", "abc", "1_000"} {
		if IsCostText(invalid) {
			t.Fatalf("IsCostText(%q) = true, want false", invalid)
		}
	}

	// Current Claude session with scientific-notation cost passes LoadState.
	clSci := NewSessionState("claude")
	clSci.Cost = strPtr("1.5e-5")
	clSci.CostAdded = strPtr("5e-6")
	clSciRaw, _ := MarshalState(clSci)
	loaded, upgraded, err := LoadState(nil, clSciRaw, "", "claude", 100)
	if err != nil || loaded == nil || upgraded {
		t.Fatalf("LoadState current claude scientific: loaded=%v upgraded=%v err=%v", loaded, upgraded, err)
	}
	diff := CostToAdd(loaded)
	if diff == nil || FormatDecimal(diff) != "0.00001" {
		t.Fatalf("CostToAdd = %v (%s), want 0.00001", diff, FormatDecimal(diff))
	}
	// Finding 1.4: zero and negative deltas must return nil.
	clZero := NewSessionState("claude")
	clZero.Cost = strPtr("1.0")
	clZero.CostAdded = strPtr("1.0")
	if got := CostToAdd(clZero); got != nil {
		t.Fatalf("CostToAdd(1.0 vs 1.0) = %v, want nil", got)
	}
	clNeg := NewSessionState("claude")
	clNeg.Cost = strPtr("0.5")
	clNeg.CostAdded = strPtr("1.0")
	if got := CostToAdd(clNeg); got != nil {
		t.Fatalf("CostToAdd(0.5 vs 1.0) = %v, want nil", got)
	}

	// Reject rational "1/2" and hex "0x10" and null cost_added.
	for _, bad := range []string{
		strings.Replace(string(clSciRaw), `"1.5e-5"`, `"1/2"`, 1),
		strings.Replace(string(clSciRaw), `"1.5e-5"`, `"0x10"`, 1),
		strings.Replace(string(clSciRaw), `"5e-6"`, `null`, 1),
	} {
		s, up, err := LoadState(nil, json.RawMessage(bad), "", "claude", 100)
		if err != nil || s != nil || up {
			t.Fatalf("expected invalid Claude cost state to return (nil,false,nil), got (%v,%v,%v) for %s", s, up, err, bad)
		}
	}

	// Reject cost/cost_added on pi session.
	piWithCost := strings.Replace(string(piRaw), `"queued":[]}`, `"queued":[],"cost":"1.0"}`, 1)
	if s, up, err := LoadState(nil, json.RawMessage(piWithCost), "", "pi", 100); s != nil || up || err != nil {
		t.Fatalf("pi state with cost must be rejected: (%v,%v,%v)", s, up, err)
	}

	// 4. Upgrade 10-field "first" cursor -> "current" (including tester scope and firstTime skipping isSidechain).
	tmp := t.TempDir()
	sessFile := filepath.Join(tmp, "s.jsonl")
	sessLines := strings.Join([]string{
		`{"type":"assistant","isSidechain":true,"timestamp":"2026-01-01T00:00:01Z"}`,
		`{"type":"user","timestamp":"2026-01-01T00:00:10.500Z","message":{"role":"user","content":"hi"}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(sessFile, []byte(sessLines), 0o644); err != nil {
		t.Fatal(err)
	}
	firstCursor := `{
		"kind":"claude","conversation":"c1","agent":"wf-tester","model":"m1","provider":null,
		"item":null,"prompt":null,"time":"1767225610.5",
		"calls":[
			{"id":"call1","parent":"0123456789abcdef","item":null,"source":null,"name":"Bash","start":"1767225610.5","line":0},
			{"id":"call2","parent":"0123456789abcdef","item":"A","source":"prompt","name":"Bash","start":"1767225610.5","line":0}
		],
		"last":null
	}`
	roles := map[string]string{"wf-tester": "tester"}
	sFirst, upFirst, err := LoadState(roles, json.RawMessage(firstCursor), sessFile, "claude", int64(len(sessLines)))
	if err != nil || sFirst == nil || !upFirst {
		t.Fatalf("first upgrade failed: s=%v up=%v err=%v", sFirst, upFirst, err)
	}
	if sFirst.First == nil || *sFirst.First != "1767225610.5" {
		t.Fatalf("firstTime = %v, want 1767225610.5 (skipping isSidechain)", sFirst.First)
	}
	if len(sFirst.Calls) != 2 || sFirst.Calls[0].Scope != "integration" || sFirst.Calls[1].Scope != "item" {
		t.Fatalf("first upgrade call scopes mismatch: %+v", sFirst.Calls)
	}
	// OS error from firstTime returns err != nil without returning damaged-JSON (nil,false,nil).
	_, _, osErr := LoadState(roles, json.RawMessage(firstCursor), filepath.Join(tmp, "missing.jsonl"), "claude", 100)
	if osErr == nil {
		t.Fatalf("expected OS error from firstTime on missing file")
	}

	// 5. Upgrade 16-field "hierarchy" cursor -> "current".
	hierCursor := `{
		"kind":"pi","conversation":"c1","agent":"wf-spec","model":"pi-m1","provider":"p1",
		"item":"A","prompt":null,"time":"1767225610.5",
		"calls":[{"id":"c1","parent":"0123456789abcdef","item":"A","source":"prompt","name":"bash","start":"1767225610.5","line":0,"scope":"item","dispatch":[]}],
		"last":null,"first":"1767225610.5","asked":null,
		"turn":{"id":"r1","span":"0123456789abcdef","item":"A","source":"prompt","scope":"item","start":1,"end":2},
		"traces":{"A":{"start":1,"end":2,"asks":[]}},
		"stretch":{},"cwd":"/f"
	}`
	sHier, upHier, err := LoadState(nil, json.RawMessage(hierCursor), sessFile, "pi", 100)
	if err != nil || sHier == nil || !upHier {
		t.Fatalf("hierarchy upgrade failed: s=%v up=%v err=%v", sHier, upHier, err)
	}
	if sHier.CModel == nil || *sHier.CModel != "pi-m1" || sHier.Queued == nil || sHier.Turn == nil || sHier.Turn.Skills == nil {
		t.Fatalf("hierarchy upgrade fields mismatch: %+v", sHier)
	}

	// 6. ReadItems from board/events.jsonl (multi-worktree, active holder, missing, empty, unreadable dir).
	fdir := filepath.Join(tmp, "factory")
	if err := os.MkdirAll(filepath.Join(fdir, "board"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Missing file -> empty map.
	if items := ReadItems(fdir, fdir); len(items) != 0 {
		t.Fatalf("expected empty items when events.jsonl missing, got %+v", items)
	}
	// Unreadable directory named board/events.jsonl -> empty map, no panic.
	logPath := filepath.Join(fdir, "board", "events.jsonl")
	if err := os.MkdirAll(logPath, 0o755); err != nil {
		t.Fatal(err)
	}
	if items := ReadItems(fdir, fdir); len(items) != 0 {
		t.Fatalf("expected empty items when events.jsonl is dir, got %+v", items)
	}
	_ = os.Remove(logPath)
	// Populate events in board/events.jsonl.
	eventsJSONL := strings.Join([]string{
		`{"seq":1,"at":"2026-01-01T00:00:00.000Z","actor":"factory","type":"log.opened","item":null,"ref":null,"data":{"format":1,"round":"r1","version":"0.6.0"},"text":""}`,
		`{"seq":2,"at":"2026-01-01T00:00:01.000Z","actor":"wf-orch","type":"item.added","item":"A","ref":null,"data":{"title":"Item A","kind":"feature","feature":"feat-a","source":"plan","worktrees":[{"repo":"repo1","path":"wt/repo1/core","branch":"feat-a","base":"main"},{"repo":"repo2","path":"wt/repo2/extra","branch":"feat-a","base":"main"}]},"text":""}`,
		`{"seq":3,"at":"2026-01-01T00:00:02.000Z","actor":"wf-orch","type":"item.assigned","item":"A","ref":null,"data":{"to":"wf-impl","step":"implementation"},"text":""}`,
	}, "\n") + "\n"
	if err := os.WriteFile(logPath, []byte(eventsJSONL), 0o644); err != nil {
		t.Fatal(err)
	}
	items := ReadItems(fdir, fdir)
	itA, ok := items["A"]
	if !ok || itA.Holder != "wf-impl" || !itA.Worktrees["core"] || !itA.Worktrees["extra"] {
		t.Fatalf("ReadItems mismatch: %+v", items)
	}

	// 7. ReadRoles (#off and >=3 cols) & ReadPanes (>=3 cols).
	teamData := "# comment\nwf-spec\tspec\tpi\n#off wf-off\treviewer\tpi\nshort\tonly2\n"
	if err := os.WriteFile(filepath.Join(fdir, "team.tsv"), []byte(teamData), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(fdir, "state"), 0o755); err != nil {
		t.Fatal(err)
	}
	panesData := "wf-spec\tp-7\t1234\nshort\tp-9\n"
	if err := os.WriteFile(filepath.Join(fdir, "state", "panes.tsv"), []byte(panesData), 0o644); err != nil {
		t.Fatal(err)
	}
	gotRoles := ReadRoles(fdir)
	if gotRoles["wf-spec"] != "spec" || gotRoles["wf-off"] != "reviewer" || gotRoles["short"] != "" {
		t.Fatalf("ReadRoles mismatch: %+v", gotRoles)
	}
	gotPanes := ReadPanes(fdir)
	if gotPanes["wf-spec"] != "p-7" || gotPanes["short"] != "" {
		t.Fatalf("ReadPanes mismatch: %+v", gotPanes)
	}

	// 8. Exact ISO/ms times and WORKTREE_PATH overlap scan.
	iso, ok := ParseISOSeconds("2026-01-01T00:00:01.123456789Z")
	if !ok {
		t.Fatal("ParseISOSeconds failed")
	}
	ns, ok := RatToNanos(iso)
	if !ok || ns != 1767225601123456789 {
		t.Fatalf("RatToNanos = %d, want 1767225601123456789", ns)
	}
	if FormatDecimal(iso) != "1767225601.123456789" {
		t.Fatalf("FormatDecimal = %s", FormatDecimal(iso))
	}
	if _, ok := ParseISOSeconds("1969-12-31T23:59:59Z"); ok {
		t.Fatal("pre-1970 timestamp must be rejected")
	}
	ms, ok := ParseMSSeconds(json.Number("1767225601250"))
	if !ok || FormatDecimal(ms) != "1767225601.25" {
		t.Fatalf("ParseMSSeconds = %v (%s)", ok, FormatDecimal(ms))
	}
	if wts := extractWorktreeNames("awt/wt/repo/core"); len(wts) != 1 || wts[0] != "core" {
		t.Fatalf("extractWorktreeNames overlap = %+v, want [core]", wts)
	}
}
