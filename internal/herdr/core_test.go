package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	wireHello = `{"generation":1,"version":"0.1.23","core":{"id":"core-a","name":"local"},"methods":["hello","terminal.list","terminal.get","terminal.run","terminal.send","terminal.read","terminal.kill","terminal.rm","events.subscribe"],"framed":false,"features":[],"extra":42}`
	wireLive  = `{"address":"t7","name":"wf-spec","labels":{"factory.round":"round","factory.launch":"launch"},"argv":["/tools/pi","private-argument"],"cwd":"/round folder","pid":112,"created_ms":1234,"state":"live","status":{"state":"idle","msg":"private-screen"},"status_ms":1240,"turn":0,"foreground":{"pid":999},"screen":"exact","cols":80,"rows":30}`
)

func resultLine(id int, body string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"result":%s}`, id, body)
}

// This executable speaks literal generation 1 transcripts. It does not use
// any of the production request or response structs.
func scriptCore(t *testing.T, lines ...string) (Client, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("HC_SESSION", "isolated")
	t.Setenv("HC_SOCKET", filepath.Join(dir, "endpoint"))
	t.Setenv("WIRE_DIR", dir)
	script := `#!/bin/sh
set -eu
[ "$#" = 1 ] && [ "$1" = connect ] || exit 1
printf '%s %s\n' "$HC_SESSION" "$HC_SOCKET" > "$WIRE_DIR/env"
printf 'private-stderr\n' >&2
`
	for i, line := range lines {
		if !strings.HasPrefix(line, "notification:") {
			script += "IFS= read -r q\nprintf '%s\\n' \"$q\" >> \"$WIRE_DIR/calls\"\n"
		}
		line = strings.TrimPrefix(line, "notification:")
		if line == "EOF" {
			script += "exit 0\n"
			break
		}
		if len(line) > 4096 {
			if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), []byte(line+"\n"), 0600); err != nil {
				t.Fatal(err)
			}
			script += fmt.Sprintf("/bin/cat \"$WIRE_DIR/%d\"\n", i)
		} else {
			mid := len(line) / 2
			quote := func(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }
			script += "printf '%s' " + quote(line[:mid]) + "\nprintf '%s\\n' " + quote(line[mid:]) + "\n"
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "hc"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := FindCore()
	if err != nil {
		t.Fatal(err)
	}
	return c, dir
}

func TestCoreControlRequiresActionMethods(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second) // clock-bound
	defer cancel()
	hello := strings.Replace(wireHello, `"terminal.run",`, "", 1)
	ordinary := strings.Replace(wireLive, `"factory.round":"round","factory.launch":"launch"`, "", 1)
	client, dir := scriptCore(t, resultLine(1, hello), resultLine(2, ordinary))
	if err := os.WriteFile(filepath.Join(dir, "team.tsv"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HC_TERMINAL_SOCKET", os.Getenv("HC_SOCKET"))
	t.Setenv("HC_TERMINAL_ID", "t7")
	t.Setenv(LaunchEnv, "")
	var link ControlLink
	defer link.Close()
	if _, err := link.Identify(ctx, client, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := link.Open(ctx, client, "other", StartupMethods()); !errors.Is(err, ErrWrongCore) {
		t.Fatalf("wrong pin: %v", err)
	}
	if _, err := link.Open(ctx, client, "core-a", StartupMethods()); !errors.Is(err, ErrIncompatible) {
		t.Fatalf("missing run: %v", err)
	}
	if calls, err := os.ReadFile(filepath.Join(dir, "calls")); err != nil || strings.Count(string(calls), "\n") != 2 {
		t.Fatalf("expected only hello and caller get: %s %v", calls, err)
	}
}

func TestCoreWireGenerationOne(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second) // clock-bound
	defer cancel()
	for _, inside := range []bool{false, true} {
		t.Run(fmt.Sprintf("inside=%v", inside), func(t *testing.T) {
			t.Setenv("HERDR_ENV", "1")
			t.Setenv("HERDR_PANE_ID", "t7")
			t.Setenv("HERDR_WORKSPACE_ID", "w1")
			t.Setenv("HC_TERMINAL_ID", "")
			if inside {
				t.Setenv("HC_TERMINAL_ID", "t3")
			}
			finished := strings.Replace(wireLive, `"state":"live"`, `"state":"finished","finished_ms":1300`, 1)
			remote := strings.Replace(wireLive, `"t7"`, `"peer/t7"`, 1)
			list := `{"terminals":[` + wireLive + `,` + remote + `],"hidden_finished":0,"machines":[]}`
			client, dir := scriptCore(t, resultLine(1, wireHello), resultLine(2, list), resultLine(3, wireLive), resultLine(4, wireLive),
				resultLine(5, `{"status":"idle","turn":0,"started":true}`), resultLine(6, `{"started":false,"turn":1}`),
				resultLine(7, `{"turn":2}`), resultLine(8, `{"text":"screen","how":"screen","complete":false}`),
				resultLine(9, finished), resultLine(10, `{"removed":"t7"}`),
				resultLine(11, `{"seq":0,"terminals":[],"channel":null}`), `notification:{"jsonrpc":"2.0","method":"heartbeat","params":{"seq":3}}`)
			// Lookup happens once. A changed PATH must not select another program.
			t.Setenv("PATH", t.TempDir())
			origin := filepath.Join(dir, "origin")
			s, err := client.Open(ctx, OpenOptions{Socket: origin, CoreID: "core-a", Required: StartupMethods()})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			if s.CoreID() != "core-a" || os.Getenv("HC_SOCKET") == origin {
				t.Fatal("wrong Core or parent environment changed")
			}
			if env, err := os.ReadFile(filepath.Join(dir, "env")); err != nil || string(env) != "isolated "+origin+"\n" {
				t.Fatalf("endpoint: %q %v", env, err)
			}
			records, err := s.List(ctx, true)
			if err != nil || len(records) != 1 || records[0].Status != "idle" || records[0].PID != 112 || records[0].Program != "/tools/pi" {
				t.Fatalf("list: %+v %v", records, err)
			}
			got, err := s.Get(ctx, "t7")
			if err != nil || !reflect.DeepEqual(got, records[0]) {
				t.Fatalf("get: %+v %v", got, err)
			}
			launch := RunRequest{Name: "wf-spec", CWD: "/round folder", Argv: []string{"/tools/pi", "role file", "$literal"}, RoundID: "round", LaunchID: "launch"}
			if got, err := s.Run(ctx, launch); err != nil || got.Address != "t7" {
				t.Fatalf("run: %+v %v", got, err)
			}
			if _, err := s.Send(ctx, "peer/t7", "x", ""); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("remote send: %v", err)
			}
			if _, err := s.Send(ctx, "t7", "x", "done"); !errors.Is(err, ErrInvalidRequest) {
				t.Fatalf("invalid condition: %v", err)
			}
			for i, v := range []struct{ text, cond string }{{"do\nwork", "idle"}, {"/new", ""}, {"hold", "working"}} {
				answer, err := s.Send(ctx, "t7", v.text, v.cond)
				if err != nil || answer.Turn != uint64(i) || answer.Confirmed() != (i == 0) || (answer.Started == nil) != (i == 2) {
					t.Fatalf("send %d: %+v %v", i, answer, err)
				}
			}
			if screen, err := s.Read(ctx, "t7"); err != nil || screen.Complete || screen.Text != "screen" {
				t.Fatalf("screen: %+v %v", screen, err)
			}
			if got, err := s.Kill(ctx, "t7"); err != nil || got.State != "finished" || got.FinishedMS != 1300 {
				t.Fatalf("kill: %+v %v", got, err)
			}
			if err := s.Remove(ctx, "t7"); err != nil {
				t.Fatal(err)
			}
			if snap, err := s.Subscribe(ctx, Filter{RoundID: "round"}); err != nil || snap.Seq != 0 {
				t.Fatalf("subscribe: %+v %v", snap, err)
			}
			if _, err := s.Get(ctx, "t7"); !errors.Is(err, ErrInvalidRequest) {
				t.Fatal("control call on event session")
			}
			if beat, err := s.Next(ctx); err != nil || beat.Kind != "heartbeat" || beat.Seq != 3 {
				t.Fatalf("notification: %+v %v", beat, err)
			}
			s.Close()
			data, err := os.ReadFile(filepath.Join(dir, "calls"))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(data)), "\n")
			want := []string{
				`"hello","params":{"generation":1,"framed":false}`,
				`"terminal.list","params":{"all":true}`,
				`"terminal.get","params":{"terminal":"t7"}`,
				`"terminal.run","params":{"argv":["/tools/pi","role file","$literal"],"name":"wf-spec","cwd":"/round folder","env":{"FACTORY_LAUNCH_ID":"launch"},"labels":{"factory.round":"round","factory.launch":"launch"},"no_parent":true,"no_notify":true,"keep":false,"rm":false,"wait":false}`,
				`"terminal.send","params":{"terminal":"t7","text":"do\nwork","if":"idle","wait":false}`,
				`"terminal.send","params":{"terminal":"t7","text":"/new","wait":false}`,
				`"terminal.send","params":{"terminal":"t7","text":"hold","if":"working","wait":false}`,
				`"terminal.read","params":{"terminal":"t7","lines":0}`,
				`"terminal.kill","params":{"terminal":"t7"}`,
				`"terminal.rm","params":{"terminal":"t7"}`,
				`"events.subscribe","params":{"labels":{"factory.round":"round"}}`,
			}
			if len(lines) != len(want) {
				t.Fatalf("requests: %s", data)
			}
			for i, fragment := range want {
				var a, b any
				literal := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%s}`, i+1, fragment)
				if json.Unmarshal([]byte(lines[i]), &a) != nil || json.Unmarshal([]byte(literal), &b) != nil || !reflect.DeepEqual(a, b) {
					t.Fatalf("request %d: %s, want %s", i, lines[i], literal)
				}
			}
		})
	}
}

