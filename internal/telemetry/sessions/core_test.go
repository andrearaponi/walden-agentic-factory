package sessions

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/telemetrytest"
)

func TestCoreCommandKindAndDispatchParsing(t *testing.T) {
	for _, tc := range []struct{ cmd, kind, target, text string }{
		{`hc send wf-spec "go now"`, "herdr", "hc:wf-spec", "go now"},
		{`env X=y /usr/bin/herdr-core --json send --wait --timeout 4 --if idle t7 'do it'`, "herdr", "hc:t7", "do it"},
		{`timeout 15 hc send t8 --if=working --wait --timeout=3 'hold'`, "herdr", "hc:t8", "hold"},
		{`P=spec; command bin/factory agents send --factory /f --text='start now' $P`, "herdr", "factory:spec", "start now"},
		{`./bin/factory agents send wf-spec --text "use $PWD"`, "herdr", "factory:wf-spec", "use /f"},
		{`herdr agent prompt wf-spec 'do it'`, "herdr", "wf-spec", "do it"},
		{`git status; hc send t7 work`, "herdr", "hc:t7", "work"},
		{`hc send t7 work; walden status x`, "walden", "hc:t7", "work"},
		{`hc ls && go test ./...`, "test", "", ""},
		{`factory wait; hc read t2`, "wait", "", ""},
		{`git status; echo hc send t1 x`, "git", "", ""},
		{`printf '%s' 'herdr agent prompt wf-spec go'`, "other", "", ""},
		{`echo herdr agent prompt wf-spec x`, "other", "", ""},
		{`cat <<EOF
hc send t7 work
EOF`, "other", "", ""},
		{`echo factory agents send wf-spec --text test`, "other", "", ""},
		{`hc send host/t1 foo`, "herdr", "", ""},
		{`hc send t2 /new`, "herdr", "", ""},
		{`hc send --if done t1 go`, "herdr", "", ""},
		{`HC_SOCKET=/another hc send t2 work`, "herdr", "", ""},
		{`factory agents send spec --control /clear`, "herdr", "", ""},
		{`factory agents send spec --text ' /name spec'`, "herdr", "", ""},
		{`factory agents read spec`, "herdr", "", ""},
		{`factory agents send --text go --control /new spec`, "herdr", "", ""},
		{`factory agents send t1 --text go`, "herdr", "", ""},
		{`factory agents send spec --text go --factory=/elsewhere`, "herdr", "", ""},
		{`hc send --unexpected wf-spec work`, "herdr", "", ""},
		{`herdr agent prompt wf-spec /usage`, "herdr", "", ""},
	} {
		t.Run(tc.cmd, func(t *testing.T) {
			tokens := CommandTokens(tc.cmd)
			if got := CommandKind(tokens); got != tc.kind {
				t.Errorf("kind %q, want %q", got, tc.kind)
			}
			got := DispatchRuns(tokens, "/f")
			if tc.target == "" {
				if len(got) != 0 {
					t.Fatalf("false dispatch: %+v", got)
				}
				return
			}
			if len(got) != 1 || got[0].Agent != tc.target || got[0].Digest != independentSHA16(tc.text) {
				t.Fatalf("dispatch: %+v, want %s %s", got, tc.target, tc.text)
			}
		})
	}
}

