package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/cursors"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/herdr/herdrtest"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// promptRound is a round in which one board command prompts one recipient.
type promptRound struct {
	*coreRound
	to, sender string
	argv       []string
}

// assignRound has the orchestrator assign an item to wf-spec.
func assignRound(t *testing.T) *promptRound {
	t.Helper()
	f := asCore(newFixture(t))
	f.itemA()
	return &promptRound{f, "wf-spec", orch, []string{"assign", "A", "--to", "wf-spec", "--step", "design"}}
}

// answerRound has the assistant answer a question of the orchestrator that
// names no item, so that the answer itself is part of the prompt.
func answerRound(t *testing.T) *promptRound {
	t.Helper()
	f := asCore(newFixture(t))
	f.asked("", "assistant", false, "Which one?")
	answer := `It's "done": see $HOME, ` + "`ls`" + ` and a\nliteral; true`
	return &promptRound{f, orch, "", []string{"answer", "1", "--text", answer}}
}

// approveRound has the assistant approve a phase.
func approveRound(t *testing.T) *promptRound {
	t.Helper()
	base, _ := approvable(t)
	return &promptRound{asCore(base), orch, "", []string{"approve", "A", "requirements"}}
}

// change edits the terminal of the recipient.
func (p *promptRound) change(edit func(*herdr.Terminal)) {
	record := p.records[p.to]
	record.Labels = map[string]string{herdr.RoundLabel: record.Labels[herdr.RoundLabel], herdr.LaunchLabel: record.Labels[herdr.LaunchLabel]}
	edit(&record)
	p.core.Set(record)
}

// call runs one command as the sender.
func (p *promptRound) call(argv ...string) result {
	p.t.Helper()
	p.as(p.sender)
	p.core.ResetCalls()
	return p.invoke(argv...)
}

// sends are the addresses that got input.
func (p *promptRound) sends() []string {
	var out []string
	for _, q := range p.core.Calls() {
		if q.Method == "terminal.send" {
			out = append(out, q.Address)
		}
	}
	return out
}

// recorded runs the command of the round, which has to record its events,
// whatever became of the prompt.
func (p *promptRound) recorded() result {
	p.t.Helper()
	before := p.seq()
	got := p.call(p.argv...)
	if got.code != 0 || p.seq() <= before {
		p.t.Fatalf("%v: %+v", p.argv, got)
	}
	return got
}

var promptRounds = []struct {
	name  string
	build func(*testing.T) *promptRound
}{{"assign", assignRound}, {"answer", answerRound}, {"approve", approveRound}}

// arrival are words that would let a reader think the prompt may have arrived.
var arrival = []string{"could not confirm", "before resending", "may have", "resend"}

func TestObserversWithheldPrompt(t *testing.T) {
	cases := []struct {
		name, cause, step string
		edit              func(*herdr.Terminal)
	}{
		{"kept", "keep is set on the terminal %s of %s, so the round refuses it", "A person releases it: `bin/factory agents commands NAME`", func(r *herdr.Terminal) { r.Keep = true }},
		{"replaced", "the program in the terminal %s of %s is not the one that was registered", "A person looks first", func(r *herdr.Terminal) { r.PID += 900 }},
		{"lost", "the program of %[2]s in its terminal %[1]s was lost", "Look at `bin/factory agents list` again", func(r *herdr.Terminal) { r.Reason = "signaled" }},
		{"unverified", "the terminal %s of %s could not be verified", "No replacement is safe before that look.", func(r *herdr.Terminal) { r.PID = 0 }},
	}
	for _, command := range promptRounds {
		for _, c := range cases {
			t.Run(command.name+", "+c.name, func(t *testing.T) {
				p := command.build(t)
				p.change(c.edit)
				got := p.recorded()
				if sent := p.sends(); len(sent) != 0 || p.record(p.to) != "(no file)" {
					t.Fatalf("input to %v, prompted %s", sent, p.record(p.to))
				}
				address := p.records[p.to].Address
				want := []string{"factory: warning: nothing was sent to " + p.to + ": ",
					fmt.Sprintf(c.cause, address, p.to), strings.ReplaceAll(c.step, "NAME", p.to)}
				for _, text := range want {
					if !strings.Contains(got.stderr, text) {
						t.Fatalf("warning lacks %q:\n%s", text, got.stderr)
					}
				}
				for _, text := range arrival {
					if strings.Contains(got.stderr, text) {
						t.Fatalf("warning says %q:\n%s", text, got.stderr)
					}
				}
				commands := 0
				if c.name == "kept" {
					commands = 1
				}
				if n := strings.Count(got.stderr, "bin/factory agents send "); n != commands {
					t.Fatalf("%d commands to send it, want %d:\n%s", n, commands, got.stderr)
				}
				if c.name != "kept" && strings.Contains(got.stderr, "release") {
					t.Fatalf("a release is offered:\n%s", got.stderr)
				}
			})
		}
		// A recipient whose wait is running gets no prompt and no warning.
		t.Run(command.name+", waiting", func(t *testing.T) {
			p := command.build(t)
			p.change(func(r *herdr.Terminal) { r.Keep = true })
			store := cursors.Store{Dir: p.at("state", "cursors")}
			locked, err := store.Lock(p.to, time.Second, p.after) // clock-bound
			if err != nil {
				t.Fatal(err)
			}
			mark, err := locked.MarkRunning()
			locked.Unlock()
			if err != nil {
				t.Fatal(err)
			}
			defer mark.Release()
			if got := p.recorded(); got.stderr != "" || len(p.sends()) != 0 {
				t.Fatalf("to a waiting agent: %v %s", p.sends(), got.stderr)
			}
		})
	}
	// A launch that was never ready gets no prompt after its release.
	t.Run("assign, kept before it was ready", func(t *testing.T) {
		p := assignRound(t)
		launch := p.reg.Members[p.to]
		launch.Phase = roundpkg.Bound
		p.reg.Members[p.to] = launch
		p.save()
		p.change(func(r *herdr.Terminal) { r.Keep = true })
		got := p.recorded()
		for _, text := range []string{"nothing was sent to wf-spec: keep is set", "run `bin/factory agents remove wf-spec` and then `bin/factory agents add wf-spec`, and send it no prompt."} {
			if !strings.Contains(got.stderr, text) {
				t.Fatalf("warning lacks %q:\n%s", text, got.stderr)
			}
		}
		if strings.Contains(got.stderr, "agents send") || len(p.sends()) != 0 {
			t.Fatalf("a command to send it: %v %s", p.sends(), got.stderr)
		}
	})
}

