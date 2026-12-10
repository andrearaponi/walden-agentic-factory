package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/clocktest"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/status"
	"github.com/andrearaponi/walden-agentic-factory/internal/web"
)

type lineNotifyWriter struct {
	mu    sync.Mutex
	buf   bytes.Buffer
	ready chan string
	sent  bool
}

func newLineNotifyWriter() *lineNotifyWriter {
	return &lineNotifyWriter{ready: make(chan string, 1)}
}

func (w *lineNotifyWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(p)
	if !w.sent {
		if idx := bytes.IndexByte(w.buf.Bytes(), '\n'); idx >= 0 {
			w.sent = true
			w.ready <- string(w.buf.Bytes()[:idx])
		}
	}
	return n, err
}

func (w *lineNotifyWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

var viewURLRe = regexp.MustCompile(`view: (http://127\.0\.0\.1:\d+/)`)

func startViewCLI(t *testing.T, env Env) (line, baseURL string, stop func() (int, string)) {
	t.Helper()
	out := newLineNotifyWriter()
	var errBuf bytes.Buffer
	sigCh := make(chan os.Signal, 1)
	env.Stdout = out
	env.Stderr = &errBuf
	env.Signals = sigCh
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}

	done := make(chan int, 1)
	go func() {
		done <- Main(env)
	}()

	select {
	case line = <-out.ready:
	case code := <-done:
		t.Fatalf("view exited early with code %d, stderr=%q, stdout=%q", code, errBuf.String(), out.String())
	case <-time.After(5 * time.Second): // clock-bound
		sigCh <- syscall.SIGTERM
		t.Fatal("view did not print listen line")
	}

	m := viewURLRe.FindStringSubmatch(line)
	if len(m) != 2 {
		sigCh <- syscall.SIGTERM
		<-done
		t.Fatalf("unexpected listen line: %q", line)
	}
	baseURL = m[1]

	stopped := false
	stop = func() (int, string) {
		if stopped {
			return 0, errBuf.String()
		}
		stopped = true
		sigCh <- syscall.SIGTERM
		select {
		case code := <-done:
			return code, errBuf.String()
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("view did not exit after SIGTERM")
			return -1, ""
		}
	}
	t.Cleanup(func() { stop() })
	return line, baseURL, stop
}