func TestCoreLateExportAndReusedName(t *testing.T) {
	const epoch = 1767225600000
	for _, tc := range []struct {
		label, cmd, kind, word, addr string
		first, when                  int
		link, failed, summary        bool
	}{
		{"earlier launch", "bin/factory agents send spec --text work", "pi", "work", "t1", 5, 15, true, false, false},
		{"literal address", "hc send t1 work", "pi", "work", "t1", 1, 10, true, false, false},
		{"queued Claude", "herdr-core send --wait wf-spec work", "claude", "work", "t1", 4, 20, true, false, false},
		{"reused name", "hc send wf-spec work", "pi", "work", "t2", 35, 36, false, false, false},
		{"wrong launch", "hc send t2 work", "pi", "work", "t1", 3, 15, false, false, false},
		{"before", "hc send t1 work", "pi", "work", "t1", 3, 9, false, false, false},
		{"after", "hc send t1 work", "pi", "work", "t1", 3, 21, false, false, false},
		{"failed", "factory agents send wf-spec --text work", "pi", "work", "t1", 3, 15, false, true, false},
		{"compaction", "hc send wf-spec work", "claude", "work", "t1", 5, 15, false, false, true},
		{"session before launch", "hc send t1 work", "pi", "work", "", 0, 15, false, false, false},
		{"ambiguous call", "hc send wf-spec work", "pi", "work", "t1", 4, 15, false, false, false},
	} {
		t.Run(tc.label, func(t *testing.T) {
			e := newTestEnv(t)
			e.writeTeam("wf-spec\tspec\t" + tc.kind + "\nwf-orch\torchestrator\tpi\n")
			if err := os.WriteFile(filepath.Join(e.factory, "factory.env"), []byte("ROUND=test-round\nAGENT_PREFIX=wf-\n"), 0600); err != nil {
				t.Fatal(err)
			}
			f, err := round.Open(e.factory)
			if err != nil {
				t.Fatal(err)
			}
			lk, err := f.LockLaunches()
			if err != nil {
				t.Fatal(err)
			}
			defer lk.Close()
			r, err := lk.Load("one")
			if err != nil {
				t.Fatal(err)
			}
			register := func(addr string, at uint64) {
				l, err := r.Reserve("wf-spec", "spec", tc.kind, "/tools/"+tc.kind)
				if err != nil {
					t.Fatal(err)
				}
				l.Phase, l.Address, l.PID, l.CreatedMS, l.VerifiedMS = round.Ready, addr, 100, at, at
				r.Members["wf-spec"] = l
				if err := lk.Save(r); err != nil {
					t.Fatal(err)
				}
			}
			register("t1", epoch+1000)
			send := e.writePi("sender.jsonl", `{"type":"session_info","name":"wf-orch","timestamp":"2026-01-01T00:00:01Z"}`+"\n"+fmt.Sprintf(`{"type":"message","id":"m","timestamp":"2026-01-01T00:00:10Z","message":{"role":"assistant","model":"m","timestamp":1767225610000,"durationMs":100,"usage":{"output":4},"content":[{"type":"toolCall","id":"dispatch","name":"bash","arguments":{"command":%q}}]}}`, tc.cmd)+"\n")
			if err := e.export(false); err != nil {
				t.Fatal(err)
			}
			// The pending call spans export passes. Retire t1 before reading the
			// result, then close the receiving session in a still later pass.
			if err := r.Retire("wf-spec", epoch+29000); err != nil {
				t.Fatal(err)
			}
			next := uint64(epoch + 30000)
			if tc.label == "ambiguous call" {
				next = epoch + 16000
			}
			register("t2", next)
			e.appendFile(send, fmt.Sprintf(`{"type":"message","timestamp":"2026-01-01T00:00:20Z","message":{"role":"toolResult","toolCallId":"dispatch","timestamp":1767225620000,"durationMs":10000,"isError":%t,"content":"result"}}`, tc.failed)+"\n")
			if err := e.export(false); err != nil {
				t.Fatal(err)
			}
			if tc.kind == "pi" {
				e.writePi("receiver.jsonl", fmt.Sprintf(`{"type":"session_info","name":"wf-spec","timestamp":"2026-01-01T00:00:%02dZ"}
{"type":"message","timestamp":"2026-01-01T00:00:%02dZ","message":{"role":"user","content":%q}}
{"type":"message","id":"r","timestamp":"2026-01-01T00:00:38Z","message":{"role":"assistant","model":"m","timestamp":1767225638000,"durationMs":100,"usage":{"output":5}}}
`, tc.first, tc.when, tc.word))
			} else {
				prompt := fmt.Sprintf(`{"type":"attachment","agentName":"wf-spec","timestamp":"2026-01-01T00:00:%02dZ","attachment":{"type":"queued_command","commandMode":"prompt","prompt":%q}}`, tc.when, tc.word)
				if tc.summary {
					prompt = `{"type":"user","isCompactSummary":true,"agentName":"wf-spec","timestamp":"2026-01-01T00:00:15Z","message":{"role":"user","content":"work"}}`
				}
				e.writeClaude("receiver.jsonl", fmt.Sprintf(`{"type":"agent-name","agentName":"wf-spec","timestamp":"2026-01-01T00:00:%02dZ"}
%s
{"type":"assistant","agentName":"wf-spec","timestamp":"2026-01-01T00:00:25Z","message":{"id":"r","model":"cm","usage":{"output_tokens":5},"content":[{"type":"text","text":"ok"}]}}
`, tc.first, prompt))
			}
			if err := e.export(true); err != nil {
				t.Fatal(err)
			}
			var target, call bool
			for _, sp := range e.collector.Spans() {
				a := telemetrytest.AttrMap(sp["attributes"])
				if sp["spanId"] == indepSpanID("agent.tool_call", "pi", "sender", "dispatch") {
					call = true
					if a["factory.cmd.kind"]["stringValue"] != "herdr" {
						t.Fatalf("tool kind: %v", a)
					}
				}
				if sp["spanId"] != indepSessionSpanID(tc.kind, "receiver", "", 0) {
					continue
				}
				target = true
				addr, _ := a["agent.pane"]["stringValue"].(string)
				if addr != tc.addr {
					t.Errorf("pane %q want %q", addr, tc.addr)
				}
				links := spanLinks(sp)
				if !tc.link && len(links) > 0 || tc.link && (len(links) != 1 || links[0].TraceID != e.traceID("") || links[0].SpanID != indepSpanID("agent.tool_call", "pi", "sender", "dispatch")) {
					t.Errorf("links %+v (want link %v)", links, tc.link)
				}
			}
			if !call || !target {
				t.Fatalf("missing call=%v or target=%v", call, target)
			}
			data, err := json.Marshal(e.collector.Requests())
			if err != nil || strings.Contains(string(data), r.Past[0].LaunchID) {
				t.Fatal("launch marker reached collector")
			}
		})
	}
}
