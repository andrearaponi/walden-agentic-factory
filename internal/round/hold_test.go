package round

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestProgressHold reads the files of a lock. No number of it is asked about.
func TestProgressHold(t *testing.T) {
	whole := map[string]string{
		"owner": "4242 2026-12-24T10:00:00Z /work/app make test\n",
		"root":  "/work/factory\n",
		"head":  "/work/app\n" + "0123456789\n",
		"group": "4243\n",
	}
	since := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	full := Hold{Root: "/work/factory", Worktree: "/work/app", PID: 4242, Group: 4243, Since: since}

	// read makes the lock with the files and the changes: an empty value leaves
	// the file out, and "<dir>" puts a folder in its place, which cannot be read.
	read := func(t *testing.T, changes map[string]string) Hold {
		t.Helper()
		locks := t.TempDir()
		dir := filepath.Join(locks, "heavy.lock")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		files := map[string]string{}
		for name, content := range whole {
			files[name] = content
		}
		for name, content := range changes {
			files[name] = content
		}
		for name, content := range files {
			var err error
			switch content {
			case "":
			case "<dir>":
				err = os.Mkdir(filepath.Join(dir, name), 0o755)
			default:
				err = os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		hold, ok := ReadHold(locks, "heavy")
		if !ok {
			t.Fatal("the lock is not read")
		}
		return hold
	}

	if got := read(t, nil); got != full {
		t.Errorf("whole lock: %+v", got)
	}

	without := func(edit func(*Hold)) Hold {
		h := full
		edit(&h)
		return h
	}
	noRoot := without(func(h *Hold) { h.Root = "" })
	noHead := without(func(h *Hold) { h.Worktree = "" })
	noGroup := without(func(h *Hold) { h.Group = 0 })
	noOwner := without(func(h *Hold) { h.PID, h.Since = 0, time.Time{} })
	for _, content := range []string{"", "<dir>"} {
		for file, want := range map[string]Hold{"root": noRoot, "head": noHead, "group": noGroup, "owner": noOwner} {
			if got := read(t, map[string]string{file: content}); got != want {
				t.Errorf("%s %q: %+v, want %+v", file, content, got, want)
			}
		}
	}
	noTime := without(func(h *Hold) { h.Since = time.Time{} })
	for _, at := range []string{"yesterday", "2026-12-24"} {
		if got := read(t, map[string]string{"owner": "4242 " + at + " /work/app make\n"}); got != noTime {
			t.Errorf("time %q: %+v", at, got)
		}
	}
	if got := read(t, map[string]string{"owner": "4242 2026-12-24T10:00:00 /work/app make\n"}); got != full {
		t.Errorf("a time without its zone letter is UTC: %+v", got)
	}

	noPID := without(func(h *Hold) { h.PID = 0 })
	for _, pid := range []string{"0", "-1", "+7", "2147483648", "123456789012345678901234567890", "1e3", "x"} {
		if got := read(t, map[string]string{"owner": pid + " 2026-12-24T10:00:00Z /work/app make\n"}); got != noPID {
			t.Errorf("PID %s: %+v", pid, got)
		}
	}
	for _, group := range []string{"0", "1", "-1", "2147483648", "x"} {
		if got := read(t, map[string]string{"group": group + "\n"}); got != noGroup {
			t.Errorf("group %s: %+v", group, got)
		}
	}
	largest := read(t, map[string]string{"owner": "2147483647 2026-12-24T10:00:00Z /w make\n", "group": "2147483647\n"})
	if largest.PID != 2147483647 || largest.Group != 2147483647 {
		t.Errorf("the largest numbers: %+v", largest)
	}
	smallest := read(t, map[string]string{"owner": "1 2026-12-24T10:00:00Z /w make\n", "group": "2\n"})
	if smallest.PID != 1 || smallest.Group != 2 {
		t.Errorf("the smallest numbers: %+v", smallest)
	}

	if _, ok := ReadHold(t.TempDir(), "heavy"); ok {
		t.Error("a lock that is not there is read")
	}
}
