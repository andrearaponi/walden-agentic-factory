package agents

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// Core 0.1.23 templates.rs and api/run.rs, for a single valid template.
// Return the spawn arguments and first message. Never execute the command.
func nativeTemplate(argv []string, name, command, body string) ([]string, string) {
	if argv[0] != name {
		return argv, ""
	}
	task := strings.TrimSpace(strings.Join(argv[1:], " "))
	return []string{"sh", "-c", command}, strings.TrimSpace(body + "\n\n" + task)
}

func TestSlimNativeTemplates(t *testing.T) {
	f := coreTeam(t, piSpec+claudeRev)
	// A successful template send happens inside terminal.run. Inspect the
	// actual register at that boundary, after creation but before the reply.
	var checked int
	f.core.After = func(_ context.Context, q herdrtest.Request) error {
		if q.Method != "terminal.run" {
			return nil
		}
		reg, err := f.folder.Terminals()
		if err != nil || reg == nil {
			return fmt.Errorf("no launch register before reply: %v", err)
		}
		l := reg.Members[q.Run.Name]
		if l.Phase != round.Reserved || l.Address != "" || l.ID != q.Run.LaunchID {
			return fmt.Errorf("unexpected pre-reply binding: %+v", l)
		}
		checked++
		return nil
	}
	if err := Up(context.Background(), f.o, false); err != nil {
		t.Fatal(err)
	}
	runs := f.requests("terminal.run")
	if checked != 2 || len(runs) != 2 || len(f.core.Accepted()) != 0 {
		t.Fatalf("checked=%d launches=%d inputs=%d", checked, len(runs), len(f.core.Accepted()))
	}
	reg := f.register(t)
	for i, row := range []struct{ cli, role, option, control string }{
		{"pi", "spec", "--append-system-prompt", "--no-skills"},
		{"claude", "reviewer", "--append-system-prompt-file", "--settings"},
	} {
		run := runs[i].Run
		if l := reg.Members[run.Name]; l.ID != run.LaunchID || l.Phase != round.Ready || l.Address == "" {
			t.Fatalf("%s: launch never reached ready", row.cli)
		}
		argv := run.Argv
		role := filepath.Join(f.folder.RealDir, "roles", row.role+".md")
		pos := slices.Index(argv, row.option)
		if argv[0] != filepath.Join(f.bin, row.cli) || pos < 0 || pos+1 >= len(argv) || argv[pos+1] != role || !slices.Contains(argv, row.control) {
			t.Fatalf("unexpected literal launch: %q", argv)
		}
		// A colliding CLI template cannot intercept an absolute path.
		const body = "Review the assigned item."
		spawn, msg := nativeTemplate(argv, row.cli, row.cli, body)
		if !slices.Equal(spawn, argv) || msg != "" {
			t.Fatalf("%s: intercepted literal launch", row.cli)
		}
		// Select the same template by name. Keeping the factory arguments
		// moves them into the task, not into the CLI's system role option.
		bare := append([]string{row.cli}, argv[1:]...)
		spawn, msg = nativeTemplate(bare, row.cli, row.cli, body)
		if !slices.Equal(spawn, []string{"sh", "-c", row.cli}) || !strings.HasPrefix(msg, body+"\n\n") ||
			!strings.Contains(msg, row.option+" "+role) || !strings.Contains(msg, row.control) {
			t.Fatalf("%s: expected shell command and role arguments in the task", row.cli)
		}
		// Dropping the tail still sends the body before the run reply.
		// An empty template body avoids input only with no task either.
		for _, text := range []string{body, ""} {
			if _, msg := nativeTemplate(bare[:1], row.cli, row.cli, text); msg != text {
				t.Fatalf("%s: first message without a task = %q, want %q", row.cli, msg, text)
			}
		}
	}
}
