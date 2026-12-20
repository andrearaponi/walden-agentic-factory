package eventlog

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

func TestSlimBoardRevision(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	at := time.Date(2026, 12, 9, 11, 0, 0, 0, time.UTC)
	dir := factory(t)
	name := path(dir)
	p := Poller{Dir: dir}
	defer p.Close()
	var handle *os.File
	closed := func() {
		t.Helper()
		if handle != nil {
			if _, err := handle.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("previous log still open: %v", err)
			}
		}
	}
	var afterOpen func()
	opens := 0
	observe := func(s string) (*os.File, error) {
		closed()
		opens++
		f, err := os.Open(s)
		handle = f
		if afterOpen != nil {
			afterOpen()
			afterOpen = nil
		}
		return f, err
	}
	check := func(force, changed bool, n int, holder string) {
		t.Helper()
		before := opens
		snap, reloaded, err := p.poll(force, observe)
		must(err)
		if reloaded != changed || !changed && opens != before || len(snap.Events) != n || snap.State.LastSeq != int64(n) {
			t.Fatalf("changed=%v opens=%d->%d snapshot=%+v", reloaded, before, opens, snap)
		}
		if n > 0 {
			_, err := handle.Stat()
			must(err)
		}
		if holder != "" && (snap.State.RoundSteps["test"].Step.Holder != holder || !strings.Contains(string(snap.Events[n-1].Data), holder)) {
			t.Fatalf("want assignment to %s: %+v", holder, snap)
		}
	}
	fault := func() {
		t.Helper()
		snap, _, err := p.poll(false, observe)
		if err == nil || snap != nil {
			t.Fatalf("fault returned %v, %v", snap, err)
		}
		closed()
	}
	check(false, true, 0, "")
	check(false, false, 0, "")
	l := open(t, dir, clockAt(at))
	appended(t, l, caller("item.assigned", "", `{"to":"wf-blue","step":"test"}`))
	blue := logBytes(t, dir)
	gold := strings.Replace(blue, "wf-blue", "wf-gold", 1)
	check(false, true, 2, "wf-blue")
	check(false, false, 2, "wf-blue")
	write(t, name, blue+"cut")
	check(false, true, 2, "wf-blue")
	write(t, name, blue[:len(blue)-1])
	check(false, true, 1, "")
	f, err := os.OpenFile(name, os.O_APPEND|os.O_WRONLY, 0)
	must(err)
	_, err = f.WriteString("\n")
	must(err)
	must(f.Close())
	check(false, true, 2, "wf-blue")
	must(os.Truncate(name, 0))
	check(false, true, 0, "")
	must(os.Remove(name))
	check(false, true, 0, "")
	closed()
	put := func(file, data string) { write(t, file, data); must(os.Chtimes(file, at, at)) }
	stat := func() os.FileInfo { info, err := os.Stat(name); must(err); return info }
	put(name, blue)
	check(false, true, 2, "wf-blue")
	replace := func(unlink bool, data string) {
		old := stat()
		if unlink {
			must(os.Remove(name))
			info, err := handle.Stat()
			must(err)
			if !os.SameFile(old, info) {
				t.Fatal("unlinked file not pinned")
			}
			put(name, data)
		} else {
			put(name+".new", data)
			must(os.Rename(name+".new", name))
		}
		now := stat()
		if old.Size() != now.Size() || !old.ModTime().Equal(now.ModTime()) || os.SameFile(old, now) {
			t.Fatal("not a same-stamp replacement")
		}
		rows := lines(t, dir)
		if len(rows) != 2 || decode(t, rows[1]).Seq != 2 || strings.Contains(rows[1], "wf-gold") != (data == gold) {
			t.Fatal(rows)
		}
	}
	replace(false, gold)
	check(false, true, 2, "wf-gold")
	check(false, false, 2, "wf-gold")
	replace(true, blue)
	check(false, true, 2, "wf-blue")
	check(false, false, 2, "wf-blue")
	afterOpen = func() { replace(false, gold) }
	check(true, true, 2, "wf-blue")
	check(false, true, 2, "wf-gold")
	put(name, "bad\n")
	fault()
	put(name, blue)
	check(false, true, 2, "wf-blue")
	must(os.Remove(name))
	must(os.Mkdir(name, 0700))
	fault()
	must(os.Remove(name))
	put(name, gold)
	check(false, true, 2, "wf-gold")
	must(os.Remove(name))
	must(os.Symlink(name, name))
	fault()
	must(os.Remove(name))
	put(name, blue)
	check(false, true, 2, "wf-blue")
	p.Close()
	closed()
	p.Close()
	check(false, true, 2, "wf-blue")
}
