package view

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// live is a factory folder whose appends write the views, as the commands of
// the round do.
func live(t *testing.T) *factory {
	t.Helper()
	f := newFactory(t)
	f.follow = (&Views{Dir: f.dir, Zone: time.UTC, Stderr: &f.stderr}).FollowUp
	return f
}

// disk returns the views and RETRO.md of a factory folder, by path.
func disk(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	names, err := filepath.Glob(filepath.Join(dir, "board", "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "RETRO.md")); err == nil {
		names = append(names, filepath.Join(dir, "RETRO.md"))
	}
	for _, name := range names {
		relative, err := filepath.Rel(dir, name)
		if err != nil {
			t.Fatal(err)
		}
		out[filepath.ToSlash(relative)] = read(t, name)
	}
	return out
}

// sameViews compares the files of a folder with the views that its log gives.
func sameViews(t *testing.T, dir string, z *time.Location) {
	t.Helper()
	events, _, err := (&eventlog.Log{Dir: dir}).Read()
	if err != nil {
		t.Fatal(err)
	}
	want := rendered(t, events, z)
	got := disk(t, dir)
	for path, content := range want {
		if got[path] != content {
			t.Errorf("%s is not what the log gives:\n%s\nwant:\n%s", path, got[path], content)
		}
	}
	for path := range got {
		if _, view := want[path]; !view && path != "RETRO.md" {
			t.Errorf("%s is no view of the log", path)
		}
	}
}

// The child processes of the tests: this test binary, run again.

type helperJob struct {
	Dir    string        // the factory folder
	At     []time.Time   // the clock of each append
	Events []board.Event // the events to append, with the views written after each
	Zone   bool          // print the offsets of the machine's zone instead
}

var probeTimes = []time.Time{
	time.Date(2026, 1, 15, 12, 0, 0, 0, time.UTC),
	time.Date(2026, 7, 15, 12, 0, 0, 0, time.UTC),
}

func offsets(z *time.Location) string {
	var out []string
	for _, at := range probeTimes {
		_, offset := at.In(z).Zone()
		out = append(out, strconv.Itoa(offset))
	}
	return strings.Join(out, " ")
}

func TestHelperAppend(t *testing.T) {
	raw := os.Getenv("BOARD_VIEWS_JOB")
	if raw == "" {
		return // not a child of a test
	}
	var job helperJob
	if err := json.Unmarshal([]byte(raw), &job); err != nil {
		t.Fatal(err)
	}
	if job.Zone {
		fmt.Printf("machine=%s\nlocal=%s\n", offsets(MachineZone()), offsets(time.Local))
		return
	}
	n := 0
	log, err := eventlog.Open(job.Dir, func() time.Time {
		if len(job.At) == 0 {
			return start
		}
		return job.At[n]
	}, "0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	for i, e := range job.Events {
		n = i
		if string(e.Data) == "null" { // no data, as it was before the job was written
			e.Data = nil
		}
		if _, err := log.Append(e, New(job.Dir, os.Stderr).FollowUp); err != nil {
			t.Fatal(err)
		}
	}
}

// child starts this test binary to do a job, with a TZ, or with none when it is
// empty. The deadline is only reached by a run that fails.
func child(t *testing.T, tz string, job helperJob) (*exec.Cmd, *strings.Builder) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute) // clock-bound
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestHelperAppend$")
	cmd.Env = []string{"BOARD_VIEWS_JOB=" + encode(t, job)}
	if tz != "" {
		cmd.Env = append(cmd.Env, "TZ="+tz)
	}
	out := &strings.Builder{}
	cmd.Stdout, cmd.Stderr = out, out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd, out
}

func wait(t *testing.T, cmd *exec.Cmd, out *strings.Builder) string {
	t.Helper()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	return out.String()
}

