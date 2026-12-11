package notify

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

type desktopCall struct {
	Method string
	Title  string
	Body   string
}

type fakeDesktop struct {
	mu          sync.Mutex
	calls       []desktopCall
	osaErr      error
	osaHang     bool
	osaEntered  chan struct{}
	sendErr     error
	sendHang    bool
	sendEntered chan struct{}
}

func (f *fakeDesktop) OSAScript(ctx context.Context, title, body string) error {
	f.mu.Lock()
	f.calls = append(f.calls, desktopCall{Method: "osascript", Title: title, Body: body})
	hang := f.osaHang
	err := f.osaErr
	entered := f.osaEntered
	f.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (f *fakeDesktop) NotifySend(ctx context.Context, title, body string) error {
	f.mu.Lock()
	f.calls = append(f.calls, desktopCall{Method: "notify-send", Title: title, Body: body})
	hang := f.sendHang
	err := f.sendErr
	entered := f.sendEntered
	f.mu.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if hang {
		<-ctx.Done()
		return ctx.Err()
	}
	return err
}

func (f *fakeDesktop) Calls() []desktopCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]desktopCall(nil), f.calls...)
}

func installFakeBin(t *testing.T, dir, name, body string) string {
	t.Helper()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(dir, name+".record")
	script := "#!" + sh + "\n" +
		"printf '[%s]' \"$@\" >> '" + record + "'\n" +
		"printf '\\n' >> '" + record + "'\n" +
		body + "\n"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return record
}

func TestNotify_R5_AC2_OSDesktopContract(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	binDir := t.TempDir()
	osaRec := installFakeBin(t, binDir, "osascript", "echo 'noisy osa stdout'; echo 'noisy osa stderr' >&2")
	sendRec := installFakeBin(t, binDir, "notify-send", "echo 'noisy send stdout'; echo 'noisy send stderr' >&2")
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+filepath.Dir(sh))

	ctx := context.Background()
	title := `-alert "quoted" 'single'`
	body := `-body "line" 'two'`

	if err := (OSDesktop{}).OSAScript(ctx, title, body); err != nil {
		t.Fatalf("OSAScript: %v", err)
	}
	gotOSA, err := os.ReadFile(osaRec)
	if err != nil {
		t.Fatal(err)
	}
	wantOSA := "[-e][on run argv]" +
		"[-e][display notification (item 2 of argv) with title (item 1 of argv)]" +
		"[-e][end run]" +
		"[--][" + title + "][" + body + "]\n"
	if string(gotOSA) != wantOSA {
		t.Fatalf("osascript argv:\n%s\nwant:\n%s", string(gotOSA), wantOSA)
	}

	if err := (OSDesktop{}).NotifySend(ctx, title, body); err != nil {
		t.Fatalf("NotifySend: %v", err)
	}
	gotSend, err := os.ReadFile(sendRec)
	if err != nil {
		t.Fatal(err)
	}
	wantSend := "[--][" + title + "][" + body + "]\n"
	if string(gotSend) != wantSend {
		t.Fatalf("notify-send argv:\n%s\nwant:\n%s", string(gotSend), wantSend)
	}

	// Failing exit code propagates error.
	installFakeBin(t, binDir, "osascript", "exit 1")
	installFakeBin(t, binDir, "notify-send", "exit 1")
	if err := (OSDesktop{}).OSAScript(ctx, "t", "b"); err == nil {
		t.Errorf("OSAScript with exit 1 returned nil")
	}
	if err := (OSDesktop{}).NotifySend(ctx, "t", "b"); err == nil {
		t.Errorf("NotifySend with exit 1 returned nil")
	}
}
