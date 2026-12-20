package cli

// The commands of the questions and of the round: ask, answer, decide, drop,
// hold and resume.

import (
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/board"
	roundpkg "github.com/andrearaponi/walden-agentic-factory/internal/round"
)

const operator = "operator"

// approvalQuestion is the question that asks for an approval. The binary writes
// it and finds it again by the whole text.
func approvalQuestion(item, phase string) string {
	return fmt.Sprintf("Approve the %s of %s: factory approve %s %s", phase, item, item, phase)
}

// phaseArgument checks a phase of a specification given to a command.
func phaseArgument(phase string) error {
	if !contains(board.Phases(), phase) {
		return Wrong("no phase %q: the phases are %s", phase, strings.Join(board.Phases(), ", "))
	}
	return nil
}

func init() {
	register(askCommand, answerCommand, decideCommand, dropCommand, holdCommand, resumeCommand)
}

var askCommand = Command{
	Path:    []string{"ask"},
	Usage:   "ask (--file <question.json> [--item <item>] | --approval <item> <phase>) [--factory <folder>]",
	Help:    "Ask the assistant or the operator a question, or ask for an approval.",
	Args:    [2]int{0, 1},
	Roles:   []string{orchestrator},
	Example: `factory ask --approval A design`,
	Order:   140,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "file", "a JSON file with audience, blocking, question and the other fields of a question; or -",
			"item", "the item of the question", "approval", "the item whose phase needs an approval")
	},
	Run: command(ask),
}

func ask(c *Context) error {
	approval, phase := c.given("approval"), c.arg(0)
	switch {
	case approval == c.given("file"):
		return Wrong("give --file or --approval")
	case approval && c.given("item"):
		return Wrong("--approval names the item: leave --item out")
	case approval && phase == "":
		return Wrong("missing the phase after the item of --approval")
	case !approval && phase != "":
		return Wrong("unexpected argument %q", phase)
	}
	if approval {
		if err := phaseArgument(phase); err != nil {
			return err
		}
	}
	if err := c.caller("ask"); err != nil {
		return err
	}
	_, state, err := c.state()
	if err != nil {
		return err
	}

	var (
		item, text string
		data       map[string]any
	)
	if approval {
		item = c.option("approval")
		found := c.known(state, item)
		switch {
		case found == nil:
			return Refuse("factory ask: no item %q in the log", item)
		case found.Feature == "":
			return Refuse("factory ask: item %s has no Walden feature, so it has no phase to approve", item)
		}
		data = map[string]any{"audience": assistant, "blocking": true, "question": approvalQuestion(item, phase)}
	} else {
		item = c.option("item")
		c.known(state, item)
		if data, text, err = c.decodeFile("ask"); err != nil {
			return err
		}
		if _, given := data["number"]; given {
			return c.misfit("ask", "number: set by the binary")
		}
		e, err := event("question.asked", item, data, text)
		if err != nil {
			return err
		}
		if err := c.judge("ask", state, e); err != nil {
			return err
		}
	}

	written, err := c.write("question.asked", item, data, text)
	if err != nil {
		return err
	}
	var asked struct {
		Number   int
		Audience string
		Blocking bool
		Question string
	}
	if err := json.Unmarshal(written.Data, &asked); err != nil {
		return err
	}
	fmt.Fprintf(c.Env.Stdout, "question %d\n", asked.Number)
	if asked.Audience == operator && asked.Blocking {
		title := fmt.Sprintf("factory: question %d blocks the round", asked.Number)
		// notify adds the configured round prefix. Without that setting use
		// the same log or folder fallback as status.
		f := roundpkg.Folder{Dir: c.Factory}
		if f.Setting("ROUND") == "" {
			title = "[" + f.Round(state) + "] " + title
		}
		c.Env.Notify(title, asked.Question)
	}
	return nil
}

// decider is who decided: the assistant, or the operator whose word it carries.
// It is read before the actor, which then must be the assistant.
func (c *Context) decider() (string, error) {
	if !c.given("by") {
		return assistant, nil
	}
	if c.option("by") != operator {
		return "", Wrong("--by is %s, or is left out", operator)
	}
	return operator, nil
}

// asker is the actor of the question.asked of a number, and its item.
func asker(events []board.Event, number int64) (actor, item string) {
	for _, e := range events {
		if e.Type != "question.asked" {
			continue
		}
		var data struct{ Number int64 }
		if json.Unmarshal(e.Data, &data) == nil && data.Number == number {
			if e.Item != nil {
				item = *e.Item
			}
			return e.Actor, item
		}
	}
	return "", ""
}

// answered is the seq of the question.answered of a number, or 0.
func answered(events []board.Event, number int64) int64 {
	for _, e := range events {
		if e.Type != "question.answered" {
			continue
		}
		var data struct{ Number int64 }
		if json.Unmarshal(e.Data, &data) == nil && data.Number == number {
			return e.Seq
		}
	}
	return 0
}