func TestView_R8_AC1_DedupeAndListen(t *testing.T) {
	f1 := makeStatusFactory(t, "round-1", "t-orch\torchestrator\n")
	f2 := makeStatusFactory(t, "round-2", "t-orch\torchestrator\n")
	linkToF1 := filepath.Join(t.TempDir(), "link-f1")
	if err := os.Symlink(f1, linkToF1); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HERDR_ENV", "")

	line, baseURL, stop := startViewCLI(t, Env{
		Args: []string{"view", "--port", "0", f2, linkToF1},
		Exe:  filepath.Join(f1, "bin", "factory"),
	})
	wantSuffix := "(2 factory folder(s), read again every 20 s; Ctrl-C stops it)"
	if !strings.Contains(line, wantSuffix) {
		t.Fatalf("listen line = %q, want %q", line, wantSuffix)
	}

	resp, err := http.Get(baseURL + "status.json")
	if err != nil {
		t.Fatalf("GET /status.json: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var entries []web.Entry
	if err := json.Unmarshal(body, &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || entries[0].Folder != f1 || entries[1].Folder != f2 {
		t.Fatalf("entries = %+v, want [%s, %s]", entries, f1, f2)
	}

	code, stderr := stop()
	if code != 0 || stderr != "" {
		t.Fatalf("stop: code=%d stderr=%q", code, stderr)
	}

	// Verify --factory with a relative path prepends first and normalizes via filepath.Abs.
	parent := t.TempDir()
	relTarget := filepath.Join(parent, "rel-factory")
	for _, sub := range []string{"board", "state"} {
		if err := os.MkdirAll(filepath.Join(relTarget, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	locks := filepath.Join(t.TempDir(), "locks")
	_ = os.MkdirAll(locks, 0o755)
	_ = os.WriteFile(filepath.Join(relTarget, "team.tsv"), []byte("t-orch\torchestrator\n"), 0o644)
	_ = os.WriteFile(filepath.Join(relTarget, "factory.env"), []byte("ROUND=\"rel-round\"\nLOCK_DIR=\""+locks+"\"\n"), 0o644)

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(origWD) })
	if err := os.Chdir(parent); err != nil {
		t.Fatal(err)
	}

	_, relURL, stopRel := startViewCLI(t, Env{
		Args: []string{"view", "--port", "0", "--factory", "rel-factory", f2},
		Exe:  filepath.Join(t.TempDir(), "factory"), // outside any factory bin/
	})
	respRel, err := http.Get(relURL + "status.json")
	if err != nil {
		t.Fatalf("GET /status.json (--factory relative): %v", err)
	}
	relBody, _ := io.ReadAll(respRel.Body)
	respRel.Body.Close()
	stopRel()

	var relEntries []web.Entry
	if err := json.Unmarshal(relBody, &relEntries); err != nil {
		t.Fatal(err)
	}
	realRel, err := filepath.EvalSymlinks(relTarget)
	if err != nil {
		t.Fatal(err)
	}
	if len(relEntries) != 2 || relEntries[0].Folder != realRel || relEntries[1].Folder != f2 {
		t.Fatalf("--factory relative entries = %+v, want [%s, %s]", relEntries, realRel, f2)
	}
}

func TestView_R8_AC2_InvalidArguments(t *testing.T) {
	f1 := makeStatusFactory(t, "r1", "t-orch\torchestrator\n")
	outsideExe := filepath.Join(t.TempDir(), "factory")

	cases := []struct {
		name string
		exe  string
		args []string
	}{
		{"outside factory no args", outsideExe, []string{"view", "--port", "0"}},
		{"non-numeric port", filepath.Join(f1, "bin", "factory"), []string{"view", "--port", "eighty"}},
		{"port too high", filepath.Join(f1, "bin", "factory"), []string{"view", "--port", "70000"}},
		{"every zero", filepath.Join(f1, "bin", "factory"), []string{"view", "--every", "0"}},
		{"unknown flag", filepath.Join(f1, "bin", "factory"), []string{"view", "--listen", "0.0.0.0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runCLI(t, Env{Args: tc.args, Exe: tc.exe})
			if code != 2 || stdout != "" || stderr == "" {
				t.Fatalf("code=%d stdout=%q stderr=%q, want exit 2 with stderr", code, stdout, stderr)
			}
		})
	}
}

func TestView_R8_AC3_EveryClamp(t *testing.T) {
	f1 := makeStatusFactory(t, "clamp", "t-orch\torchestrator\n")
	t.Setenv("HERDR_ENV", "")

	for _, tc := range []struct {
		arg, want string
	}{
		{"1", "2"},
		{"7", "7"},
	} {
		line, baseURL, stop := startViewCLI(t, Env{
			Args: []string{"view", "--port", "0", "--every", tc.arg},
			Exe:  filepath.Join(f1, "bin", "factory"),
		})
		if !strings.Contains(line, "read again every "+tc.want+" s") {
			t.Errorf("--every %s: line = %q", tc.arg, line)
		}
		resp, err := http.Get(baseURL)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if !strings.Contains(string(body), `data-every="`+tc.want+`"`) {
			t.Errorf("--every %s: HTML missing data-every=%q", tc.arg, tc.want)
		}
		stop()
	}
}

func TestView_R8_AC4_PortInUse(t *testing.T) {
	f1 := makeStatusFactory(t, "occupied", "t-orch\torchestrator\n")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	code, stdout, stderr := runCLI(t, Env{
		Args: []string{"view", "--port", itoaPort(port)},
		Exe:  filepath.Join(f1, "bin", "factory"),
	})
	if code != 1 || stdout != "" || !strings.Contains(stderr, itoaPort(port)) ||
		!strings.Contains(stderr, "127.0.0.1") || !strings.Contains(stderr, "--port") {
		t.Fatalf("code=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestView_R8_AC6_OpenFlag(t *testing.T) {
	f1 := makeStatusFactory(t, "open-yes", "t-orch\torchestrator\n")
	var mu sync.Mutex
	var opened []string
	_, baseURL, stop := startViewCLI(t, Env{
		Args: []string{"view", "--port", "0", "--open"},
		Exe:  filepath.Join(f1, "bin", "factory"),
		OpenURL: func(u string) error {
			mu.Lock()
			opened = append(opened, u)
			mu.Unlock()
			return nil
		},
	})
	stop()
	mu.Lock()
	defer mu.Unlock()
	if len(opened) != 1 || opened[0] != baseURL {
		t.Fatalf("opened = %v, want [%s]", opened, baseURL)
	}
}

func TestView_R8_AC9_NoOpenFlag(t *testing.T) {
	f1 := makeStatusFactory(t, "open-no", "t-orch\torchestrator\n")
	var calls atomic.Int32
	_, _, stop := startViewCLI(t, Env{
		Args: []string{"view", "--port", "0"},
		Exe:  filepath.Join(f1, "bin", "factory"),
		OpenURL: func(string) error {
			calls.Add(1)
			return nil
		},
	})
	stop()
	if got := calls.Load(); got != 0 {
		t.Fatalf("OpenURL called %d times without --open, want 0", got)
	}
}

func TestView_CLI_EnvAndDefaultReader(t *testing.T) {
	f1 := makeStatusFactory(t, "env-view", "t-orch\torchestrator\tpi\n")
	_ = os.WriteFile(filepath.Join(f1, "state", "panes.tsv"), []byte("t-orch\tw1:p1\n"), 0o644)

	t.Run("invalid FACTORY_VIEW_* and FACTORY_* refused with exit 1", func(t *testing.T) {
		for _, tc := range []struct{ key, val string }{
			{"FACTORY_VIEW_KEEP", "nope"},
			{"FACTORY_VIEW_KEEP", "-2"},
			{"FACTORY_VIEW_SECONDS", "0"},
			{"FACTORY_VIEW_SECONDS", "abc"},
			{"FACTORY_LOW_DISK_GB", "bad"},
			{"FACTORY_LOCK_STALE_MIN", "-5"},
			{"FACTORY_CHECK_SECONDS", "0"},
		} {
			t.Run(tc.key+"="+tc.val, func(t *testing.T) {
				t.Setenv(tc.key, tc.val)
				code, stdout, stderr := runCLI(t, Env{
					Args: []string{"view", "--port", "0"},
					Exe:  filepath.Join(f1, "bin", "factory"),
				})
				if code != 1 || stdout != "" || !strings.Contains(stderr, tc.key) {
					t.Fatalf("code=%d stdout=%q stderr=%q, want exit 1 naming %s", code, stdout, stderr, tc.key)
				}
			})
		}
	})

	t.Run("default Read forwards Herdr, HERDR_ENV, clock, zone, and ParseEnvLimits", func(t *testing.T) {
		t.Setenv("HERDR_ENV", "1")
		t.Setenv("FACTORY_LOW_DISK_GB", "1000000000")
		t.Setenv("FACTORY_LOCK_STALE_MIN", "0")
		t.Setenv("FACTORY_VIEW_KEEP", "0")
		clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		fake := &herdrtest.Fake{List: []herdr.Agent{{Name: "t-orch", PaneID: "w1:p1", Status: "working"}}}

		_, baseURL, stop := startViewCLI(t, Env{
			Args:  []string{"view", "--port", "0"},
			Exe:   filepath.Join(f1, "bin", "factory"),
			Herdr: fake,
			Now:   clk.Now,
			After: clk.After,
			Zone:  time.FixedZone("UTC+2", 2*3600),
		})
		resp, err := http.Get(baseURL + "status.json")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		stop()

		var entries []web.Entry
		if err := json.Unmarshal(body, &entries); err != nil {
			t.Fatal(err)
		}
		if len(entries) != 1 || entries[0].Data == nil {
			t.Fatalf("entries = %+v", entries)
		}
		d := entries[0].Data
		if !d.Herdr || len(d.Agents) != 1 || d.Agents[0].Status != "working" {
			t.Errorf("Herdr/HERDR_ENV not forwarded: herdr=%v agents=%+v", d.Herdr, d.Agents)
		}
		if d.At != "2026-12-09 12:00" {
			t.Errorf("Now/Zone not forwarded: At=%q want 2026-12-09 12:00", d.At)
		}
		if !strings.Contains(strings.Join(d.Attention, "\n"), "GB free on disk: builds fail when it fills up") {
			t.Errorf("ParseEnvLimits not forwarded: att=%v", d.Attention)
		}
	})

	t.Run("FACTORY_VIEW_KEEP=0 disables cache across consecutive requests", func(t *testing.T) {
		t.Setenv("FACTORY_VIEW_KEEP", "0")
		t.Setenv("FACTORY_VIEW_SECONDS", "")
		clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		var calls atomic.Int32
		_, baseURL, stop := startViewCLI(t, Env{
			Args:  []string{"view", "--port", "0"},
			Exe:   filepath.Join(f1, "bin", "factory"),
			Now:   clk.Now,
			After: clk.After,
			Zone:  time.UTC,
			ViewReader: func(ctx context.Context, folder string) (*status.Data, error) {
				calls.Add(1)
				return &status.Data{
					Format: 1, Factory: folder, Round: "env-view", At: "2026-12-09 10:00",
					Agents: []status.Agent{}, Items: []status.Item{},
					Waiting:   status.Waiting{Blocking: []status.Question{}, NonBlocking: []status.Question{}},
					Resources: []status.Resource{}, Events: []status.Event{}, Attention: []string{},
				}, nil
			},
		})
		for i := 0; i < 2; i++ {
			resp, err := http.Get(baseURL + "status.json")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		}
		stop()
		if got := calls.Load(); got != 2 {
			t.Fatalf("FACTORY_VIEW_KEEP=0: calls=%d, want 2", got)
		}
	})

	t.Run("FACTORY_VIEW_KEEP and FACTORY_VIEW_SECONDS wired into Server", func(t *testing.T) {
		// Use non-default FACTORY_VIEW_KEEP=12 (distinct from DefaultConfig().Keep=5s).
		t.Setenv("FACTORY_VIEW_KEEP", "12")
		t.Setenv("FACTORY_VIEW_SECONDS", "3")
		clk := clocktest.New(time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		var calls atomic.Int32
		hang := atomic.Bool{}
		hangEntered := make(chan struct{}, 1)

		_, baseURL, stop := startViewCLI(t, Env{
			Args:  []string{"view", "--port", "0"},
			Exe:   filepath.Join(f1, "bin", "factory"),
			Now:   clk.Now,
			After: clk.After,
			Zone:  time.UTC,
			ViewReader: func(ctx context.Context, folder string) (*status.Data, error) {
				calls.Add(1)
				if hang.Load() {
					hangEntered <- struct{}{}
					<-ctx.Done()
					return nil, ctx.Err()
				}
				return &status.Data{
					Format: 1, Factory: folder, Round: "env-view", At: "2026-12-09 10:00",
					Agents: []status.Agent{}, Items: []status.Item{},
					Waiting:   status.Waiting{Blocking: []status.Question{}, NonBlocking: []status.Question{}},
					Resources: []status.Resource{}, Events: []status.Event{}, Attention: []string{},
				}, nil
			},
		})

		// Request 1 reads; advance 6s (past default 5s, inside 12s) -> Request 2 must still hit cache!
		resp1, err := http.Get(baseURL + "status.json")
		if err != nil {
			t.Fatal(err)
		}
		resp1.Body.Close()
		clk.Advance(6 * time.Second) // clock-bound
		resp2, err := http.Get(baseURL + "status.json")
		if err != nil {
			t.Fatal(err)
		}
		resp2.Body.Close()
		if calls.Load() != 1 {
			t.Fatalf("FACTORY_VIEW_KEEP=12 after 6s: calls=%d want 1", calls.Load())
		}

		// Advance 7s more (total 13s, past 12s) and enable hang to prove FACTORY_VIEW_SECONDS=3 times out.
		hang.Store(true)
		clk.Advance(7 * time.Second) // clock-bound
		respCh := make(chan []byte, 1)
		go func() {
			resp, err := http.Get(baseURL + "status.json")
			if err != nil {
				return
			}
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			respCh <- b
		}()
		<-hangEntered
		clk.BlockUntil(1)
		clk.Advance(4 * time.Second) // clock-bound
		select {
		case body := <-respCh:
			if !strings.Contains(string(body), "took more than 3 seconds") {
				t.Fatalf("FACTORY_VIEW_SECONDS=3 not wired: %s", body)
			}
		case <-time.After(5 * time.Second): // clock-bound
			t.Fatal("timed-out view request did not return")
		}
		stop()
	})
}

func itoaPort(p int) string {
	var buf [16]byte
	i := len(buf)
	if p == 0 {
		return "0"
	}
	for p > 0 {
		i--
		buf[i] = byte('0' + p%10)
		p /= 10
	}
	return string(buf[i:])
}

func TestView_R8_AC5_SignalShutdown(t *testing.T) {
	dir := makeStatusFactory(t, "sig-view", "t-orch\torchestrator\tpi\n")
	bin := buildFactoryBinary(t, filepath.Join(dir, "bin", "factory"))

	cmd := exec.Command(bin, "view", "--port", "0")
	cmd.Env = append(os.Environ(), "HERDR_ENV=", "OTEL_EXPORTER_OTLP_ENDPOINT=")
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start factory view: %v", err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
	})

	lineCh := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(stdoutPipe).ReadString('\n')
		lineCh <- line
	}()
	var line string
	select {
	case line = <-lineCh:
	case <-time.After(5 * time.Second): // clock-bound
		t.Fatalf("factory view did not listen; stderr=%q", errBuf.String())
	}
	m := viewURLRe.FindStringSubmatch(line)
	if len(m) != 2 {
		t.Fatalf("unexpected listen line: %q", line)
	}
	baseURL := m[1]
	addr := strings.TrimSuffix(strings.TrimPrefix(baseURL, "http://"), "/")

	// Confirm server is live before SIGTERM.
	resp, err := http.Get(baseURL + "status.json")
	if err != nil {
		t.Fatalf("GET /status.json: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	// Send SIGTERM and verify exit 0.
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("factory view exit after SIGTERM: %v (stderr=%q)", err, errBuf.String())
	}

	// Port must be immediately free to bind again.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("port %s still occupied after SIGTERM: %v", addr, err)
	}
	ln.Close()
}