// locked runs a function while it holds the lock of the log, as a second writer
// would.
func locked(t *testing.T, dir string, f func()) {
	t.Helper()
	lock, err := os.OpenFile(filepath.Join(dir, "state", "events.lock"), os.O_WRONLY|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	f()
}

func TestBoardViews_R1_AC1_BeforeTheLockIsReleased(t *testing.T) {
	dir := newFolder(t)
	var running []func()
	done := make(chan struct{})
	finished := make(chan struct{}, 4)
	for writer := 0; writer < 4; writer++ {
		job := helperJob{Dir: dir}
		for n := 0; n < 25; n++ {
			job.Events = append(job.Events, event("wf-spec", "note", "", "", fmt.Sprintf("writer %d note %d", writer, n)))
		}
		cmd, out := child(t, "", job)
		var err error
		go func() {
			err = cmd.Wait()
			finished <- struct{}{}
		}()
		running = append(running, func() {
			if err != nil {
				t.Errorf("child: %v\n%s", err, out)
			}
		})
	}
	go func() {
		for i := 0; i < 4; i++ {
			<-finished
		}
		close(done)
	}()
	looks := 0
	for over := false; !over; {
		select {
		case <-done:
			over = true
		default:
		}
		locked(t, dir, func() {
			events, _, err := (&eventlog.Log{Dir: dir}).Read()
			if err != nil {
				t.Fatal(err)
			}
			if len(events) < 2 {
				return
			}
			looks++
			last := events[len(events)-1]
			status := read(t, filepath.Join(dir, "board", "STATUS.md"))
			if !strings.HasSuffix(status, ": note\n> "+last.Text+"\n") {
				t.Fatalf("seq %d is in the log and not at the end of STATUS.md:\n%s", last.Seq, status)
			}
		})
	}
	for _, check := range running {
		check()
	}
	if looks == 0 {
		t.Fatal("the log was never looked at")
	}
	events, _, err := (&eventlog.Log{Dir: dir}).Read()
	if err != nil || len(events) != 101 {
		t.Fatalf("%d events, %v", len(events), err)
	}
	sameViews(t, dir, MachineZone())
}

func stat(t *testing.T, name string) (uint64, time.Time) {
	t.Helper()
	info, err := os.Lstat(name)
	if err != nil {
		t.Fatal(err)
	}
	return uint64(info.Sys().(*syscall.Stat_t).Ino), info.ModTime()
}

func TestBoardViews_R1_AC2_UnchangedFilesStay(t *testing.T) {
	f := live(t)
	f.item("A", "event-log", "event-log")
	f.item("B", "factory-commands", "factory-commands")
	f.add("wf-spec", "signal", "", `{"fact":"f","source":"s"}`)
	names := []string{filepath.Join(f.dir, "board", "B-factory-commands.md"), filepath.Join(f.dir, "RETRO.md")}
	old := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	var inodes []uint64
	for _, name := range names {
		if err := os.Chtimes(name, old, old); err != nil {
			t.Fatal(err)
		}
		inode, _ := stat(t, name)
		inodes = append(inodes, inode)
	}
	f.add("wf-spec", "note", "A", "", "a note on A")
	for i, name := range names {
		if inode, modified := stat(t, name); inode != inodes[i] || !modified.Equal(old) {
			t.Errorf("%s was written again", name)
		}
	}
	if !strings.Contains(read(t, filepath.Join(f.dir, "board", "A-event-log.md")), "a note on A") {
		t.Error("the board of A was not written")
	}
}

func TestBoardViews_R1_AC3_RenameWhole(t *testing.T) {
	f := live(t)
	f.add("wf-spec", "note", "", "", "first")
	status := filepath.Join(f.dir, "board", "STATUS.md")
	whole := map[string]bool{read(t, status): true}
	stop := make(chan struct{})
	reads := make(chan map[string]bool)
	reading := make(chan struct{})
	go func() {
		seen := map[string]bool{}
		for first := true; ; first = false {
			content, err := os.ReadFile(status)
			if err != nil {
				content = []byte(err.Error())
			}
			seen[string(content)] = true
			if first {
				close(reading)
			}
			select {
			case <-stop:
				reads <- seen
				return
			default:
			}
		}
	}()
	<-reading
	for i := 0; i < 200; i++ {
		f.add("wf-spec", "note", "", "", "note "+strconv.Itoa(i))
		whole[read(t, status)] = true
	}
	close(stop)
	seen := <-reads
	if len(whole) != 201 {
		t.Fatalf("%d versions of STATUS.md", len(whole))
	}
	for content := range seen {
		if !whole[content] {
			t.Fatalf("a reader saw what no append wrote (%d bytes):\n%.300s", len(content), content)
		}
	}
	if len(seen) < 2 {
		t.Fatal("the reader saw one version only: nothing was proven")
	}
}

func TestBoardViews_R1_AC4_ReadOnly(t *testing.T) {
	f := live(t)
	retro := filepath.Join(f.dir, "RETRO.md")
	write(t, retro, "# Retrospective\n")
	if err := os.Chmod(retro, 0o640); err != nil {
		t.Fatal(err)
	}
	f.item("A", "event-log", "event-log")
	f.assign("", "test", "wf-tester")
	f.add("wf-spec", "signal", "", `{"fact":"f","source":"s"}`)
	for _, path := range []string{"board/STATUS.md", "board/A-event-log.md", "board/step@test.md"} {
		info, err := os.Lstat(filepath.Join(f.dir, path))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().String() != "-r--r--r--" {
			t.Errorf("%s: %s", path, info.Mode())
		}
		if !strings.HasPrefix(read(t, filepath.Join(f.dir, path)), "<!-- Generated by factory from board/events.jsonl. "+
			"Do not edit: run factory help <role> for the command that changes it. -->\n") {
			t.Errorf("%s does not start with the generated line", path)
		}
	}
	if info, err := os.Lstat(retro); err != nil || info.Mode().String() != "-rw-r-----" {
		t.Errorf("RETRO.md: %v %v", info.Mode(), err)
	}
	left, err := filepath.Glob(filepath.Join(f.dir, "board", ".*"))
	if err != nil || len(left) != 0 {
		t.Errorf("temporary files: %v", left)
	}
}

func listed(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	sort.Strings(out)
	return out
}

func TestBoardViews_R1_AC5_FirstTime(t *testing.T) {
	f := live(t)
	board := filepath.Join(f.dir, "board")
	f.item("A", "event-log", "event-log")
	f.item("E", "", "go-build")
	f.assign("", "test", "wf-tester")
	equalLines(t, "board/", listed(t, board),
		[]string{"A-event-log.md", "E-go-build.md", "STATUS.md", "events.jsonl", "step@test.md"})

	// A name that is not one element of a path, and two boards with one path,
	// give no file and an error, and nothing is written outside board/.
	for _, c := range []struct {
		name  string
		items [][2]string // id, feature
		paths []string    // named by the error
		files []string    // the boards that are written
	}{
		{"a slash", [][2]string{{"W", "walden/cli"}}, []string{"board/W-walden/cli.md"}, nil},
		{"dot dot", [][2]string{{"W", ".."}}, []string{"board/W-...md"}, nil},
		{"two items with one path", [][2]string{{"A", "b-c"}, {"A-b", "c"}}, []string{"board/A-b-c.md"}, []string{}},
		{"two paths that differ in case", [][2]string{{"A", "x"}, {"a", "x"}}, []string{"board/a-x.md"}, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := live(t)
			board := filepath.Join(f.dir, "board")
			var err error
			before := map[string]string{} // the boards that an item had on its own
			for i, item := range c.items {
				if i > 0 {
					before = disk(t, f.dir)
				}
				_, err = f.try(event("wf-orchestrator", "item.added", item[0], `{"title":"t","kind":"feature","feature":"`+
					item[1]+`","source":"s","worktrees":[{"repo":"r","path":"wt/r/w","branch":"b","base":"main"}]}`))
			}
			var failed *Error
			if !errors.As(err, &failed) {
				t.Fatalf("no *view.Error: %v", err)
			}
			for _, path := range c.paths {
				if !strings.Contains(strings.ToLower(failed.Error()), strings.ToLower(path)) {
					t.Errorf("the error does not name %s: %s", path, failed)
				}
			}
			// No board is written for the paths of the error: what was there stays
			// as it was.
			want := []string{"STATUS.md", "events.jsonl"}
			for path, content := range before {
				if path != "board/STATUS.md" && path != "RETRO.md" {
					want = append(want, filepath.Base(path))
					if read(t, filepath.Join(f.dir, path)) != content {
						t.Errorf("%s was written again", path)
					}
				}
			}
			sort.Strings(want)
			equalLines(t, "board/", listed(t, board), want)
			equalLines(t, "the folder", listed(t, f.dir), []string{"RETRO.md", "board", "factory.env", "state"})
			if !strings.Contains(read(t, filepath.Join(board, "STATUS.md")), c.items[len(c.items)-1][0]+" added") {
				t.Error("STATUS.md was not written")
			}
		})
	}
}

