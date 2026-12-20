package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"syscall"
	"testing"
)

// questionDesktop checks the append and its lock from inside delivery, not
// after the command has returned.
type questionDesktop struct {
	lock, log          string
	calls              int
	title, body        string
	unlocked, appended bool
	fail               bool
}

func (d *questionDesktop) OSAScript(_ context.Context, title, body string) error {
	d.calls++
	d.title, d.body = title, body
	file, err := os.OpenFile(d.lock, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer file.Close()
	d.unlocked = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil
	data, err := os.ReadFile(d.log)
	d.appended = err == nil && bytes.Count(data, []byte(`"type":"question.asked"`)) == 3
	if d.fail {
		return errors.New("desktop unavailable")
	}
	return nil
}
func (d *questionDesktop) NotifySend(context.Context, string, string) error {
	d.calls++
	return errors.New("desktop unavailable")
}

func TestCoreBlockingQuestionAlert(t *testing.T) {
	for _, mode := range []string{"desktop", "bell", "silent", "log failure"} {
		t.Run(mode, func(t *testing.T) {
			f := asCore(newFixture(t))
			f.as(orch)
			t.Setenv("FACTORY_NOTIFY_SILENT", "")
			if mode == "silent" {
				t.Setenv("FACTORY_NOTIFY_SILENT", "1")
			}
			log := f.at("state", "notifications.log")
			d := &questionDesktop{lock: f.at("state", "events.lock"), log: f.at("board", "events.jsonl"), fail: mode == "bell"}
			ask := func(audience string, blocking bool) result {
				t.Helper()
				var out, warn bytes.Buffer
				env := f.env([]string{"ask", "--file", f.questionFile(question(audience, blocking))}, &out, &warn)
				env.Herdr = f.core
				env.Desktop = d
				code := Main(env)
				return result{code, out.String(), warn.String()}
			}
			ask("operator", false).want(t, 0, "question 1\n", "")
			ask("assistant", true).want(t, 0, "question 2\n", "")
			if d.calls != 0 || f.bytesOf(log) != "(no file)" {
				t.Fatal("unexpected immediate alert")
			}
			if mode == "log failure" {
				if err := os.Mkdir(log, 0700); err != nil {
					t.Fatal(err)
				}
			}
			got := ask("operator", true)
			if got.code != 0 || got.stdout != "question 3\n" || f.last().Type != "question.asked" || len(f.core.Accepted()) > 0 {
				t.Fatalf("question: %+v", got)
			}
			const title = "[round] factory: question 3 blocks the round"
			if mode == "log failure" {
				if !strings.Contains(got.stderr, "notifications.log") {
					t.Errorf("log failure: %+v", got)
				}
			} else if data := f.bytesOf(log); strings.Count(data, "\n") != 1 || !strings.HasSuffix(data, "\t"+title+"\tGo on?\n") {
				t.Errorf("notification log %q", data)
			}
			if mode != "silent" && (!d.unlocked || !d.appended || d.title != title || d.body != "Go on?") {
				t.Fatalf("notifier: %+v", d)
			}
			if d.calls != map[string]int{"silent": 0, "bell": 2, "desktop": 1, "log failure": 1}[mode] || (got.stderr == "\a") != (mode == "bell") {
				t.Fatalf("calls=%d output=%+v", d.calls, got)
			}
			for _, q := range f.core.Calls() {
				if q.Method != "hello" && q.Method != "terminal.get" {
					t.Fatalf("alert used Core: %v", q)
				}
			}
		})
	}
}
