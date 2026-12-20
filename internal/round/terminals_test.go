package round

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func terminalFolder(t *testing.T) *Folder {
	t.Helper()
	f, err := Open(makeFolder(t, "wf-spec\tspec\tpi\n"))
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestCoreRegisterPersistence(t *testing.T) {
	f := terminalFolder(t)
	path := filepath.Join(f.Dir, "state", "terminals.json")
	for _, file := range []string{"state/id", "board/events.jsonl"} {
		if err := os.WriteFile(filepath.Join(f.Dir, file), []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := f.Terminals(); err != nil || got != nil {
		t.Fatalf("absent register: %v %v", got, err)
	}
	lock, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	r, err := lock.Load("core-a")
	if err != nil {
		t.Fatal(err)
	}
	l, err := r.Reserve("wf-spec", "spec", "pi", "/tools/pi")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.RoundID) != 32 || len(l.ID) != 32 || r.RoundID == l.ID {
		t.Fatal("expected distinct 16-byte identities")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("register written before Save")
	}
	save := func() {
		t.Helper()
		if err := lock.Save(r); err != nil {
			t.Fatal(err)
		}
		got, err := f.Terminals()
		if err != nil || !reflect.DeepEqual(got, r) {
			t.Fatalf("reload: %+v %v, want %+v", got, err, r)
		}
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0600 {
			t.Fatalf("register mode: %v %v", st, err)
		}
	}
	save()
	if _, err := lock.Load("core-b"); err == nil {
		t.Fatal("wrong Core accepted")
	}
	if _, err := r.Reserve("wf-spec", "spec", "pi", "/tools/pi"); err == nil {
		t.Fatal("second reservation")
	}
	if err := r.Retire("wf-spec", 0); err == nil {
		t.Fatal("unconfirmed reservation retired")
	}
	l.Address, l.PID, l.CreatedMS, l.VerifiedMS, l.Phase = "t1", 18, 50, 55, Bound
	r.Members["wf-spec"] = l
	save()
	if _, ok := r.Worker("t1", l.ID); ok {
		t.Fatal("bound launch gained a worker identity")
	}
	l.Phase = Ready
	r.Members["wf-spec"] = l
	save()
	if name, ok := r.Worker("t1", l.ID); !ok || name != "wf-spec" {
		t.Fatal("registered worker missing")
	}
	if _, ok := r.Worker("t1", "another"); ok {
		t.Fatal("unrelated marker accepted")
	}
	if _, ok := r.Worker("t2", l.ID); ok {
		t.Fatal("wrong address accepted")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	second, err := r.Reserve("wf-rev", "reviewer", "claude", "/tools/claude")
	if err != nil || second.ID == l.ID {
		t.Fatalf("second launch: %v", err)
	}
	fault := errors.New("injected failure")
	for _, at := range []string{"file sync", "rename", "directory sync"} {
		var calls []string
		err = lock.publish(r, func(file *os.File) error {
			info, err := file.Stat()
			if err != nil {
				return err
			}
			step := "file sync"
			if info.IsDir() {
				step = "directory sync"
			}
			calls = append(calls, step)
			if step == at {
				return fault
			}
			return file.Sync()
		}, func(src, dst string) error {
			calls = append(calls, "rename")
			if filepath.Dir(src) != filepath.Dir(dst) || dst != filepath.Join(f.RealDir, "state", "terminals.json") {
				t.Fatal("not a same-directory rename")
			}
			if at == "rename" {
				return fault
			}
			return os.Rename(src, dst)
		})
		if !errors.Is(err, fault) {
			t.Fatalf("%s failure: %v", at, err)
		}
		got, err := f.Terminals()
		if err != nil || got.Members["wf-spec"] != l {
			t.Fatalf("%s lost prior worker: %v", at, err)
		}
		if at == "directory sync" {
			if !reflect.DeepEqual(got, r) || strings.Join(calls, ",") != "file sync,rename,directory sync" {
				t.Fatalf("post-rename failure: %v %+v", calls, got)
			}
		} else if data, err := os.ReadFile(path); err != nil || string(data) != string(raw) {
			t.Fatalf("%s replaced old state", at)
		}
		if tmp, _ := filepath.Glob(filepath.Join(f.Dir, "state", ".terminals-*")); len(tmp) != 0 {
			t.Fatalf("leaked %v", tmp)
		}
	}
	if err := r.Retire("wf-spec", 0); err != nil {
		t.Fatal(err)
	}
	save()
	if _, ok := r.Worker("t1", l.ID); ok || len(r.Past) != 1 || r.Past[0].FinishedMS != 55 || r.Past[0].LaunchID != l.ID {
		t.Fatal("wrong retirement or historical authority")
	}
	for _, file := range []string{"state/id", "board/events.jsonl"} {
		if got, err := os.ReadFile(filepath.Join(f.Dir, file)); err != nil || string(got) != file {
			t.Fatalf("%s changed", file)
		}
	}
	copyDir := terminalFolder(t)
	if err := os.WriteFile(filepath.Join(copyDir.Dir, "state", "terminals.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := copyDir.Terminals(); err == nil {
		t.Fatal("copied register accepted")
	}

	// Start with independent on-disk data, not a serialization of Register.
	member := `{"launch":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","role":"spec","kind":"pi","program":"/tools/pi","phase":"bound","address":"t1","pid":17,"created_ms":1,"verified_ms":2}`
	doc := fmt.Sprintf(`{"version":1,"root":%q,"round_id":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","core_id":"core-a","members":{"one":%s},"past":[]}`, f.RealDir, member)
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(doc)
	if _, err := f.Terminals(); err != nil {
		t.Fatal(err)
	}
	extra := func(m string) string { return strings.Replace(doc, member, member+`,"two":`+m, 1) }
	for _, bad := range []string{
		"", doc[:len(doc)-1], doc + " {}", strings.Replace(doc, `"version":1`, `"version":2`, 1),
		strings.Replace(doc, `"core_id"`, `"extra":1,"core_id"`, 1), strings.Replace(doc, `"core_id"`, `"core_id":"other","core_id"`, 1),
		strings.Replace(doc, `"one":`, `"one":`+member+`,"one":`, 1),
		strings.Replace(doc, `"pid":17`, `"PID":18,"pid":17`, 1),
		strings.Replace(doc, `"pid":17,`, "", 1), strings.Replace(doc, `"pid":17`, `"pid":null`, 1),
		strings.Replace(doc, "bound", "reserved", 1), strings.Replace(doc, "bound", "other", 1),
		strings.Replace(doc, "t1", "host/t1", 1), extra(strings.ReplaceAll(member, strings.Repeat("a", 32), strings.Repeat("c", 32))),
		extra(strings.Replace(member, "t1", "t2", 1)),
	} {
		write(bad)
		if reg, err := f.Terminals(); err == nil || reg != nil {
			t.Fatalf("malformed state accepted: %s", bad)
		}
		if err := lock.Save(r); err == nil {
			t.Fatal("invalid state silently overwritten")
		}
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Terminals(); err == nil {
		t.Fatal("unreadable register treated as absent")
	}
}

func TestCoreRoundMutationLock(t *testing.T) {
	if dir := os.Getenv("TEST_REGISTER_CHILD"); dir != "" {
		f, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		lock, err := f.LockLaunches()
		if os.Getenv("TEST_REGISTER_BUSY") == "true" {
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				t.Fatalf("wanted nonblocking contention: %v", err)
			}
			if got, err := f.Terminals(); err != nil || got == nil || got.CoreID != "core" {
				t.Fatal("read blocked by writer")
			}
		} else {
			if err != nil {
				t.Fatal(err)
			}
			lock.Close()
		}
		return
	}
	f := terminalFolder(t)
	attempt := func(busy bool) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second) // clock-bound
		defer cancel()
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestCoreRoundMutationLock$")
		cmd.Env = append(os.Environ(), "TEST_REGISTER_CHILD="+f.Dir, fmt.Sprintf("TEST_REGISTER_BUSY=%t", busy))
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("child: %v %s", err, out)
		}
	}
	lock, err := f.LockLaunches()
	if err != nil {
		t.Fatal(err)
	}
	r, err := lock.Load("core")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"spec", "reviewer"} {
		if _, err := r.Reserve(name, name, "pi", "/tools/pi"); err != nil {
			t.Fatal(err)
		}
		if err := lock.Save(r); err != nil {
			t.Fatal(err)
		}
		attempt(true)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
	if err := lock.Save(r); err == nil {
		t.Fatal("unlocked write")
	}
	attempt(false)
}