func TestBoardViews_R1_AC5_VerifyBoard(t *testing.T) {
	f := live(t)
	boardDir := filepath.Join(f.dir, "board")
	f.assign("", "test", "wf-tester")
	equalLines(t, "board/ after test", listed(t, boardDir),
		[]string{"STATUS.md", "events.jsonl", "step@test.md"})

	f.assign("", "verify", "wf-implementer")
	equalLines(t, "board/ after verify", listed(t, boardDir),
		[]string{"STATUS.md", "events.jsonl", "step@test.md", "step@verify.md"})

	verifyPath := filepath.Join(boardDir, "step@verify.md")
	info, err := os.Lstat(verifyPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().String() != "-r--r--r--" {
		t.Errorf("step@verify.md mode = %s, want -r--r--r--", info.Mode())
	}
	if !strings.HasPrefix(read(t, verifyPath), generated+"\n") {
		t.Errorf("step@verify.md does not start with the generated line")
	}
}

func TestBoardViews_R1_AC6_CannotWrite(t *testing.T) {
	f := live(t)
	f.item("A", "event-log", "event-log")
	boardOfA := filepath.Join(f.dir, "board", "A-event-log.md")
	if err := os.Remove(boardOfA); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(boardOfA, 0o755); err != nil {
		t.Fatal(err)
	}
	written, err := f.try(event("wf-orchestrator", "item.assigned", "A", `{"to":"wf-spec","step":"design"}`))
	var failed *Error
	var refusal *board.Error
	if !errors.As(err, &failed) || errors.As(err, &refusal) {
		t.Fatalf("the error: %#v", err)
	}
	for _, part := range []string{"board/A-event-log.md", fmt.Sprintf("seq %d", written.Seq), "is in the log",
		"must not be written again"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("no %q in %q", part, err)
		}
	}
	if events := f.events(); len(events) != int(written.Seq) || events[len(events)-1].Type != "item.assigned" {
		t.Errorf("the log does not keep the event: %v", events)
	}
	if !strings.Contains(read(t, filepath.Join(f.dir, "board", "STATUS.md")), "A design to wf-spec") {
		t.Error("STATUS.md has no line of the assignment")
	}
	if err := os.Remove(boardOfA); err != nil {
		t.Fatal(err)
	}
	f.add("wf-spec", "note", "", "", "again")
	if !strings.Contains(read(t, boardOfA), "A design to wf-spec") {
		t.Error("the next append did not write the board of A")
	}
	// a refusal appends nothing and is no *view.Error
	_, err = f.try(event("wf-spec", "step.done", "A", `{"step":"tasks"}`))
	if !errors.As(err, &refusal) || errors.As(err, &failed) {
		t.Errorf("a refusal: %v", err)
	}
	// a log that the follow-up cannot read is told the same way
	follow := New(f.dir, io.Discard).FollowUp
	if err := follow(board.Event{Seq: 99}, nil); !errors.As(err, &failed) || failed.Seq != 99 {
		t.Errorf("a follow-up of an event that is not the last: %v", err)
	}
}

