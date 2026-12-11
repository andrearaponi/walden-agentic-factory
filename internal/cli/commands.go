package cli

import (
	"fmt"
	"strings"

	skill "github.com/andrearaponi/walden-agentic-factory"
	"github.com/andrearaponi/walden-agentic-factory/internal/eventlog"
)

// commands is the table of commands of the binary.
var commands = []Command{
	{
		Path:  []string{"log", "verify"},
		Usage: "log verify [--factory <folder>]",
		Help:  "Check every line of the log of the round.",
		Run:   logVerify,
	},
	{
		Path:  []string{"version"},
		Usage: "version [--factory <folder>]",
		Help:  "Print the version of the binary.",
		Run:   version,
	},
}

// The commands of the agents follow those of the log. init adds them, because
// their help reads the table.
func init() {
	commands = append(commands, noteCommand, signalCommand,
		itemAddCommand, assignCommand, doneCommand, blockedCommand, pausedCommand,
		reviewSubmitCommand, findingLeaveCommand,
		askCommand, answerCommand, decideCommand, dropCommand, holdCommand, resumeCommand,
		approveCommand, mergeRequestCommand, mergeDoneCommand, deliveryMergedCommand,
		showCommand, statusCommand, viewCommand, metricsCommand, preflightCommand, validateCICommand, lockCommand, closeCommand,
		worktreeMainCommand, worktreeAddCommand, worktreeIntegrationCommand, worktreeListCommand, notifyCommand,
		agentsUpCommand, agentsAddCommand, agentsRemoveCommand, agentsListCommand, agentsKindsCommand,
		initCommand,
		helpCommand, inboxCommand, waitCommand)
}

func version(c *Context) error {
	fmt.Fprintf(c.Env.Stdout, "factory %s\n", skill.Version())
	return nil
}

func logVerify(c *Context) error {
	report := eventlog.Verify(c.Factory)
	if report.Err != nil {
		return Refuse("%v", report.Err)
	}
	var wrong []string
	for _, p := range report.Problems {
		// One line each, whatever the log holds.
		wrong = append(wrong, fmt.Sprintf("line %d: %s", p.Line, strings.ReplaceAll(p.Err.Error(), "\n", `\n`)))
	}
	if report.Cut > 0 {
		wrong = append(wrong, fmt.Sprintf("the last line is cut: %d bytes with no newline after them; the next append removes them", report.Cut))
	}
	if len(report.Problems) > 0 {
		wrong = append(wrong, eventlog.Remedy)
	}
	switch {
	case len(wrong) > 0:
		return Refuse("%s", strings.Join(wrong, "\n"))
	case report.Events == 0:
		fmt.Fprintln(c.Env.Stdout, "log: no events")
	default:
		fmt.Fprintf(c.Env.Stdout, "log: %d events, last seq %d\n", report.Events, report.LastSeq)
	}
	return nil
}
