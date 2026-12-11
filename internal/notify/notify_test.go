package notify

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	if err := os.Unsetenv(key); err != nil {
		t.Fatal(err)
	}
}

func isolateNotifyEnv(t *testing.T) {
	t.Helper()
	unsetEnv(t, "FACTORY_NOTIFY_SILENT")
	unsetEnv(t, "HERDR_ENV")
	unsetEnv(t, "OTEL_EXPORTER_OTLP_ENDPOINT")
	unsetEnv(t, "OTEL_SDK_DISABLED")
	unsetEnv(t, "FACTORY_OTEL_CAPTURE")
}

func readSpoolSingle(t *testing.T, factory string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(factory, "state", "telemetry", "events.jsonl"))
	if err != nil {
		t.Fatalf("read spool: %v", err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected 1 spool line, got %d:\n%s", len(lines), string(data))
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &obj); err != nil {
		t.Fatalf("unmarshal spool line: %v", err)
	}
	return obj
}

func TestNotify_R4_AC1_MissingOrFileFactory(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	base := t.TempDir()
	missing := filepath.Join(base, "no-such-factory")
	regFile := filepath.Join(base, "regular-file")
	if err := os.WriteFile(regFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, target := range []string{missing, regFile} {
		var stdout, stderr bytes.Buffer
		hf := &herdrtest.Fake{}
		df := &fakeDesktop{}
		err := Send(Options{
			Factory: target,
			Title:   "Alert",
			Body:    "Body",
			Stdout:  &stdout,
			Stderr:  &stderr,
			Herdr:   hf,
			Desktop: df,
		})
		if err == nil || !strings.Contains(err.Error(), target) {
			t.Errorf("Send(%s) err = %v, want error naming %s", target, err, target)
		}
		if stdout.Len() != 0 {
			t.Errorf("Send(%s) stdout = %q, want empty", target, stdout.String())
		}
		if len(hf.Calls()) != 0 {
			t.Errorf("Send(%s) invoked Herdr: %v", target, hf.Calls())
		}
		if len(df.Calls()) != 0 {
			t.Errorf("Send(%s) invoked Desktop: %v", target, df.Calls())
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("missing factory folder was created")
	}
}

func TestNotify_R4_AC2_RoundPrefixFormatting(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	fixedNow := time.Date(2026, 12, 10, 14, 30, 0, 0, time.UTC)
	fixedZone := time.FixedZone("UTC", 0)

	// 1. With ROUND="r1" in factory.env.
	fac1 := t.TempDir()
	if err := os.WriteFile(filepath.Join(fac1, "factory.env"), []byte("ROUND=\"r1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var out1, err1 bytes.Buffer
	hf1 := &herdrtest.Fake{}
	df1 := &fakeDesktop{}
	if err := Send(Options{
		Factory: fac1,
		Title:   "title",
		Body:    "body",
		Stdout:  &out1,
		Stderr:  &err1,
		Now:     func() time.Time { return fixedNow },
		Zone:    fixedZone,
		Herdr:   hf1,
		Desktop: df1,
	}); err != nil {
		t.Fatalf("Send(r1): %v", err)
	}
	if out1.String() != "notify: [r1] title — body\n" {
		t.Errorf("stdout = %q, want %q", out1.String(), "notify: [r1] title — body\n")
	}
	log1, err := os.ReadFile(filepath.Join(fac1, "state", "notifications.log"))
	if err != nil {
		t.Fatal(err)
	}
	if string(log1) != "2026-12-10 14:30\t[r1] title\tbody\n" {
		t.Errorf("log = %q", string(log1))
	}
	if calls := hf1.Calls(); len(calls) != 1 || calls[0].Args[0] != "[r1] title" {
		t.Errorf("herdr calls = %+v, want displayed title [r1] title", calls)
	}
	rec1 := readSpoolSingle(t, fac1)
	if rec1["body"] != "[r1] title" {
		t.Errorf("spool body = %v, want [r1] title", rec1["body"])
	}

	// 2. Without ROUND (and missing factory.env).
	for _, tc := range []struct {
		name string
		env  string
	}{
		{"empty-round", "ROUND=\n"},
		{"no-factory-env", ""},
	} {
		fac := t.TempDir()
		if tc.env != "" {
			if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte(tc.env), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		var out, errBuf bytes.Buffer
		hf := &herdrtest.Fake{}
		if err := Send(Options{
			Factory: fac,
			Title:   "title",
			Body:    "body",
			Stdout:  &out,
			Stderr:  &errBuf,
			Now:     func() time.Time { return fixedNow },
			Zone:    fixedZone,
			Herdr:   hf,
			Desktop: &fakeDesktop{},
		}); err != nil {
			t.Fatalf("Send(%s): %v", tc.name, err)
		}
		if out.String() != "notify: title — body\n" {
			t.Errorf("%s stdout = %q", tc.name, out.String())
		}
		logBytes, err := os.ReadFile(filepath.Join(fac, "state", "notifications.log"))
		if err != nil {
			t.Fatal(err)
		}
		if string(logBytes) != "2026-12-10 14:30\ttitle\tbody\n" {
			t.Errorf("%s log = %q", tc.name, string(logBytes))
		}
		if calls := hf.Calls(); len(calls) != 1 || calls[0].Args[0] != "title" {
			t.Errorf("%s herdr calls = %+v", tc.name, calls)
		}
		rec := readSpoolSingle(t, fac)
		if rec["body"] != "title" {
			t.Errorf("%s spool body = %v, want title", tc.name, rec["body"])
		}
	}
}

func TestNotify_R4_AC3_NotificationsLogAndMachineZone(t *testing.T) {
	// Subprocess helper entry for verifying nil Zone defaults to view.MachineZone() independent of TZ.
	if fac := os.Getenv("TEST_NOTIFY_SUBPROCESS_FACTORY"); fac != "" {
		fixedNow := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
		if err := Send(Options{
			Factory: fac,
			Title:   "ZoneCheck",
			Body:    "",
			Now:     func() time.Time { return fixedNow },
			Zone:    nil, // must default to view.MachineZone()
		}); err != nil {
			t.Fatalf("subprocess Send: %v", err)
		}
		return
	}

	isolateNotifyEnv(t)
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")

	fac := t.TempDir()
	// Synthetic non-host zone (+05:45): 2026-12-10 10:00 UTC -> 15:45 +05:45.
	zone := time.FixedZone("NPT", 5*3600+45*60)
	t1 := time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 12, 10, 10, 5, 0, 0, time.UTC)

	if err := Send(Options{
		Factory: fac,
		Title:   "Alert",
		Body:    "Need OK",
		Now:     func() time.Time { return t1 },
		Zone:    zone,
	}); err != nil {
		t.Fatalf("first Send: %v", err)
	}
	if err := Send(Options{
		Factory: fac,
		Title:   "Ping",
		Body:    "",
		Now:     func() time.Time { return t2 },
		Zone:    zone,
	}); err != nil {
		t.Fatalf("second Send: %v", err)
	}

	got, err := os.ReadFile(filepath.Join(fac, "state", "notifications.log"))
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-12-10 15:45\tAlert\tNeed OK\n2026-12-10 15:50\tPing\t\n"
	if string(got) != want {
		t.Fatalf("notifications.log:\n%q\nwant:\n%q", string(got), want)
	}

	// Subprocess TZ check: two extreme caller TZ values must both log in view.MachineZone().
	fixedNow := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	wantTS := fixedNow.In(view.MachineZone()).Format("2006-01-02 15:04")
	for _, tz := range []string{"Pacific/Kiritimati", "Pacific/Niue"} {
		subFac := t.TempDir()
		cmd := exec.Command(os.Args[0], "-test.run=^TestNotify_R4_AC3_NotificationsLogAndMachineZone$")
		cmd.Env = append(os.Environ(),
			"TEST_NOTIFY_SUBPROCESS_FACTORY="+subFac,
			"FACTORY_NOTIFY_SILENT=1",
			"OTEL_EXPORTER_OTLP_ENDPOINT=",
			"TZ="+tz,
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("subprocess TZ=%s failed: %v\n%s", tz, err, out)
		}
		line, err := os.ReadFile(filepath.Join(subFac, "state", "notifications.log"))
		if err != nil {
			t.Fatal(err)
		}
		wantLine := wantTS + "\tZoneCheck\t\n"
		if string(line) != wantLine {
			t.Fatalf("TZ=%s logged %q, want %q (MachineZone)", tz, string(line), wantLine)
		}
	}
}

func TestNotify_R4_AC4_StdoutSummaryFormat(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")

	fac := t.TempDir()
	if err := os.WriteFile(filepath.Join(fac, "factory.env"), []byte("ROUND=r1\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out1 bytes.Buffer
	if err := Send(Options{
		Factory: fac, Title: "Alert", Body: "Need OK",
		Stdout: &out1, Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatal(err)
	}
	if out1.String() != "notify: [r1] Alert — Need OK\n" {
		t.Fatalf("non-empty body stdout = %q", out1.String())
	}

	var out2 bytes.Buffer
	if err := Send(Options{
		Factory: fac, Title: "Alert", Body: "",
		Stdout: &out2, Herdr: &herdrtest.Fake{}, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatal(err)
	}
	if out2.String() != "notify: [r1] Alert\n" {
		t.Fatalf("empty body stdout = %q, want no trailing dash", out2.String())
	}
}

func TestNotify_R4_AC5_UnwritableNotificationsLogWarnsAndContinues(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")

	fac := t.TempDir()
	// Place a directory at state/notifications.log so opening it fails.
	if err := os.MkdirAll(filepath.Join(fac, "state", "notifications.log"), 0o755); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	hf := &herdrtest.Fake{}
	if err := Send(Options{
		Factory: fac, Title: "Alert", Body: "body",
		Stdout: &stdout, Stderr: &stderr,
		Herdr: hf, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatalf("Send returned error %v, want nil (exit 0)", err)
	}
	if !strings.Contains(stderr.String(), "state/notifications.log") {
		t.Errorf("stderr = %q, want warning naming state/notifications.log", stderr.String())
	}
	if stdout.String() != "notify: Alert — body\n" {
		t.Errorf("stdout = %q, want summary line", stdout.String())
	}
	if len(hf.Calls()) != 1 {
		t.Errorf("expected Herdr to still be called once, got %d", len(hf.Calls()))
	}
}

func TestNotify_R5_AC1_HerdrSuccessAndTimeout(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	// 1. Non-empty body -> --body and --sound request; zero desktop calls; no \a; channel "herdr".
	fac1 := t.TempDir()
	var out1, err1 bytes.Buffer
	hf1 := &herdrtest.Fake{}
	df1 := &fakeDesktop{}
	clk1 := clocktest.New(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	if err := Send(Options{
		Factory: fac1, Title: "t", Body: "b",
		Stdout: &out1, Stderr: &err1,
		Now: clk1.Now, After: clk1.After, Herdr: hf1, Desktop: df1,
	}); err != nil {
		t.Fatal(err)
	}
	wantCall1 := []herdrtest.Call{{Method: "notification show", Args: []string{"t", "--body", "b", "--sound", "request"}}}
	if !reflect.DeepEqual(hf1.Calls(), wantCall1) {
		t.Fatalf("Herdr calls = %+v, want %+v", hf1.Calls(), wantCall1)
	}
	if len(df1.Calls()) != 0 {
		t.Fatalf("Desktop should not be called, got %+v", df1.Calls())
	}
	if strings.Contains(out1.String(), "\a") || out1.String() != "notify: t — b\n" {
		t.Fatalf("stdout = %q", out1.String())
	}
	attrs1 := readSpoolSingle(t, fac1)["attrs"].(map[string]any)
	if attrs1["notify.channel"] != "herdr" {
		t.Fatalf("notify.channel = %v, want herdr", attrs1["notify.channel"])
	}

	// 2. Empty body -> omits --body, keeps --sound request.
	fac2 := t.TempDir()
	var out2 bytes.Buffer
	hf2 := &herdrtest.Fake{}
	if err := Send(Options{
		Factory: fac2, Title: "t", Body: "",
		Stdout: &out2, Herdr: hf2, Desktop: &fakeDesktop{},
	}); err != nil {
		t.Fatal(err)
	}
	wantCall2 := []herdrtest.Call{{Method: "notification show", Args: []string{"t", "--sound", "request"}}}
	if !reflect.DeepEqual(hf2.Calls(), wantCall2) {
		t.Fatalf("Herdr empty-body calls = %+v, want %+v", hf2.Calls(), wantCall2)
	}

	// 3. Herdr hanging past 10s limit is cancelled via clocktest.Clock and falls through.
	fac3 := t.TempDir()
	clk3 := clocktest.New(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	herdrEntered := make(chan struct{}, 1)
	hf3 := &herdrtest.Fake{
		Silent: true,
		OnCall: func(herdrtest.Call) { herdrEntered <- struct{}{} },
	}
	df3 := &fakeDesktop{}
	var out3 bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- Send(Options{
			Factory: fac3, Title: "hang", Body: "b",
			Stdout: &out3, Now: clk3.Now, After: clk3.After,
			Herdr: hf3, Desktop: df3,
		})
	}()
	<-herdrEntered
	clk3.Advance(10 * time.Second) // clock-bound
	if err := <-done; err != nil {
		t.Fatalf("Send after Herdr timeout: %v", err)
	}
	if calls := df3.Calls(); len(calls) != 1 || calls[0].Method != "osascript" {
		t.Fatalf("expected fallback to osascript after Herdr timeout, got %+v", calls)
	}
	attrs3 := readSpoolSingle(t, fac3)["attrs"].(map[string]any)
	if attrs3["notify.channel"] != "desktop" {
		t.Fatalf("notify.channel = %v, want desktop", attrs3["notify.channel"])
	}
}

func TestNotify_R5_AC2_DesktopCascadeAndTimeouts(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	// 1. HERDR_ENV unset -> skips Herdr, osascript succeeds, notify-send not called.
	fac1 := t.TempDir()
	hf1 := &herdrtest.Fake{}
	df1 := &fakeDesktop{}
	var out1 bytes.Buffer
	if err := Send(Options{
		Factory: fac1, Title: "t1", Body: "b1",
		Stdout: &out1, Herdr: hf1, Desktop: df1,
	}); err != nil {
		t.Fatal(err)
	}
	if len(hf1.Calls()) != 0 {
		t.Fatalf("Herdr called when HERDR_ENV unset: %+v", hf1.Calls())
	}
	if calls := df1.Calls(); len(calls) != 1 || calls[0].Method != "osascript" {
		t.Fatalf("desktop calls = %+v, want [osascript]", calls)
	}
	if strings.Contains(out1.String(), "\a") {
		t.Fatalf("unexpected bell in stdout: %q", out1.String())
	}
	if ch := readSpoolSingle(t, fac1)["attrs"].(map[string]any)["notify.channel"]; ch != "desktop" {
		t.Fatalf("channel = %v, want desktop", ch)
	}

	// 2. HERDR_ENV=1, Herdr fails, osascript hangs 10s -> notify-send succeeds.
	t.Setenv("HERDR_ENV", "1")
	fac2 := t.TempDir()
	clk2 := clocktest.New(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	hf2 := &herdrtest.Fake{Err: errors.New("herdr down")}
	osaEntered := make(chan struct{}, 1)
	df2 := &fakeDesktop{osaHang: true, osaEntered: osaEntered}
	var out2 bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- Send(Options{
			Factory: fac2, Title: "t2", Body: "b2",
			Stdout: &out2, Now: clk2.Now, After: clk2.After,
			Herdr: hf2, Desktop: df2,
		})
	}()
	<-osaEntered
	clk2.Advance(10 * time.Second) // clock-bound
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	calls2 := df2.Calls()
	if len(calls2) != 2 || calls2[0].Method != "osascript" || calls2[1].Method != "notify-send" {
		t.Fatalf("desktop calls = %+v, want osascript then notify-send", calls2)
	}
	if ch := readSpoolSingle(t, fac2)["attrs"].(map[string]any)["notify.channel"]; ch != "desktop" {
		t.Fatalf("channel = %v, want desktop", ch)
	}
}

func TestNotify_R5_AC3_AllFailOrHangFallsBackToBell(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	// 1. All three fail immediately.
	fac1 := t.TempDir()
	var out1 bytes.Buffer
	if err := Send(Options{
		Factory: fac1, Title: "Alert", Body: "body",
		Stdout:  &out1,
		Herdr:   &herdrtest.Fake{Err: errors.New("herdr fail")},
		Desktop: &fakeDesktop{osaErr: errors.New("no osa"), sendErr: errors.New("no send")},
	}); err != nil {
		t.Fatalf("Send returned error %v, want nil", err)
	}
	if out1.String() != "\anotify: Alert — body\n" {
		t.Fatalf("stdout = %q, want bell + summary", out1.String())
	}
	if ch := readSpoolSingle(t, fac1)["attrs"].(map[string]any)["notify.channel"]; ch != "bell" {
		t.Fatalf("channel = %v, want bell", ch)
	}

	// 2. All three hang past 10s on clocktest.Clock -> bell + exit 0.
	fac2 := t.TempDir()
	clk := clocktest.New(time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC))
	hCh := make(chan struct{}, 1)
	osaCh := make(chan struct{}, 1)
	sendCh := make(chan struct{}, 1)
	hf := &herdrtest.Fake{Silent: true, OnCall: func(herdrtest.Call) { hCh <- struct{}{} }}
	df := &fakeDesktop{osaHang: true, osaEntered: osaCh, sendHang: true, sendEntered: sendCh}

	var out2 bytes.Buffer
	done := make(chan error, 1)
	go func() {
		done <- Send(Options{
			Factory: fac2, Title: "AllHang", Body: "",
			Stdout: &out2, Now: clk.Now, After: clk.After,
			Herdr: hf, Desktop: df,
		})
	}()
	<-hCh
	clk.Advance(10 * time.Second) // clock-bound
	<-osaCh
	clk.Advance(10 * time.Second) // clock-bound
	<-sendCh
	clk.Advance(10 * time.Second) // clock-bound
	if err := <-done; err != nil {
		t.Fatalf("Send(all hang): %v", err)
	}
	if out2.String() != "\anotify: AllHang\n" {
		t.Fatalf("stdout(all hang) = %q", out2.String())
	}
	if clk.Count(10*time.Second) != 3 { // clock-bound
		t.Fatalf("expected 3 10s timers, got %d", clk.Count(10*time.Second)) // clock-bound
	}
	if ch := readSpoolSingle(t, fac2)["attrs"].(map[string]any)["notify.channel"]; ch != "bell" {
		t.Fatalf("channel = %v, want bell", ch)
	}
}

func TestNotify_R5_AC4_SilentEnvVsFactoryEnv(t *testing.T) {
	isolateNotifyEnv(t)
	t.Setenv("HERDR_ENV", "1")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")

	// 1. FACTORY_NOTIFY_SILENT=1 in process env suppresses all external delivery and \a.
	t.Setenv("FACTORY_NOTIFY_SILENT", "1")
	fac1 := t.TempDir()
	hf1 := &herdrtest.Fake{}
	df1 := &fakeDesktop{}
	var out1 bytes.Buffer
	if err := Send(Options{
		Factory: fac1, Title: "Quiet", Body: "Detail",
		Stdout: &out1, Herdr: hf1, Desktop: df1,
	}); err != nil {
		t.Fatal(err)
	}
	if len(hf1.Calls()) != 0 || len(df1.Calls()) != 0 {
		t.Fatalf("silent mode invoked notifiers: herdr=%+v desktop=%+v", hf1.Calls(), df1.Calls())
	}
	if strings.Contains(out1.String(), "\a") || out1.String() != "notify: Quiet — Detail\n" {
		t.Fatalf("silent stdout = %q", out1.String())
	}
	logBytes, err := os.ReadFile(filepath.Join(fac1, "state", "notifications.log"))
	if err != nil || !strings.Contains(string(logBytes), "\tQuiet\tDetail\n") {
		t.Fatalf("silent notifications.log = %q, %v", string(logBytes), err)
	}
	if ch := readSpoolSingle(t, fac1)["attrs"].(map[string]any)["notify.channel"]; ch != "bell" {
		t.Fatalf("silent channel = %v, want bell", ch)
	}

	// 2. FACTORY_NOTIFY_SILENT=1 only in factory.env does NOT silence delivery.
	unsetEnv(t, "FACTORY_NOTIFY_SILENT")
	fac2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(fac2, "factory.env"), []byte("FACTORY_NOTIFY_SILENT=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hf2 := &herdrtest.Fake{}
	df2 := &fakeDesktop{}
	var out2 bytes.Buffer
	if err := Send(Options{
		Factory: fac2, Title: "Loud", Body: "Detail",
		Stdout: &out2, Herdr: hf2, Desktop: df2,
	}); err != nil {
		t.Fatal(err)
	}
	if len(hf2.Calls()) != 1 {
		t.Fatalf("FACTORY_NOTIFY_SILENT in factory.env must not silence Herdr, got calls=%+v", hf2.Calls())
	}
	if ch := readSpoolSingle(t, fac2)["attrs"].(map[string]any)["notify.channel"]; ch != "herdr" {
		t.Fatalf("channel = %v, want herdr", ch)
	}
}
