package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/herdr"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

// commandsFolder holds the commands for a person. They carry the selection of
// the Core, which holds local paths, so they are written nowhere else.
const commandsFolder = "state/commands"

// commandFile is what one request writes: what it says and, in order, the hc
// operations on one terminal.
type commandFile struct {
	name, address, kind, reason string
	before, after               []string
	steps                       []commandStep
}

type commandStep struct {
	title string
	args  []string
}

// Commands writes the commands that a person runs for a worker's terminal to a
// private file, and prints its path alone. old names the address of a retired
// launch of this name, which needs no state of the team.
func Commands(ctx context.Context, o Options, name, old string) error {
	b, err := openTeam(o, false)
	if err != nil {
		return err
	}
	defer b.close()
	if b.reg == nil {
		return fmt.Errorf("%s: no registered worker in state/terminals.json", name)
	}
	var file commandFile
	var note string
	if old != "" {
		file, note, err = b.pastCommands(name, old)
	} else {
		file, note, err = b.currentCommands(ctx, name)
	}
	if err != nil {
		return err
	}
	written, err := b.writeCommands(ctx, file)
	if err != nil {
		return fmt.Errorf("%s: no command written: %w", file.name, err)
	}
	fmt.Fprintln(b.opts.stderr(), "agents commands: "+note)
	fmt.Fprintln(b.opts.stdout(), written)
	return nil
}

// endSteps look first: the terminal may not hold the worker.
func endSteps(address string) []commandStep {
	return []commandStep{
		{"Look without typing", []string{"attach", "--observe", address}},
		{"End the program", []string{"kill", address}},
		{"Remove the record", []string{"rm", address}},
	}
}

const uncertainTerminal = "This terminal may not hold the worker. Look first, and go on only when you decide to end what you see."

func (b *batch) pastCommands(name, old string) (commandFile, string, error) {
	prefix := b.folder.Setting("AGENT_PREFIX")
	for _, full := range []string{name, prefix + name} {
		for _, past := range b.reg.Past {
			if past.Name == full && past.Address == old {
				return commandFile{
						name: full, address: old, kind: "end",
						reason: "a retired launch of this worker had this address",
						before: []string{uncertainTerminal}, steps: endSteps(old),
					}, fmt.Sprintf("the file looks at and ends the terminal %s of a retired launch of %s. It is no command to watch a worker.", old, full),
					nil
			}
		}
	}
	return commandFile{}, "", fmt.Errorf("%s had no past launch at %s; see `bin/factory agents list`", name, old)
}

func (b *batch) currentCommands(ctx context.Context, name string) (commandFile, string, error) {
	var file commandFile
	full, err := RegisteredName(b.folder, b.reg, name)
	if err != nil {
		return file, "", fmt.Errorf("%w; see `bin/factory agents list`", err)
	}
	launch := b.reg.Members[full]
	if launch.Phase == round.Reserved {
		return file, "", fmt.Errorf("%s has an unresolved launch and no terminal of its own; see `bin/factory agents list`", full)
	}
	// Core receives the handshake and one list.
	if err := b.connect(ctx, []string{"terminal.list"}, false); err != nil {
		return file, "", fmt.Errorf("%s: the state of its terminal is unknown, because Core gave no usable answer: %w. Ask again when `bin/factory agents list` can read it", full, err)
	}
	m, c := b.view.Member(full), b.view.Condition(full)
	file = commandFile{name: full, address: launch.Address}
	cause := herdr.Cause(full, launch.Address, c)
	step := herdr.NextStep(full, c, launch.Phase == round.Ready)
	switch c.State {
	case herdr.Matching:
		file.kind, file.reason = "watch", "verified and live"
		file.before = []string{"The attachment only watches: it sends the terminal no input and keeps its size."}
		file.steps = []commandStep{{"Watch without typing", []string{"attach", "--observe", launch.Address}}}
		return file, fmt.Sprintf("the file holds the command to watch %s.", full), nil
	case herdr.Kept:
		file.kind, file.reason = "release", cause
		file.before = []string{"Only a person releases a worker."}
		file.steps = []commandStep{{"Release the worker", []string{"keep", launch.Address, "--off"}}}
		file.after = []string{fmt.Sprintf("When the worker has a pane, use this instead, which also removes the pane: herdr-app do terminal.park --terminal <address in that window>. Read the address with herdr-app ls in that window, on the line of the terminal named %s, with the machine name in front when the Core is on another machine. Closing the pane, its tab or its space ends the worker.", full)}
		if launch.Phase != round.Ready {
			file.after = append(file.after, fmt.Sprintf("This launch was never ready: after the release, run bin/factory agents remove %s and then bin/factory agents add %s, and send it no prompt.", full, full))
		}
		return file, fmt.Sprintf("no command to watch it, because %s. The file holds the command that releases it.", cause), nil
	case herdr.Lost, herdr.Replaced, herdr.Unverified:
		step = herdr.NextStepInFile(full, c)
		file.kind, file.reason = "end", cause
		file.before = []string{step, uncertainTerminal}
		file.steps = endSteps(launch.Address)
		return file, fmt.Sprintf("no command to watch it, because %s. The file holds the commands that look at that terminal and end it. %s", cause, step), nil
	}
	switch {
	case c.State == herdr.Ended && c.Keep:
		return file, "", fmt.Errorf("no command: %s. %s", cause, step)
	case c.State == herdr.Ended:
		return file, "", fmt.Errorf("no command: the program of %s has ended. Start it again with `bin/factory agents add %s`", full, full)
	case m.Presence == herdr.Absent && b.view.Conflict(full) != "":
		return file, "", fmt.Errorf("no command: the terminal of %s is gone and its name is used by another terminal, %s, which is not this worker. See `bin/factory agents list`", full, b.view.Conflict(full))
	case m.Presence == herdr.Absent:
		return file, "", fmt.Errorf("no command: %s is not running. Start it again with `bin/factory agents add %s`", full, full)
	}
	return file, "", fmt.Errorf("no command: the record of %s at %s cannot be read. Look at `bin/factory agents list` again", full, launch.Address)
}

