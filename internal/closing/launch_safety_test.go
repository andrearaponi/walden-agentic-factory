package closing

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// The steps of a close around state/closed: it makes its temporary file, takes
// away the own file of each start and renames. A close that cannot close
// changes nothing.
func TestLaunchSafetyCloseSteps(t *testing.T) {
	const mark = "closed: now\n"

	newState := func(t *testing.T) string {
		t.Helper()
		state := filepath.Join(t.TempDir(), "state")
		if err := os.Mkdir(state, 0o755); err != nil {
			t.Fatal(err)
		}
		writeTestFile(t, filepath.Join(state, round.StartFilePrefix+"11-a"), "one")
		writeTestFile(t, filepath.Join(state, round.StartFilePrefix+"12-b"), "two")
		writeTestFile(t, filepath.Join(state, "serve.pid"), "7\n")
		return state
	}
	// files gives the names in state/, with every temporary file of a close
	// under one name.
	files := func(t *testing.T, state string) []string {
		t.Helper()
		entries, err := os.ReadDir(state)
		if err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, entry := range entries {
			name := entry.Name()
			if strings.HasPrefix(name, round.ClosedTempPrefix) {
				name = "temp"
			}
			names = append(names, name)
		}
		slices.Sort(names)
		return names
	}
	untouched := []string{".start-11-a", ".start-12-b", "serve.pid"}
	want := func(t *testing.T, state string, names ...string) {
		t.Helper()
		if got := files(t, state); !slices.Equal(got, names) {
			t.Fatalf("state/ holds %q, want %q", got, names)
		}
	}

	t.Run("a close takes the files of the starts and writes its mark", func(t *testing.T) {
		state := newState(t)
		var points []round.StartPoint
		if err := MarkClosed(state, mark, func(p round.StartPoint) { points = append(points, p) }); err != nil {
			t.Fatal(err)
		}
		if order := []round.StartPoint{round.PointCloseTemp, round.PointCloseFiles, round.PointCloseWritten}; !slices.Equal(points, order) {
			t.Fatalf("points %q, want %q", points, order)
		}
		want(t, state, "closed", "serve.pid")
		if got := readTestFile(t, filepath.Join(state, "closed")); got != mark {
			t.Fatalf("state/closed = %q", got)
		}
		info, err := os.Stat(filepath.Join(state, "closed"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o644 {
			t.Fatalf("state/closed has mode %o", info.Mode().Perm())
		}
	})

	t.Run("a folder at state/closed", func(t *testing.T) {
		state := newState(t)
		if err := os.Mkdir(filepath.Join(state, "closed"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := MarkClosed(state, mark, nil); err == nil {
			t.Fatal("close wrote a mark over a folder")
		}
		want(t, state, ".start-11-a", ".start-12-b", "closed", "serve.pid")
	})

	t.Run("a state folder that cannot be written", func(t *testing.T) {
		// Root writes in a folder of any mode, so a file in the place of the
		// folder stands for it there.
		if os.Geteuid() == 0 {
			state := filepath.Join(t.TempDir(), "state")
			writeTestFile(t, state, "")
			if err := MarkClosed(state, mark, nil); err == nil {
				t.Fatal("close wrote in a file")
			}
			return
		}
		state := newState(t)
		if err := os.Chmod(state, 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(state, 0o755) })
		if err := MarkClosed(state, mark, nil); err == nil {
			t.Fatal("close wrote in a folder that cannot be written")
		}
		want(t, state, untouched...)
	})

	t.Run("a listing that fails is not an empty one", func(t *testing.T) {
		state := newState(t)
		failing := func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission }
		if err := markClosed(state, mark, nil, failing); err == nil {
			t.Fatal("close went on after a listing that failed")
		}
		want(t, state, untouched...)
	})

	t.Run("a file of a start that cannot be removed", func(t *testing.T) {
		state := newState(t)
		writeTestFile(t, filepath.Join(state, round.StartFilePrefix+"13-c", "kept"), "")
		if err := MarkClosed(state, mark, nil); err == nil {
			t.Fatal("close went on although the file of a start stayed")
		}
		if got := files(t, state); slices.Contains(got, "closed") || slices.Contains(got, "temp") {
			t.Fatalf("state/ holds %q", got)
		}
	})

	t.Run("a file that is gone between the listing and its removal", func(t *testing.T) {
		state := newState(t)
		gone := func(dir string) ([]os.DirEntry, error) {
			entries, err := os.ReadDir(dir)
			if err == nil {
				err = os.Remove(filepath.Join(dir, round.StartFilePrefix+"11-a"))
			}
			return entries, err
		}
		if err := markClosed(state, mark, nil, gone); err != nil {
			t.Fatal(err)
		}
		want(t, state, "closed", "serve.pid")
	})

	// A start that is admitted takes the temporary file away.
	takeTemp := func(t *testing.T, state string) {
		t.Helper()
		temps, err := filepath.Glob(filepath.Join(state, round.ClosedTempPrefix+"*"))
		if err != nil || len(temps) != 1 {
			t.Fatalf("temporary files %q, %v", temps, err)
		}
		if err := os.Remove(temps[0]); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("a close whose temporary file is taken begins again", func(t *testing.T) {
		state := newState(t)
		made := 0
		err := MarkClosed(state, mark, func(p round.StartPoint) {
			if p != round.PointCloseTemp {
				return
			}
			if made++; made == 1 {
				takeTemp(t, state)
				// The start that was admitted has made its file.
				writeTestFile(t, filepath.Join(state, round.StartFilePrefix+"14-d"), "")
			}
		})
		if err != nil {
			t.Fatal(err)
		}
		if made != 2 {
			t.Fatalf("close made %d temporary files, want 2", made)
		}
		want(t, state, "closed", "serve.pid")
	})

	t.Run("a close gives up after 100 rounds", func(t *testing.T) {
		state := newState(t)
		made := 0
		err := MarkClosed(state, mark, func(p round.StartPoint) {
			if p == round.PointCloseTemp {
				made++
				takeTemp(t, state)
			}
		})
		if err == nil || made != 100 {
			t.Fatalf("after %d rounds: %v", made, err)
		}
		want(t, state, "serve.pid")
	})

	for _, stop := range []struct {
		point round.StartPoint
		left  []string
	}{
		{round.PointCloseTemp, []string{".start-11-a", ".start-12-b", "serve.pid", "temp"}},
		{round.PointCloseFiles, []string{"serve.pid", "temp"}},
		{round.PointCloseWritten, []string{"closed", "serve.pid"}},
	} {
		t.Run("a close stopped at "+string(stop.point), func(t *testing.T) {
			state := newState(t)
			done := make(chan struct{})
			stopped := false
			go func() {
				defer close(done)
				_ = MarkClosed(state, mark, func(p round.StartPoint) {
					if p == stop.point {
						stopped = true
						runtime.Goexit()
					}
				})
			}()
			<-done
			if !stopped {
				t.Fatalf("the close did not come to %q", stop.point)
			}
			// A temporary file name begins with a dot, so it sorts first.
			names := files(t, state)
			slices.Sort(stop.left)
			if !slices.Equal(names, stop.left) {
				t.Fatalf("state/ holds %q, want %q", names, stop.left)
			}
		})
	}

	t.Run("each close writes its mark anew", func(t *testing.T) {
		f := newTestFixture(t, "steps")
		var mark string
		var infos []os.FileInfo
		for range 2 {
			var stdout, stderr bytes.Buffer
			result, err := Run(context.Background(), f.dir, f.defaultOpts(&stdout, &stderr))
			if err != nil {
				t.Fatalf("%v\n%s", err, stderr.String())
			}
			mark = "closed: 2026-12-09 12:34\nproduct: " + result.Product + "\nkept: " + result.KeptDir + "\n"
			path := filepath.Join(f.dir, "state", "closed")
			if got := readTestFile(t, path); got != mark {
				t.Fatalf("state/closed = %q, want %q", got, mark)
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			infos = append(infos, info)
			if left, err := filepath.Glob(filepath.Join(f.dir, "state", round.StartFilePrefix+"*")); err != nil || len(left) != 0 {
				t.Fatalf("close left the files of starts %q, %v", left, err)
			}
			// A start file that is there at the next close is taken too.
			writeTestFile(t, filepath.Join(f.dir, "state", round.StartFilePrefix+"15-e"), "")
		}
		if os.SameFile(infos[0], infos[1]) {
			t.Fatal("the second close did not write state/closed anew")
		}
	})
}
