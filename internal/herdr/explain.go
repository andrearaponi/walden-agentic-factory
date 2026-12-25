package herdr

import "fmt"

// This file is the only place with the cause of a refused or ended worker and
// with the step that follows it. A consumer takes both from here.

// Cause says why the round does not use a worker's terminal, as a sentence
// without its full stop. It names the worker's own address, and it is empty
// for a worker that needs no explanation.
func Cause(name, address string, c Condition) string {
	switch c.State {
	case Kept:
		return fmt.Sprintf("keep is set on the terminal %s of %s, so the round refuses it (a pane of the Herdr window is one example of what sets it)", address, name)
	case Lost:
		return fmt.Sprintf("the program of %s in its terminal %s was lost, and Core may bring the terminal back", name, address)
	case Replaced:
		return fmt.Sprintf("the program in the terminal %s of %s is not the one that was registered", address, name)
	case Unverified:
		return fmt.Sprintf("the terminal %s of %s could not be verified", address, name)
	case Ended:
		if c.Keep {
			return fmt.Sprintf("the program of %s has ended, and the record of its terminal %s is still there because keep is set", name, address)
		}
	}
	return ""
}

// ShortCause is Cause for a place that shows neither the name nor the address
// of a worker. It is empty exactly when Cause is.
func ShortCause(c Condition) string {
	switch c.State {
	case Kept:
		return "keep is set on its terminal"
	case Lost:
		return "its program was lost"
	case Replaced:
		return "the program in its terminal is not the one that was registered"
	case Unverified:
		return "its terminal could not be verified"
	case Ended:
		if c.Keep {
			return "its program has ended and the record is kept"
		}
	}
	return ""
}

// reference is the command that writes the commands for a person. The texts
// name it instead of a Core command, which holds only for one Core.
func reference(name string) string { return "`bin/factory agents commands " + name + "`" }

const personCommands = "hc attach --observe to look, then hc kill and hc rm"

// NextStep is what follows the cause for a command about a worker. A launch
// that was never ready gets no prompt after its release.
func NextStep(name string, c Condition, ready bool) string {
	return nextStep(name, c, ready, fmt.Sprintf("the commands that %s prepares: %s", reference(name), personCommands))
}

// NextStepInFile is NextStep for a file that holds the commands, and for the
// run that writes it: both name its numbered commands, not the command that
// wrote them.
func NextStepInFile(name string, c Condition) string {
	return nextStep(name, c, true, "the numbered commands of the file")
}

// nextStep takes the words that name the commands which end a terminal.
func nextStep(name string, c Condition, ready bool, ending string) string {
	switch c.State {
	case Kept:
		step := fmt.Sprintf("A person releases it: %s prepares the command, or, when it has a pane, `herdr-app do terminal.park --terminal <address in that window>`, with the address that `herdr-app ls` lists there for the terminal named %s (with the machine name in front when the Core is on another machine). Closing the pane, its tab or its space ends the worker. An agent does not release a worker.", reference(name), name)
		if !ready {
			step += fmt.Sprintf(" The launch was never ready: after the release, run `bin/factory agents remove %s` and then `bin/factory agents add %s`, and send it no prompt.", name, name)
		}
		return step
	case Lost:
		return fmt.Sprintf("Look at `bin/factory agents list` again. If it lasts, a person can end the terminal with %s.", ending)
	case Replaced:
		return fmt.Sprintf("A person looks first, because the terminal can hold the same agent with work in progress, and then ends it with %s. Then the assistant runs `bin/factory agents add %s`.", ending, name)
	case Unverified:
		return fmt.Sprintf("Look at `bin/factory agents list` again. If it lasts, a person looks at the terminal and decides whether to end it, with %s. No replacement is safe before that look.", ending)
	case Ended:
		if c.Keep {
			return fmt.Sprintf("Run `bin/factory agents remove %s`, then `bin/factory agents add %s`.", name, name)
		}
	}
	return ""
}

// RemoveStep is the step of an operation that only needs the absence of a
// worker. It is empty for every state that a removal cannot settle.
func RemoveStep(name string, c Condition) string {
	if c.State == Ended && c.Keep {
		return fmt.Sprintf("Run `bin/factory agents remove %s`.", name)
	}
	return ""
}

// Removed is what stays to be known after the removal of a kept record: Core
// can still bring the old terminal back, and the launch is retired.
func Removed(name, address string) string {
	return fmt.Sprintf("If Core brings the terminal %s of %s back, `bin/factory agents commands %s --old %s` prepares the commands that look at it and end it.", address, name, name, address)
}

// PersonAction is what a person has to do about a worker that the round cannot
// use while its program may still run. It is empty for every other state.
func PersonAction(name string, c Condition) string {
	switch c.State {
	case Kept:
		return "release " + name
	case Unverified:
		return "look at " + name
	}
	return ""
}

// AfterRelease follows a prompt that was withheld from a ready kept worker.
// command sends it, is quoted for a shell and comes last, to be copied as it is.
func AfterRelease(command string) string {
	return "After the release, look at the step on the board and at `bin/factory agents list`, then run this once: " + command
}

// ownStep is what a worker reads when its own command is refused.
func ownStep(name string, c Condition, ready bool) string {
	switch c.State {
	case Kept:
		return NextStep(name, c, ready)
	case Lost, Unverified:
		return "Leave the work as it is until the terminal is verified again or a person decides."
	case Replaced:
		return "Stop and change nothing until a person decides."
	}
	return ""
}

// ownText is what follows the words of a refused caller. It is empty when
// there is nothing to explain, such as for a terminal that matches.
func ownText(name, address string, c Condition, ready bool) string {
	cause, step := Cause(name, address, c), ownStep(name, c, ready)
	if cause == "" || step == "" {
		return ""
	}
	return ": " + cause + ". " + step
}

// OwnershipError is the refusal of a registered terminal that does not match
// its registration. It keeps the words and the identity of ErrUnverified.
type OwnershipError struct {
	Name, Address string
	Condition     Condition
	Ready         bool
	Caller        bool // the refused terminal runs the command
}

func (e *OwnershipError) Unwrap() error { return ErrUnverified }

func (e *OwnershipError) Error() string {
	text := ErrUnverified.Error()
	if cause := Cause(e.Name, e.Address, e.Condition); cause != "" {
		text += ": " + cause + "."
	}
	step := NextStep(e.Name, e.Condition, e.Ready)
	if e.Caller {
		step = ownStep(e.Name, e.Condition, e.Ready)
	}
	if step != "" {
		text += " " + step
	}
	return text
}

// Refusal is the error for a registered member that a view does not accept.
// Without a record to judge it is ErrUnverified alone.
func (p Projection) Refusal(name string, ready bool) error {
	c := p.Condition(name)
	if c.State == NoState {
		return ErrUnverified
	}
	return &OwnershipError{Name: name, Address: p.Member(name).Address, Condition: c, Ready: ready}
}
