package board

// The types of event and the fields of their data, and the steps. This file is
// the only place that lists them.

type itemRule int

const (
	itemNone     itemRule = iota // no item
	itemOptional                 // an item or none
	itemRequired                 // an item that was added
	itemNew                      // an item that was not added yet
	// An item, or none when the event belongs to a round step: the steps
	// integration, test and verify, and the review of the integration.
	itemRequiredOrRound
)

type kind int

const (
	kindString kind = iota
	kindUint        // an integer, 0 or more
	kindInt         // any integer
	kindBool
	kindCommits // a map of repository names to commit hashes
	kindHash    // a commit hash
	kindTree    // a tree hash
	kindEnum    // one of the values of the field
	kindAgent   // an agent name
	kindWorktrees
	kindFindings
	kindStrings
	kindCounts
)

type field struct {
	name     string
	kind     kind
	values   []string // for kindEnum, and for a number that has one value
	optional bool
	bySystem bool // set by Prepare, never by a caller
}

type typeRule struct {
	item   itemRule
	fields []field
	caller bool // false for the types that only the binary writes
}

func req(name string, k kind, values ...string) field {
	return field{name: name, kind: k, values: values}
}

func opt(name string, k kind, values ...string) field {
	return field{name: name, kind: k, values: values, optional: true}
}

func system(name string, k kind) field {
	return field{name: name, kind: k, bySystem: true}
}

func caller(item itemRule, fields ...field) typeRule {
	return typeRule{item: item, fields: fields, caller: true}
}

var (
	kinds      = []string{"feature", "revision", "reproduce-first", "maintenance"}
	subjects   = []string{"requirements", "design", "tasks", "code"}
	phases     = []string{"requirements", "design", "tasks"}
	people     = []string{"operator", "assistant"}
	sections   = []string{"reproduction", "spec", "implementation", "review", "handover", "log"}
	severities = []string{"blocker", "major", "minor", "nit"}
)

var delivery = caller(itemNone, req("head", kindHash), opt("outcome", kindString), opt("link", kindString))

var types = map[string]typeRule{
	"log.opened":   {item: itemNone, fields: []field{req("format", kindUint, "1"), req("round", kindString), req("version", kindString)}},
	"log.repaired": {item: itemNone, fields: []field{req("removed_bytes", kindUint)}},

	"item.added": caller(itemNew, req("title", kindString), req("kind", kindEnum, kinds...), opt("feature", kindString),
		req("worktrees", kindWorktrees), req("source", kindString), opt("scope", kindString)),
	"item.assigned": caller(itemRequiredOrRound, req("to", kindAgent), req("step", kindEnum, stepNames()...),
		opt("on", kindEnum, subjects...), opt("commits", kindCommits)),
	"item.dropped": caller(itemRequired),

	"step.done": caller(itemRequiredOrRound, req("step", kindEnum, stepNames()...), opt("commits", kindCommits)),
	"step.blocked": caller(itemRequiredOrRound, req("step", kindEnum, stepNames()...), req("reason", kindString),
		opt("unblocker", kindString)),
	"step.paused": caller(itemRequiredOrRound, req("step", kindEnum, stepNames()...), opt("commits", kindCommits)),

	"note": caller(itemOptional, opt("section", kindEnum, sections...)),

	"review.round": caller(itemRequiredOrRound, req("round", kindUint), opt("delta", kindBool), req("on", kindEnum, subjects...),
		req("commits", kindCommits), req("findings", kindFindings), opt("closes", kindStrings), system("counts", kindCounts)),
	"finding.closed": caller(itemRequiredOrRound, req("finding", kindString), opt("commits", kindCommits)),
	"finding.left": caller(itemRequiredOrRound, req("finding", kindString), req("reason", kindString),
		opt("question", kindUint)),

	"question.asked": caller(itemOptional, req("audience", kindEnum, people...), req("blocking", kindBool),
		req("question", kindString), opt("options", kindStrings), opt("recommended", kindString), opt("reason", kindString),
		opt("risk", kindString), opt("waiting", kindString), opt("default", kindString), system("number", kindUint)),
	"question.answered": caller(itemNone, req("number", kindUint), req("answer", kindString), req("by", kindEnum, people...),
		opt("changed", kindBool)),
	"decision": caller(itemOptional, req("decision", kindString), req("by", kindEnum, people...)),

	"approval": caller(itemRequired, req("feature", kindString), req("phase", kindEnum, phases...),
		req("commits", kindCommits), req("walden", kindString)),
	"merge.requested": caller(itemRequired, req("repo", kindString), req("branch", kindString), req("commit", kindHash),
		req("against", kindHash), opt("tree", kindTree), opt("conflicts", kindStrings)),
	"merge.done": caller(itemRequired, req("repo", kindString), req("commit", kindHash), req("tree", kindTree),
		req("as_predicted", kindBool)),

	"lock.run": caller(itemOptional, req("resource", kindString), req("waited_ms", kindUint), req("held_ms", kindUint),
		req("exit", kindInt)),
	"lock.incident": caller(itemOptional, req("resource", kindString), req("incident", kindString)),

	"delivery.preflight": delivery,
	"delivery.pushed":    delivery,
	"delivery.opened":    delivery,
	"delivery.ci":        delivery,
	"delivery.merged":    delivery,

	"agent.started": caller(itemNone, req("name", kindAgent), req("role", kindString), req("cli", kindString),
		req("model", kindString), req("pane", kindString)),
	"agent.stopped": caller(itemNone, req("name", kindAgent)),

	"round.hold":   caller(itemNone),
	"round.resume": caller(itemNone),
	"round.closed": caller(itemNone),

	"signal": caller(itemOptional, req("fact", kindString), req("source", kindString)),
}

// The phase words of an item.
const (
	phaseQueued         = "queued"
	phasePreparation    = "preparation"
	phaseReproduction   = "reproduction"
	phaseSpec           = "spec"
	phaseRound0         = "round 0"
	phaseImplementation = "implementation"
	phaseReview         = "review"
	phaseReady          = "ready"
	phaseIntegrated     = "integrated"
	phaseDelivered      = "delivered"
	phaseDropped        = "dropped"
)

type stepRule struct {
	name string
	// The phase an item has with this step. Empty for the round steps, which
	// belong to no item, and for fixes, which follows the last review round.
	phase  string
	review bool // closed by a review.round, never by a step.done
	round  bool // a step of the round, with no item
}

var steps = []stepRule{
	{name: "preparation", phase: phasePreparation},
	{name: "reproduction", phase: phaseReproduction},
	{name: "requirements", phase: phaseSpec},
	{name: "design", phase: phaseSpec},
	{name: "tasks", phase: phaseSpec},
	{name: "spec", phase: phaseSpec},
	{name: "round0", phase: phaseRound0, review: true},
	{name: "fixes"},
	{name: "implementation", phase: phaseImplementation},
	{name: "review", phase: phaseReview, review: true},
	{name: "delta", phase: phaseReview, review: true},
	{name: "integration", round: true},
	{name: "test", round: true},
	{name: "verify", round: true},
}

func stepNames() []string {
	names := make([]string, len(steps))
	for i, s := range steps {
		names[i] = s.name
	}
	return names
}

func stepNamed(name string) stepRule {
	for _, s := range steps {
		if s.name == name {
			return s
		}
	}
	return stepRule{}
}