func TestCoreProtocolRefusals(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second) // clock-bound
	defer cancel()
	expired, stop := context.WithDeadline(ctx, time.Unix(1, 0))
	defer stop()
	if _, err := openSession(expired, exec.Command("/nonexistent"), OpenOptions{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expired connection: %v", err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := FindCore(); !errors.Is(err, exec.ErrNotFound) {
		t.Fatalf("missing hc: %v", err)
	}
	for _, test := range []struct {
		name, reply string
		want        error
	}{
		{"generation", resultLine(1, strings.Replace(wireHello, `"generation":1`, `"generation":2`, 1)), ErrIncompatible},
		{"wrong-core", resultLine(1, strings.Replace(wireHello, "core-a", "core-b", 1)), ErrWrongCore},
		{"capability", resultLine(1, strings.Replace(wireHello, "terminal.kill", "extra", 1)), ErrIncompatible},
		{"framed", resultLine(1, strings.Replace(wireHello, "false", "true", 1)), ErrIncompatible},
		{"wrong-id", resultLine(99, wireHello), ErrProtocol},
		{"error-and-result", `{"id":1,"jsonrpc":"2.0","result":{},"error":{}}`, ErrProtocol},
		{"malformed", `{"private-marker"`, ErrProtocol},
		{"EOF", "EOF", ErrDisconnected},
	} {
		t.Run(test.name, func(t *testing.T) {
			c, _ := scriptCore(t, test.reply)
			s, err := c.Open(ctx, OpenOptions{CoreID: "core-a", Required: StartupMethods()})
			if s != nil || !errors.Is(err, test.want) || strings.Contains(err.Error(), "private") {
				t.Fatalf("hello: %v", err)
			}
		})
	}
	for _, body := range []string{`{}`, `{"terminals":null}`, `{"terminals":[{}]}`, `{"terminals":[` + wireLive + `,` + wireLive + `]}`,
		`{"terminals":[` + wireLive + `,` + strings.ReplaceAll(wireLive, "t7", "t8") + `]}`, `{"terminals":[],"large":"` + strings.Repeat("a", maxLine) + `"}`} {
		client, _ := scriptCore(t, resultLine(1, wireHello), resultLine(2, body))
		s, err := client.Open(ctx, OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		rows, err := s.List(ctx, false)
		s.Close()
		if !errors.Is(err, ErrProtocol) || rows != nil {
			t.Fatalf("bad listing: %v %v", rows, err)
		}
	}
	for _, row := range []struct {
		body string
		call func(Session) error
	}{
		{wireLive, func(s Session) error { _, err := s.Get(ctx, "t8"); return err }},
		{`{"removed":"t8"}`, func(s Session) error { return s.Remove(ctx, "t7") }},
		{`{"started":true}`, func(s Session) error { _, err := s.Send(ctx, "t7", "work", "idle"); return err }},
		{`{"text":"private-screen","how":"screen"}`, func(s Session) error { _, err := s.Read(ctx, "t7"); return err }},
		{`{"terminals":[]}`, func(s Session) error { _, err := s.Subscribe(ctx, Filter{LaunchID: "x"}); return err }},
	} {
		client, _ := scriptCore(t, resultLine(1, wireHello), resultLine(2, row.body))
		s, err := client.Open(ctx, OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		err = row.call(s)
		s.Close()
		if !errors.Is(err, ErrProtocol) {
			t.Fatalf("missing or wrong response fields: %v", err)
		}
	}
	for _, kind := range []string{"not_found", "blocked", "private-marker"} {
		client, _ := scriptCore(t, resultLine(1, wireHello), fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"error":{"code":-32000,"message":"private-message","data":{"kind":%q,"hint":"private-hint"}}}`, kind))
		s, err := client.Open(ctx, OpenOptions{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.Get(ctx, "t7")
		s.Close()
		var e *RPCError
		if !errors.As(err, &e) || strings.Contains(err.Error(), "private") || errors.Is(err, ErrNotFound) != (kind == "not_found") || (kind == "blocked" && e.Kind != "blocked") {
			t.Fatalf("unsafe or incorrect error: %v", err)
		}
	}
}

func TestCoreConnectorCancellation(t *testing.T) {
	for _, mode := range []string{"read", "write", "handoff"} {
		t.Run(mode, func(t *testing.T) {
			// fd 3 is a one-byte barrier. fd 4 holds the peer until cancellation.
			ready, signal, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer ready.Close()
			defer signal.Close()
			gate, release, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer gate.Close()
			defer release.Close()
			body := `IFS= read -r hello; printf '%s\n' '` + resultLine(1, wireHello) + `'
case "$1" in
  write) IFS= read -r -n 1 byte ;;
  read) IFS= read -r request ;;
  handoff) printf '%s\n' '{}' '{}' ;;
esac
printf x >&3
IFS= read -r wait <&4`
			cmd := exec.Command("/bin/bash", "-c", body, "fixture", mode)
			cmd.ExtraFiles = []*os.File{signal, gate}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s, err := openSession(ctx, cmd, OpenOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			signal.Close()
			gate.Close()
			done := make(chan error, 1)
			switch mode {
			case "read":
				go func() { _, err := s.Get(ctx, "t7"); done <- err }()
			case "write":
				go func() { _, err := s.Send(ctx, "t7", strings.Repeat("x", 4<<20), ""); done <- err }()
			}
			if err := ready.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil { // clock-bound
				t.Fatal(err)
			}
			if _, err := io.ReadFull(ready, make([]byte, 1)); err != nil {
				t.Fatal(err)
			}
			cancel()
			want := context.Canceled
			if mode == "handoff" {
				want = nil
				go func() { s.Close(); done <- nil }()
			}
			select {
			case err := <-done:
				if !errors.Is(err, want) {
					t.Fatalf("cancellation: %v, want %v", err, want)
				}
			case <-time.After(10 * time.Second): // clock-bound
				t.Fatal("connector did not join")
			}
			s.Close()
			if err := syscall.Kill(cmd.Process.Pid, 0); !errors.Is(err, syscall.ESRCH) {
				t.Fatalf("child still present: %v", err)
			}
		})
	}
}