// promptAnswer tells the agent that asked a question that it is answered.
func (c *Context) promptAnswer(events []board.Event, number int64, by, answer string) {
	to, item := asker(events, number)
	if to == "" || to == c.actor.name || to == assistant {
		return
	}
	text := fmt.Sprintf("factory: question %d is answered by %s. ", number, by)
	if item != "" {
		text += "Read it with: factory show " + item
	} else {
		first, _, _ := strings.Cut(answer, "\n")
		text += "The answer: " + first
	}
	c.deliver(to, text)
}

var answerCommand = Command{
	Path:    []string{"answer"},
	Usage:   "answer <n> (--text <answer> | --file <path>) [--by operator] [--changed] [--factory <folder>]",
	Help:    "Answer a question.",
	Args:    [2]int{1, 1},
	Roles:   []string{assistant},
	Example: `factory answer 3 --text "Yes." --by operator`,
	Order:   150,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "by", "operator, when you carry the operator's word")
		fs.Bool("changed", false, "the answer is not the recommended one")
		textOptions(fs)
	},
	Run: command(func(c *Context) error {
		number, err := positive("the question", c.arg(0))
		if err != nil {
			return err
		}
		by, err := c.decider()
		if err != nil {
			return err
		}
		answer, err := c.required()
		if err != nil {
			return err
		}
		if err := c.caller("answer"); err != nil {
			return err
		}
		events, _, err := c.state()
		if err != nil {
			return err
		}
		data := map[string]any{"number": number, "answer": answer, "by": by}
		if c.given("changed") {
			data["changed"] = c.option("changed") == strconv.FormatBool(true)
		}
		if _, err := c.write("question.answered", "", data, ""); err != nil {
			return err
		}
		c.promptAnswer(events, number, by, answer)
		return nil
	}),
}

var decideCommand = Command{
	Path:    []string{"decide"},
	Usage:   "decide (--text <decision> | --file <path>) [--item <item>] [--by operator] [--factory <folder>]",
	Help:    "Record a decision that no question asked for.",
	Roles:   []string{assistant},
	Example: `factory decide --item C --text "C waits for the next release"`,
	Order:   160,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "item", "the item of the decision", "by", "operator, when you carry the operator's word")
		textOptions(fs)
	},
	Run: command(func(c *Context) error {
		by, err := c.decider()
		if err != nil {
			return err
		}
		decision, err := c.required()
		if err != nil {
			return err
		}
		if err := c.caller("decide"); err != nil {
			return err
		}
		_, state, err := c.state()
		if err != nil {
			return err
		}
		c.known(state, c.option("item"))
		_, err = c.write("decision", c.option("item"), map[string]any{"decision": decision, "by": by}, "")
		return err
	}),
}

var dropCommand = Command{
	Path:    []string{"drop"},
	Usage:   "drop <item> (--decision <seq> | --question <n>) [--factory <folder>]",
	Help:    "Drop an item, on a decision or an answer.",
	Args:    [2]int{1, 1},
	Roles:   []string{orchestrator},
	Example: `factory drop C --question 7`,
	Order:   170,
	Flags: func(fs *flag.FlagSet) {
		options(fs, "decision", "the seq of the decision", "question", "the number of the answered question")
	},
	Run: command(func(c *Context) error {
		name := "decision"
		if c.given("question") {
			name = "question"
		}
		if c.given("decision") == c.given("question") {
			return Wrong("give --decision or --question, one of the two")
		}
		n, err := positive("--"+name, c.option(name))
		if err != nil {
			return err
		}
		if err := c.caller("drop"); err != nil {
			return err
		}
		events, state, err := c.state()
		if err != nil {
			return err
		}
		item := c.arg(0)
		c.known(state, item)
		ref := n
		if name == "question" {
			if ref = answered(events, n); ref == 0 {
				return Refuse("factory drop: question %d has no answer", n)
			}
		}
		e, err := event("item.dropped", item, map[string]any{}, "")
		if err != nil {
			return err
		}
		e.Ref = &ref
		_, err = c.append(e)
		return err
	}),
}

// roundEvent writes a hold or a resumption of the round.
func roundEvent(command, typ string, needsText bool) func(*Context) error {
	return func(c *Context) error {
		read := c.required
		if !needsText {
			read = func() (string, error) {
				text, _, err := c.text()
				return text, err
			}
		}
		text, err := read()
		if err != nil {
			return err
		}
		if err := c.caller(command); err != nil {
			return err
		}
		_, err = c.write(typ, "", map[string]any{}, text)
		return err
	}
}

var holdCommand = Command{
	Path:    []string{"hold"},
	Usage:   "hold (--text <reason> | --file <path>) [--factory <folder>]",
	Help:    "Hold the round, with the reason.",
	Roles:   []string{assistant, orchestrator},
	Example: `factory hold --text "weekly usage limit"`,
	Order:   180,
	Flags:   textOptions,
	Run:     command(roundEvent("hold", "round.hold", true)),
}

var resumeCommand = Command{
	Path:    []string{"resume"},
	Usage:   "resume [--text <text> | --file <path>] [--factory <folder>]",
	Help:    "Resume a round that is held.",
	Roles:   []string{assistant, orchestrator},
	Example: `factory resume`,
	Order:   190,
	Flags:   textOptions,
	Run:     command(roundEvent("resume", "round.resume", false)),
}
