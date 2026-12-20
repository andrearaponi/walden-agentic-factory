package notify

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
)

func TestCoreLocalNotificationCascade(t *testing.T) {
	for _, mode := range []string{"first", "second", "bell", "silent", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			isolateNotifyEnv(t)
			t.Setenv("HERDR_ENV", "1")
			if mode != "disabled" {
				t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:1")
			}
			if mode == "silent" {
				t.Setenv("FACTORY_NOTIFY_SILENT", "1")
			}
			bin, dir := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "factory.env"), []byte("ROUND=round-4\n"), 0600); err != nil {
				t.Fatal(err)
			}
			log := filepath.Join(dir, "state", "notifications.log")
			t.Setenv("NOTIFY_LOG", log)
			for _, name := range []string{"hc", "herdr", "herdr-app"} {
				installFakeBin(t, bin, name, "exit 0")
			}
			first, second := "exit 0", "exit 0"
			if mode == "second" || mode == "bell" {
				first = "exit 1"
			}
			if mode == "bell" {
				second = "exit 1"
			}
			const checkLog = `test -s "$NOTIFY_LOG" || echo 'delivery before log' > "$NOTIFY_LOG.late"` + "\n"
			osa := installFakeBin(t, bin, "osascript", checkLog+first)
			send := installFakeBin(t, bin, "notify-send", checkLog+second)
			t.Setenv("PATH", bin)
			const title = `-decision "quoted"`
			const body = `-one 'two' $HOME $(exit 1)`
			const displayed = "[round-4] " + title
			var stdout, stderr bytes.Buffer
			if err := Send(Options{Factory: dir, Title: title, Body: body, Stdout: &stdout, Stderr: &stderr}); err != nil || stderr.Len() != 0 {
				t.Fatalf("Send: %v %s", err, stderr.String())
			}
			want := "notify: " + displayed + " — " + body + "\n"
			if mode == "bell" {
				want = "\a" + want
			}
			if stdout.String() != want {
				t.Fatalf("got %q, want %q", stdout.String(), want)
			}
			for _, path := range []string{log + ".late", filepath.Join(bin, "herdr.record"), filepath.Join(bin, "hc.record"), filepath.Join(bin, "herdr-app.record")} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("unexpected file: %s", path)
				}
			}
			data, err := os.ReadFile(log)
			if err != nil || strings.Count(string(data), "\n") != 1 || !strings.HasSuffix(string(data), "\t"+displayed+"\t"+body+"\n") {
				t.Fatalf("log: %q %v", data, err)
			}
			for path, called := range map[string]bool{osa: mode != "silent", send: mode == "second" || mode == "bell"} {
				data, err := os.ReadFile(path)
				if !called && !os.IsNotExist(err) || called && (!strings.HasSuffix(string(data), "[--]["+displayed+"]["+body+"]\n") || strings.Count(string(data), "\n") != 1) {
					t.Fatalf("notifier args: %s: %q %v", path, data, err)
				}
			}
			if mode == "disabled" {
				if _, err := os.Stat(filepath.Join(dir, "state", "telemetry")); !os.IsNotExist(err) {
					t.Error("disabled notification wrote telemetry")
				}
				return
			}
			channel := "desktop"
			if mode == "bell" || mode == "silent" {
				channel = "bell"
			}
			if got := readSpoolSingle(t, dir)["attrs"].(map[string]any)["notify.channel"]; got != channel {
				t.Errorf("got channel %v, want %s", got, channel)
			}
		})
	}
	t.Run("independent deadlines", func(t *testing.T) {
		isolateNotifyEnv(t)
		clk := clocktest.New(time.Unix(1, 0))
		d := &fakeDesktop{osaHang: true, sendHang: true, osaEntered: make(chan struct{}, 1), sendEntered: make(chan struct{}, 1)}
		dir := t.TempDir()
		var out bytes.Buffer
		done := make(chan error, 1)
		go func() {
			done <- Send(Options{Factory: dir, Title: "t", Stdout: &out, After: clk.After, Now: clk.Now, Desktop: d})
		}()
		for i, ch := range []chan struct{}{d.osaEntered, d.sendEntered} {
			select {
			case <-ch:
			case <-time.After(5 * time.Second): // clock-bound
				t.Fatal("no notifier call")
			}
			if clk.Count(10*time.Second) != i+1 { // clock-bound
				t.Fatalf("wrong budgets: %v", clk.Asked())
			}
			clk.Advance(10 * time.Second) // clock-bound
		}
		if err := <-done; err != nil || out.String() != "\anotify: t\n" {
			t.Fatalf("bell: %v %q", err, out.String())
		}
	})
}