// masked replaces the times of a view.
func masked(text string) string {
	return timeShown.ReplaceAllString(text, "TIME")
}

func TestBoardViews_R1_AC7_Bytes(t *testing.T) {
	rome := zone(t, "Europe/Rome")
	written := func(z *time.Location) map[string]string {
		f := newFactory(t)
		f.follow = (&Views{Dir: f.dir, Zone: z, Stderr: io.Discard}).FollowUp
		for _, e := range round(false) {
			f.append(e)
		}
		return disk(t, f.dir)
	}
	first, second, utc := written(rome), written(rome), written(time.UTC)
	if encode(t, first) != encode(t, second) {
		t.Error("the same round gives other bytes")
	}
	if encode(t, first) == encode(t, utc) {
		t.Error("the zone changes nothing")
	}
	for path := range first {
		// the carried texts of the fixture hold times too, the same in both
		if masked(first[path]) != masked(utc[path]) {
			t.Errorf("%s differs in more than its times", path)
		}
	}

	// With no zone passed in, the TZ of the caller changes nothing: one log,
	// whose last append is made by a child with a TZ.
	f := fixtureRound(t, false)
	log := read(t, filepath.Join(f.dir, "board", "events.jsonl"))
	var views []string
	for _, tz := range []string{"UTC", "Asia/Tokyo"} {
		dir := newFolder(t)
		write(t, filepath.Join(dir, "board", "events.jsonl"), log)
		cmd, out := child(t, tz, helperJob{Dir: dir, At: []time.Time{start.Add(180 * minute)},
			Events: []board.Event{event("wf-spec", "note", "", "", "the last")}})
		wait(t, cmd, out)
		views = append(views, encode(t, disk(t, dir)))
	}
	if views[0] != views[1] {
		t.Errorf("TZ changes the views:\n%.2000s\n%.2000s", views[0], views[1])
	}
}

func TestBoardViews_R1_AC7_MachineZone(t *testing.T) {
	// In a child with no TZ, Go itself takes time.Local from the machine.
	cmd, out := child(t, "", helperJob{Zone: true})
	values := map[string]string{}
	for _, line := range strings.Split(wait(t, cmd, out), "\n") {
		if key, value, found := strings.Cut(line, "="); found {
			values[key] = value
		}
	}
	if values["local"] == "" || values["machine"] != values["local"] {
		t.Errorf("MachineZone gives the offsets %q, the machine %q", values["machine"], values["local"])
	}
}

