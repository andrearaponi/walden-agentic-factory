package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Exercise the fixture through the same entry points as the verification
// recipes. No production connector or agent is required for this test.
func TestCoreFixtureDoctorAndCleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute) // clock-bound
	t.Cleanup(cancel)
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(repo, ".agents/skills/verify-factory/scripts/verify-factory.sh")
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	trip := filepath.Join(base, "host-called")
	if err := os.WriteFile(filepath.Join(base, "hc"), []byte("#!/bin/sh\ntouch \"$TRIPWIRE\"\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	call := func(root, sub string, args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, helper, append([]string{sub, "--scratch", root}, args...)...)
		cmd.Env = append(os.Environ(), "PATH="+base+":"+os.Getenv("PATH"), "TRIPWIRE="+trip,
			"HC_SOCKET=host", "HC_SESSION=host", "HC_TERMINAL_ID=t9", "HC_TERMINAL_SOCKET=host",
			"FACTORY_LAUNCH_ID=host", "HERDR_PANE_ID=foreign", "OTEL_EXPORTER_OTLP_ENDPOINT=http://collector.invalid")
		return cmd
	}
	run := func(cmd *exec.Cmd, ok bool, contains string) {
		t.Helper()
		out, err := cmd.CombinedOutput()
		if ok != (err == nil) || !bytes.Contains(out, []byte(contains)) {
			t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
		}
	}
	a, b := filepath.Join(base, "one"), filepath.Join(base, "two")
	for i, root := range []string{a, b} {
		t.Cleanup(func() {
			if _, err := os.Stat(root); err == nil {
				out, e := call(root, "cleanup").CombinedOutput()
				if e != nil {
					t.Errorf("cleanup: %s %v", out, e)
				}
			}
		})
		run(call(root, "launch", "--worktree", repo, "--prefix", fmt.Sprintf("vf%d", i+1)), true, "launch: ok")
		run(call(root, "doctor"), true, "doctor=OK")
		run(call(root, "exec", "--", "sh", "-c", `test "$HOME" = "$SCRATCH/home" && test "$HC_SOCKET" = "$SCRATCH/fake-core/endpoint" &&
			test -z "${HC_TERMINAL_ID-}${HC_TERMINAL_SOCKET-}${HERDR_PANE_ID-}${FACTORY_LAUNCH_ID-}${OTEL_EXPORTER_OTLP_ENDPOINT-}" &&
			test "$LOCK_DIR" = "$SCRATCH/locks" && test "$FACTORY_NOTIFY_SILENT" = 1 && echo isolated`), true, "isolated")
	}
	connect := func(root string) (io.WriteCloser, *json.Decoder, func()) {
		t.Helper()
		cmd := call(root, "exec", "--", "hc", "connect")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err = cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			in.Close()
			if cmd.ProcessState == nil {
				_ = cmd.Wait()
			}
		})
		return in, json.NewDecoder(out), func() { in.Close(); _ = cmd.Wait() }
	}
	send := func(in io.Writer, method, params string) {
		t.Helper()
		if _, err := fmt.Fprintf(in, `{"jsonrpc":"2.0","id":1,"method":%q,"params":%s}`+"\n", method, params); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(dec *json.Decoder, want string) {
		t.Helper()
		var msg json.RawMessage
		if err := dec.Decode(&msg); err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, msg); err != nil || !strings.Contains(buf.String(), want) {
			t.Fatalf("want %s in %s", want, msg)
		}
	}
	in, control, done := connect(a)
	watch, events, endWatch := connect(a)
	other, peer, endOther := connect(b)
	send(in, "hello", `{"generation":1}`)
	receive(control, `"generation":1`)
	send(watch, "events.subscribe", `{"labels":{"factory.round":"r"}}`)
	receive(events, `"terminals":[]`)
	barrier := filepath.Join(a, "fake-core", "hold.terminal.run")
	write(t, barrier, "")
	t.Cleanup(func() { _ = os.Remove(barrier) })
	send(in, "terminal.run", `{"name":"worker","argv":["/bin/false","private-argument"],"env":{"EXAMPLE":"private-environment"},"cwd":"/round","labels":{"factory.round":"r"}}`)
	receive(events, `"type":"created"`)
	if err := os.Remove(barrier); err != nil {
		t.Fatal(err)
	}
	receive(control, `"address":"t1"`)
	receive(events, `"state":"idle"`)
	send(in, "terminal.send", `{"terminal":"t1","text":"private-input"}`)
	receive(control, `"started":true`)
	for _, want := range []string{`"state":"working"`, `"state":"done"`, `"turn":1`} {
		receive(events, want)
	}
	write(t, filepath.Join(a, "fake-core", "fail-stream"), "")
	if err := events.Decode(new(json.RawMessage)); err != io.EOF {
		t.Fatalf("expected disconnect, got %v", err)
	}
	endWatch()
	send(in, "terminal.get", `{"terminal":"t1"}`)
	receive(control, `"turn":1`)
	done()
	for _, name := range []string{"calls.jsonl", "state.json", "events.jsonl"} {
		if strings.Contains(readFile(t, filepath.Join(a, "fake-core", name)), "private-") {
			t.Fatalf("private input in %s", name)
		}
	}
	fake := filepath.Join(a, "fake-bin", "hc")
	if err := os.Rename(fake, fake+".saved"); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"remove", "substitute", "symlink"} {
		switch action {
		case "substitute":
			if err := os.WriteFile(fake, []byte("#!/bin/sh\ntouch \"$TRIPWIRE\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
		case "symlink":
			if err := os.Remove(fake); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(fake+".saved", fake); err != nil {
				t.Fatal(err)
			}
		}
		run(call(a, "doctor"), false, "fake runtime")
		run(call(a, "exec", "--", "hc", "connect"), false, "fake runtime")
	}
	if _, err := os.Stat(trip); !os.IsNotExist(err) {
		t.Fatal("substituted or host executable reached")
	}
	if err := os.Rename(fake+".saved", fake); err != nil {
		t.Fatal(err)
	}
	evidence := filepath.Join(base, "evidence")
	if err := os.Mkdir(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(evidence, "proof"), "saved")
	// A bad cleanup location must preserve the scratch and unrelated process.
	run(call(a, "cleanup", "--evidence", filepath.Join(a, "oops")), false, "inside scratch")
	write(t, filepath.Join(a, "fake-core", fmt.Sprintf("client.%d", os.Getpid())), "")
	orphan, orphanOut, endOrphan := connect(a)
	send(orphan, "hello", "{}")
	receive(orphanOut, `"generation":1`)
	run(call(a, "cleanup", "--evidence", evidence), true, "cleanup: ok")
	if err := orphanOut.Decode(new(json.RawMessage)); err != io.EOF {
		t.Fatalf("scratch connector survived: %v", err)
	}
	endOrphan()
	if _, err := os.Stat(a); !os.IsNotExist(err) || readFile(t, filepath.Join(evidence, "proof")) != "saved" {
		t.Fatal("cleanup lost evidence or left scratch")
	}
	send(other, "terminal.list", "{}")
	receive(peer, `"terminals":[]`)
	endOther()
	run(call(b, "cleanup"), true, "cleanup: ok")
}
