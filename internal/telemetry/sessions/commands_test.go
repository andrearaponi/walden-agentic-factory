package sessions

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

func independentSHA16(s string) string {
	sum := sha256.Sum256([]byte(s))
	h := hex.EncodeToString(sum[:])[:16]
	if h == "0000000000000000" {
		return "0000000000000001"
	}
	return h
}

func TestSessions_Commands_LexerAndComments(t *testing.T) {
	// Round-0 finding 0.1 cases: escaped space/delimiter before # vs escaped backslash / line continuation.
	cases := []struct {
		cmd  string
		kind string
	}{
		{`echo a\ #b; git log`, "git"},
		{`echo a\ ##b; git log`, "git"},
		{`echo a\;#b; git log`, "git"},
		{`echo a\\ #b; git log`, "other"},
		{"echo a\\\n#b; git log", "other"},
		{`ls;# git log`, "other"},
		{`f=${w##*:}; git log`, "git"},
		{"cat <<EOF\ngit status\nEOF", "other"},
		{"cat <<- 'EOF'\n\tgit status\n\tEOF\nwalden status feat", "walden"},
		{"cat <<< \"hello\"\ngit status", "git"}, // multiline <<< here-string must NOT swallow line 2
	}
	for _, tc := range cases {
		toks := CommandTokens(tc.cmd)
		if toks == nil {
			t.Fatalf("CommandTokens(%q) = nil", tc.cmd)
		}
		if got := CommandKind(toks); got != tc.kind {
			t.Fatalf("CommandKind(%q) = %q, want %q (tokens=%q)", tc.cmd, got, tc.kind, toks)
		}
	}

	// Python shlex double-quote escape semantics: \" and \\ unescape; \$ and \\\n stay verbatim.
	toks := CommandTokens(`echo "a\"b\\c\$d" '' "" a>b`)
	want := []string{"echo", `a"b\c\$d`, "", "", "a", ">", "b"}
	if !reflect.DeepEqual(toks, want) {
		t.Fatalf("CommandTokens double-quote/empty/punct = %#v, want %#v", toks, want)
	}
	toksCont := CommandTokens("echo \"a\\\nb\"")
	wantCont := []string{"echo", "a\\\nb"}
	if !reflect.DeepEqual(toksCont, wantCont) {
		t.Fatalf("CommandTokens double-quote continuation = %#v, want %#v", toksCont, wantCont)
	}

	// Unclosed quote, trailing backslash, non-string -> nil tokens -> kind "other".
	for _, bad := range []any{`echo "unclosed`, `echo 'unclosed`, `echo trailing\`, 42, nil} {
		if got := CommandTokens(bad); got != nil {
			t.Fatalf("CommandTokens(%#v) = %#v, want nil", bad, got)
		}
		if got := CommandKind(CommandTokens(bad)); got != "other" {
			t.Fatalf("CommandKind(CommandTokens(%#v)) = %q, want other", bad, got)
		}
	}
}

func TestSessions_Commands_DispatchRunsCD(t *testing.T) {
	// Round-0 finding 0.2: cd /abs replaces PWD, cd rel requires PWD, cd - / unset deletes PWD.
	cmdAbs := "cd /other/dir && herdr agent prompt wf-spec \"Item C: $PWD/board\""
	runsAbs := DispatchRuns(CommandTokens(cmdAbs), "/f")
	wantAbs := []DispatchRun{{Agent: "wf-spec", Digest: independentSHA16("Item C: /other/dir/board")}}
	if !reflect.DeepEqual(runsAbs, wantAbs) {
		t.Fatalf("cd /abs runs = %+v, want %+v", runsAbs, wantAbs)
	}

	// Relative cd when PWD is present resolves against PWD.
	cmdRel := "cd sub/dir && herdr agent prompt wf-spec \"Item C: $PWD/board\""
	runsRel := DispatchRuns(CommandTokens(cmdRel), "/f")
	wantRel := []DispatchRun{{Agent: "wf-spec", Digest: independentSHA16("Item C: /f/sub/dir/board")}}
	if !reflect.DeepEqual(runsRel, wantRel) {
		t.Fatalf("cd rel with PWD runs = %+v, want %+v", runsRel, wantRel)
	}

	// Relative cd when PWD is unset MUST delete PWD (not invent "sub"), so $PWD fails expansion -> digest "".
	cmdNoPWD := "cd sub && herdr agent prompt wf-spec \"Item C: $PWD/board\""
	runsNoPWD := DispatchRuns(CommandTokens(cmdNoPWD), "")
	wantNoPWD := []DispatchRun{{Agent: "wf-spec", Digest: ""}}
	if !reflect.DeepEqual(runsNoPWD, wantNoPWD) {
		t.Fatalf("cd rel without PWD runs = %+v, want %+v", runsNoPWD, wantNoPWD)
	}

	// cd - deletes PWD.
	cmdDash := "cd - && herdr agent prompt wf-spec \"$PWD\""
	runsDash := DispatchRuns(CommandTokens(cmdDash), "/f")
	wantDash := []DispatchRun{{Agent: "wf-spec", Digest: ""}}
	if !reflect.DeepEqual(runsDash, wantDash) {
		t.Fatalf("cd - runs = %+v, want %+v", runsDash, wantDash)
	}

	// Variable assignment, export, and heredoc before herdr.
	cmdVar := "B=$PWD\nexport A=wf-spec\ncat <<EOF\nherdr agent prompt wrong \"nope\"\nEOF\n/usr/local/bin/herdr agent prompt --wait $A \"Item C: $B/board\""
	runsVar := DispatchRuns(CommandTokens(cmdVar), "/f")
	wantVar := []DispatchRun{{Agent: "wf-spec", Digest: independentSHA16("Item C: /f/board")}}
	if !reflect.DeepEqual(runsVar, wantVar) {
		t.Fatalf("var+heredoc runs = %+v, want %+v", runsVar, wantVar)
	}

	// Finding 1.4: residual $ or backtick command substitution rejects digest expansion -> "".
	runsSub := DispatchRuns(CommandTokens("herdr agent prompt wf-spec \"$(date)\"; herdr agent prompt wf-impl \"`date`\""), "/f")
	wantSub := []DispatchRun{{Agent: "wf-spec", Digest: ""}, {Agent: "wf-impl", Digest: ""}}
	if !reflect.DeepEqual(runsSub, wantSub) {
		t.Fatalf("command-substitution runs = %+v, want %+v", runsSub, wantSub)
	}
}

func TestSessions_Commands_KindSkillsFailures(t *testing.T) {
	// CommandKind edge cases.
	kindCases := []struct {
		cmd  string
		want string
	}{
		{"bin/factory wait --limit 300", "wait"},
		{"wait.py --timeout 300", "wait"},
		{"cd wt/r/x && ../../../bin/factory lock suite -- tests/run.sh", "lock"},
		{"with-lock.sh suite -- tests/run.sh", "lock"},
		{"for i in $(seq 1 5); do test -e f && break; sleep 10; done", "poll"},
		{"python3 run-proofs.py feat", "proofs"},
		{"bash tests/sample.test.sh R1.AC1", "test"},
		{"python3 -B -m pytest -q", "test"},
		{"go test ./...", "test"},
		{"bash tests/lint.sh", "test"},
		{"walden status feat", "walden"},
		{"herdr agent prompt wf-spec go", "herdr"},
		{"env -i A=1 timeout --kill-after=5 30 git log", "git"},
		{`bash -lc git`, "other"},
		{`bash -lc "git status"`, "other"},
		{"> git echo a", "other"},
		{"X=1 command exec nohup time -p walden status", "walden"},
		{"other/run.sh", "other"},
		{"{ lint.sh; }", "other"},
		{"for git in a b; do echo; done", "other"},
		{"bin/factory status", "other"},
		{"ls -la", "other"},
		{"git status; sleep 5; bin/factory wait", "wait"},
		{"while ! git fetch; do sleep 30; done", "poll"},
	}
	for _, tc := range kindCases {
		if got := CommandKind(CommandTokens(tc.cmd)); got != tc.want {
			t.Fatalf("CommandKind(%q) = %q, want %q", tc.cmd, got, tc.want)
		}
	}

	// CallSkills and SkillPromptName.
	if got := CallSkills("claude", "Skill", map[string]any{"skill": "walden"}, nil); !reflect.DeepEqual(got, []string{"walden"}) {
		t.Fatalf("Claude Skill = %+v", got)
	}
	if got := CallSkills("claude", "Skill", map[string]any{"skill": "x/y z"}, nil); len(got) != 0 {
		t.Fatalf("invalid skill name must be rejected: %+v", got)
	}
	if got := CallSkills("pi", "read", map[string]any{"path": "/x/skills/walden-testability/SKILL.md"}, nil); !reflect.DeepEqual(got, []string{"walden-testability"}) {
		t.Fatalf("pi read skill = %+v", got)
	}
	if got := CallSkills("claude", "Read", map[string]any{"file_path": "/x/wt/repo/feat/SKILL.md"}, nil); len(got) != 0 {
		t.Fatalf("worktree-root SKILL.md must not load a skill: %+v", got)
	}
	catCmd := "cat /x/skills/walden/SKILL.md /x/wt/repo/feat/SKILL.md"
	if got := CallSkills("pi", "bash", map[string]any{"command": catCmd}, CommandTokens(catCmd)); !reflect.DeepEqual(got, []string{"walden"}) {
		t.Fatalf("shell cat skill = %+v", got)
	}
	if got := SkillPromptName(`<skill name="walden">body`); got != "walden" {
		t.Fatalf("SkillPromptName = %q, want walden", got)
	}
	if got := SkillPromptName(`<skill name="bad/name">`); got != "" {
		t.Fatalf("SkillPromptName invalid = %q, want empty", got)
	}

	// ToolFailure metadata vs full + PEM redaction + 256-rune boundary + exit code <= 18 digits.
	cleaner := telemetry.NewCleaner("/f", "/f", "/h", nil, nil)
	f1 := ToolFailure("pi", "bash", "with-lock: res is still held after 60s\nCommand exited with code 75", nil)
	if f1.Type != "lock_busy" || f1.Code == nil || *f1.Code != 75 || f1.Message != "command exited with code 75" {
		t.Fatalf("lock_busy failure = %+v", f1)
	}
	f2 := ToolFailure("claude", "Bash", "Exit code 1\nCommand timed out after 2m", nil)
	if f2.Type != "command_timeout" || f2.Message != "command timed out" {
		t.Fatalf("claude timeout failure = %+v", f2)
	}
	pemBlock := "-----BEGIN " + "PRIVATE KEY-----\nsecret-inner-line\n-----END " + "PRIVATE KEY-----\nCommand exited with code 1"
	fPem := ToolFailure("pi", "bash", pemBlock, cleaner)
	if fPem.Message != "[REDACTED]" || strings.Contains(fPem.Message, "secret-inner-line") {
		t.Fatalf("PEM failure message = %q, want [REDACTED]", fPem.Message)
	}
	tok := "gh" + "p_" + strings.Repeat("A", 32)
	longLine := strings.Repeat("a", 240) + tok + "\nCommand exited with code 1"
	fTok := ToolFailure("pi", "bash", longLine, cleaner)
	if fTok.Message != strings.Repeat("a", 240)+"[REDACTED]" || strings.Contains(fTok.Message, "gh"+"p_") {
		t.Fatalf("256-rune boundary redaction failed: %q", fTok.Message)
	}
	// Finding 1.4: >18-digit exit code (19 digits fitting in int64) must yield Code==nil and Type=="unknown".
	fHuge := ToolFailure("pi", "bash", "Command exited with code 1000000000000000000", nil)
	if fHuge.Code != nil || fHuge.Type != "unknown" {
		t.Fatalf("19-digit exit code = %+v, want Code=nil Type=unknown", fHuge)
	}

	// ModelFailure metadata & full.
	mf1 := ModelFailure("error", json.Number("0"), "", "first line "+tok+"\nsecond", cleaner)
	if mf1 == nil || mf1.Type != "model_error" || mf1.Message != "first line [REDACTED]" {
		t.Fatalf("ModelFailure error full = %+v", mf1)
	}
	mf2 := ModelFailure("stop", json.Number("0"), "", nil, nil)
	if mf2 == nil || mf2.Type != "empty_model_response" || mf2.Message != "empty model response" {
		t.Fatalf("ModelFailure empty = %+v", mf2)
	}
	if mf3 := ModelFailure("stop", json.Number("0"), "resp-1", nil, nil); mf3 != nil {
		t.Fatalf("ModelFailure with responseId should be nil, got %+v", mf3)
	}

	// QueuedPromptText.
	qp, ok := QueuedPromptText(map[string]any{
		"type":       "attachment",
		"attachment": map[string]any{"type": "queued_command", "commandMode": "prompt", "prompt": "Item C: go"},
	})
	if !ok || qp != "Item C: go" {
		t.Fatalf("QueuedPromptText = (%q, %v)", qp, ok)
	}
	if _, ok := QueuedPromptText(map[string]any{
		"type":       "attachment",
		"attachment": map[string]any{"type": "queued_command", "commandMode": "bash", "prompt": "ls"},
	}); ok {
		t.Fatalf("commandMode=bash must be rejected")
	}
}