// stateLine says whether a line shows a state, which a later event may change:
// the rows of the Items and Findings tables, the lines of the head that say who
// holds and in which phase, and the question lines.
func stateLine(line string) bool {
	return strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "- Holds") || strings.HasPrefix(line, "- Phase:") ||
		strings.HasPrefix(line, "- **")
}

func TestBoardViews_R6_AC1_LinesStay(t *testing.T) {
	// the log lines, closing lines, decision lines and signal lines of the views
	stable := func(views map[string]string, signals []string) []string {
		var out []string
		for path, view := range views {
			for _, line := range lines(view) {
				if dated.MatchString(line) || strings.HasPrefix(line, "DONE ") || strings.HasPrefix(line, "BLOCKED ") ||
					strings.HasPrefix(line, "PAUSED ") {
					out = append(out, path+"\x00"+line)
				}
			}
		}
		for _, line := range signals {
			out = append(out, "RETRO.md\x00"+line)
		}
		return out
	}
	all := func(events []board.Event, z *time.Location) []string {
		set, err := Render(events, z)
		if err != nil {
			t.Fatal(err)
		}
		return stable(rendered(t, events, z), set.Signals)
	}
	check := func(t *testing.T, events []board.Event, z *time.Location, final map[string]bool, upTo int) {
		for _, line := range all(events[:upTo], z) {
			if !final[line] {
				t.Fatalf("a line of the first %d events is gone: %q", upTo, line)
			}
		}
	}
	set := func(list []string) map[string]bool {
		out := map[string]bool{}
		for _, line := range list {
			out[line] = true
		}
		return out
	}
	t.Run("every prefix", func(t *testing.T) {
		events := fixtureRound(t, false).events()
		final := set(all(events, time.UTC))
		for n := 1; n <= len(events); n++ {
			check(t, events, time.UTC, final, n)
		}
	})
	t.Run("appends by callers with different TZ", func(t *testing.T) {
		dir := newFolder(t)
		var snapshots []map[string]string
		// one child for each append, in turn with one TZ and with the other
		for i, e := range round(false) {
			cmd, out := child(t, []string{"UTC", "Asia/Tokyo"}[i%2],
				helperJob{Dir: dir, At: []time.Time{start.Add(time.Duration(i) * minute)},
					Events: []board.Event{e}})
			wait(t, cmd, out)
			snapshots = append(snapshots, disk(t, dir))
		}
		last := snapshots[len(snapshots)-1]
		final := set(stable(last, nil))
		for n, views := range snapshots {
			for _, line := range stable(views, nil) {
				if !final[line] {
					t.Fatalf("a line after append %d is gone: %q", n+1, line)
				}
			}
		}
		sameViews(t, dir, MachineZone())
	})
}

// removed returns the lines of before that after does not keep, in order, by
// the longest common subsequence.
func removed(before, after []string) []string {
	common := make([][]int, len(before)+1)
	for i := range common {
		common[i] = make([]int, len(after)+1)
	}
	for i := len(before) - 1; i >= 0; i-- {
		for j := len(after) - 1; j >= 0; j-- {
			switch {
			case before[i] == after[j]:
				common[i][j] = common[i+1][j+1] + 1
			case common[i+1][j] >= common[i][j+1]:
				common[i][j] = common[i+1][j]
			default:
				common[i][j] = common[i][j+1]
			}
		}
	}
	var out []string
	i, j := 0, 0
	for i < len(before) {
		switch {
		case j < len(after) && before[i] == after[j]:
			i, j = i+1, j+1
		case j >= len(after) || common[i+1][j] >= common[i][j+1]:
			out = append(out, before[i])
			i++
		default:
			j++
		}
	}
	return out
}

func TestBoardViews_R6_AC2_OnlyStateLinesChange(t *testing.T) {
	events := fixtureRound(t, true).events()
	before := rendered(t, events[:1], time.UTC)
	changed := 0
	for n := 2; n <= len(events); n++ {
		after := rendered(t, events[:n], time.UTC)
		for path, view := range before {
			next, found := after[path]
			if !found {
				t.Fatalf("%s is gone after seq %d", path, n)
			}
			for _, line := range removed(lines(view), lines(next)) {
				changed++
				if !stateLine(line) && line != "" {
					t.Errorf("seq %d (%s) changes %q of %s", n, events[n-1].Type, line, path)
				}
			}
		}
		before = after
	}
	if changed == 0 {
		t.Fatal("no line ever changed: nothing was proven")
	}
}