// renameFile is the last step of a replacement, replaceable in its test.
var renameFile = os.Rename

// writeCommands checks that the words reach the round's Core, then replaces
// the file. It returns the path relative to the factory folder.
func (b *batch) writeCommands(ctx context.Context, file commandFile) (string, error) {
	selection, err := herdr.SelectOwn()
	if err != nil {
		return "", err
	}
	err = b.opts.within(ctx, coreCheckLimit, func(call context.Context) error {
		session, err := selection.Open(call, herdr.OpenOptions{CoreID: b.reg.CoreID})
		if err != nil {
			return err
		}
		session.Close()
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("the selection of the factory does not reach the registered Core: %w", err)
	}

	folder := filepath.Join(b.folder.Dir, filepath.FromSlash(commandsFolder))
	if err := os.MkdirAll(filepath.Dir(folder), 0700); err != nil {
		return "", errors.New("cannot create the state folder")
	}
	if err := os.Mkdir(folder, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", errors.New("cannot create " + commandsFolder)
	}
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		return "", errors.New(commandsFolder + " is not a real folder")
	}
	if err := os.Chmod(folder, 0700); err != nil {
		return "", errors.New("cannot make " + commandsFolder + " private")
	}
	name := fmt.Sprintf("%s-%s-%s.txt", file.name, file.address, file.kind)
	// The new file is private from its creation, and a rename replaces a link
	// without following it.
	temporary, err := os.CreateTemp(folder, "."+name+"-*")
	if err != nil {
		return "", errors.New("cannot write in " + commandsFolder)
	}
	defer os.Remove(temporary.Name())
	_, err = temporary.WriteString(file.text(selection, b.opts.now()()))
	if err = errors.Join(err, temporary.Chmod(0600), temporary.Close()); err != nil {
		return "", errors.New("cannot write in " + commandsFolder)
	}
	if err := renameFile(temporary.Name(), filepath.Join(folder, name)); err != nil {
		return "", errors.New("cannot replace " + path.Join(commandsFolder, name))
	}
	return path.Join(commandsFolder, name), nil
}

func (f commandFile) text(selection herdr.Selection, now time.Time) string {
	var out strings.Builder
	fmt.Fprintf(&out, "Commands for a person, written %s.\n", now.Format("2006-01-02 15:04:05 -0700"))
	fmt.Fprintf(&out, "Worker: %s. Terminal: %s.\nReason: %s.\n\n", f.name, f.address, f.reason)
	out.WriteString("Run these commands on the machine and with the account of the factory. Look at bin/factory agents list first: this file says what was true when it was written. Pass on the path of this file, not its content.\n")
	for _, line := range f.before {
		out.WriteString("\n" + line + "\n")
	}
	for i, step := range f.steps {
		words := selection.Command(step.args...)
		quoted := make([]string, len(words))
		for j, word := range words {
			quoted[j] = ShellQuote(word)
		}
		array, _ := json.Marshal(words)
		fmt.Fprintf(&out, "\n%d. %s:\n%s\nThe same words for a program that uses no shell:\n%s\n", i+1, step.title, strings.Join(quoted, " "), array)
	}
	for _, line := range f.after {
		out.WriteString("\n" + line + "\n")
	}
	return out.String()
}