// printedWords runs a command exactly as it was printed through a shell, in
// the folder of the factory, and returns the words that bin/factory received.
// bin/factory is a shell script of this test, never a program of the factory.
func printedWords(t *testing.T, dir, command string) []string {
	t.Helper()
	receipt := dir + "/receipt"
	mustWrite := func(path, content string) {
		if err := os.MkdirAll(dir+"/bin", 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0700); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(dir+"/bin/factory", "#!/bin/sh\nfor word in \"$@\"; do printf '%s\\0' \"$word\"; done >> receipt\n")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second) // clock-bound
	defer cancel()
	shell := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	shell.Dir = dir
	shell.WaitDelay = time.Second // clock-bound
	if out, err := shell.CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("%s: %v %s", command, err, out)
	}
	data, err := os.ReadFile(receipt)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\x00"), "\x00")
}

func TestObserversPromptAfterRelease(t *testing.T) {
	const marker = "then run this once: "
	for _, command := range promptRounds {
		t.Run(command.name, func(t *testing.T) {
			p := command.build(t)
			p.change(func(r *herdr.Terminal) { r.Keep = true })
			got := p.recorded()
			last := p.last()
			_, printed, found := strings.Cut(got.stderr, marker)
			if !found {
				t.Fatalf("no command:\n%s", got.stderr)
			}
			words := printedWords(t, p.at(""), strings.TrimSuffix(printed, "\n"))
			if len(words) != 5 || !slices.Equal(words[:4], []string{"agents", "send", p.to, "--text"}) || !strings.HasPrefix(words[4], "factory: ") {
				t.Fatalf("words %q", words)
			}
			if command.name == "answer" && !strings.HasSuffix(words[4], "The answer: "+p.argv[3]) {
				t.Fatalf("the answer did not survive the shell: %q", words[4])
			}
			p.change(func(r *herdr.Terminal) { r.Keep = false })
			sent := p.call(words...)
			if sent.code != 0 || sent.stderr != "" || !slices.Equal(p.sends(), []string{p.records[p.to].Address}) {
				t.Fatalf("after the release: %+v, input to %v", sent, p.sends())
			}
			p.as(p.to)
			inbox := p.invoke("inbox")
			if inbox.code != 0 || !strings.Contains(inbox.stdout, fmt.Sprintf("#%d ", last.Seq)) {
				t.Fatalf("event %d is not in the inbox: %+v", last.Seq, inbox)
			}
		})
	}
}

func TestObserversLostReply(t *testing.T) {
	for _, command := range promptRounds {
		t.Run(command.name, func(t *testing.T) {
			p := command.build(t)
			var text string
			p.core.After = func(_ context.Context, q herdrtest.Request) error {
				if q.Method == "terminal.send" {
					text = q.Text
					return herdr.ErrDisconnected
				}
				return nil
			}
			got := p.recorded()
			want := fmt.Sprintf("factory: warning: could not confirm prompt to %s with %q (check factory inbox before resending): hc: connection closed\n", p.to, text)
			if text == "" || got.stderr != want {
				t.Fatalf("warning %q, want %q", got.stderr, want)
			}
			if p.record(p.to) != "(no file)" {
				t.Fatalf("marked as prompted: %s", p.record(p.to))
			}
		})
	}
}
