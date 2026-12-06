#!/usr/bin/env bash
# agents.test.sh — bin/agents.py brings the team back after a stop: one agent whose pane
# was lost, and the whole team after Herdr restarted. And it starts a team whose agents
# run on different CLIs, each with the arguments of its own.
#
# It runs against a stand-in for herdr that keeps tabs, panes and agents in a file. So it
# proves what agents.py does with the answers it expects from Herdr, not what Herdr does:
# that part needs a live check, with real panes.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory

FAKE="$SCRATCH/fake"; mkdir -p "$FAKE"
cat > "$FAKE/herdr" <<'EOF'
#!/usr/bin/env python3
"""A stand-in for herdr: tabs, panes and agents live in the file $FAKE_HERDR."""
import json, os, sys

path = os.environ["FAKE_HERDR"]
state = json.load(open(path)) if os.path.exists(path) else {"panes": {}, "agents": {}, "next": 1}
args = sys.argv[1:]

def option(name):
    return args[args.index(name) + 1] if name in args else None

def new_pane(tab, width, height):
    pane = "p%d" % state["next"]
    state["next"] += 1
    state["panes"][pane] = {"tab": tab, "width": width, "height": height}
    return pane

def answer(result=None, code=0):
    json.dump(state, open(path, "w"))
    if result is not None:
        print(json.dumps({"result": result}))
    sys.exit(code)

command = " ".join(args[:2])
if command == "agent list":
    answer({"agents": [{"name": name, "pane_id": agent["pane"], "agent_status": agent["status"]}
                       for name, agent in sorted(state["agents"].items())]})
if command == "tab create":
    tab = "t%d" % state["next"]
    state["next"] += 1
    answer({"tab": {"tab_id": tab}, "root_pane": {"pane_id": new_pane(tab, 240, 60)}})
if command == "pane layout":
    pane = state["panes"].get(option("--pane"))
    if pane is None:
        answer(code=1)
    answer({"layout": {"panes": [{"pane_id": name, "rect": {"width": other["width"], "height": other["height"]}}
                                 for name, other in sorted(state["panes"].items()) if other["tab"] == pane["tab"]]}})
if command == "pane split":
    pane = state["panes"].get(option("--pane"))
    if pane is None:
        answer(code=1)
    side = "width" if option("--direction") == "right" else "height"
    pane[side] //= 2
    answer({"pane": {"pane_id": new_pane(pane["tab"], pane["width"], pane["height"])}})
if command == "agent start":
    name, pane = args[2], option("--pane")
    if name in state["agents"] or pane not in state["panes"]:
        answer(code=1)            # a name is unique in a session
    state["agents"][name] = {"pane": pane, "status": "idle"}
    answer({})
if command == "pane close":
    pane = args[2]
    state["panes"].pop(pane, None)
    state["agents"] = {name: agent for name, agent in state["agents"].items() if agent["pane"] != pane}
    answer({})
# What a test does to the session, from outside.
if command == "test restart":     # Herdr restarted: every pane and every agent is gone
    state["panes"], state["agents"] = {}, {}
    answer({})
if command == "test lose":        # the pane of one agent was closed by hand
    pane = state["agents"][args[2]]["pane"]
    state["panes"].pop(pane, None)
    state["agents"].pop(args[2])
    answer({})
if command == "test stranger":    # another factory starts an agent with this name
    tab = "t%d" % state["next"]
    state["next"] += 1
    state["agents"][args[2]] = {"pane": new_pane(tab, 240, 60), "status": "working"}
    answer({})
answer(code=1)
EOF
chmod +x "$FAKE/herdr"
export FAKE_HERDR="$SCRATCH/herdr.json" HERDR_ENV=1 HERDR_WORKSPACE_ID=w1
PATH="$FAKE:$PATH"

# The rows of the template dictate the skills of each agent. agents.py looks for them where
# pi and Claude Code do, under the home folder: the tests have a home of their own.
export HOME="$SCRATCH/home"
unset CLAUDE_CONFIG_DIR
skill() {   # skill <folder of skills> <name>
  mkdir -p "$1/$2"
  printf -- '---\nname: %s\ndescription: A skill of the tests.\n---\n' "$2" > "$1/$2/SKILL.md"
}
for name in walden walden-testability; do
  skill "$HOME/.agents/skills" "$name"
  skill "$HOME/.claude/skills" "$name"
done
skill "$HOME/.claude/skills" herdr
skill "$HOME/.claude/skills" cloudflare
skill "$HOME/.pi/agent/skills" lane
# Claude Code also lists the skills it synchronises from the account, and the user's commands.
skill "$HOME/.claude/skills/synced/account_org" slides
mkdir -p "$HOME/.claude/commands" && echo "Do the thing." > "$HOME/.claude/commands/shipit.md"

# The template of the team leaves the model to the setup interview.
sed 's|<provider/model>|test/model|; s|<model>|test-model|' "$F/team.tsv" > "$F/team.tsv.new" && mv "$F/team.tsv.new" "$F/team.tsv"
agents() { "$F/bin/agents.py" "$@" > "$SCRATCH/agents.out" 2>&1; }
# running: the agents that agents.py counts as this factory's and alive, on one line.
# The fifth column of its list is the state: one of Herdr's words when the agent is ours.
running() {
  "$F/bin/agents.py" list | awk 'NR > 1 && ($5 == "idle" || $5 == "working" || $5 == "blocked" || $5 == "done") { printf "%s ", $1 }'
}
TEAM="t-orchestrator t-spec t-implementer t-implementer2 t-reviewer "

agents up --dry-run
expect_grep "the template gives the orchestrator on pi the herdr skill and no other" \
  "agent start t-orchestrator --kind pi .* --no-skills --skill $HOME/.claude/skills/herdr\$" "$SCRATCH/agents.out"
expect_grep "and the spec writer the two Walden skills, from where pi finds them" \
  "agent start t-spec --kind pi .* --no-skills --skill $HOME/.agents/skills/walden --skill $HOME/.agents/skills/walden-testability\$" "$SCRATCH/agents.out"
agents up
expect_eq "up starts the team" "$?" "0"
expect_eq "the five agents of team.tsv are in their panes" "$(running)" "$TEAM"
agents up
expect_eq "up refuses when the team is running" "$?" "1"
# shellcheck disable=SC2016  # the backticks are in the message of agents.py
expect_grep "and says how to add one agent" 'already running: .* Use `agents.py add NAME`' "$SCRATCH/agents.out"

# One pane was lost.
herdr test lose t-implementer2
expect_eq "an agent whose pane was lost is not running" "$(running)" "t-orchestrator t-spec t-implementer t-reviewer "
agents add implementer2
expect_eq "add brings it back, by its name without the prefix" "$?" "0"
expect_eq "the team is whole again" "$(running)" "$TEAM"
expect_grep "its row of team.tsv is still on" '^t-implementer2	implementer	' "$F/team.tsv"

# Herdr restarted: state/panes.tsv names panes that do not exist any more.
herdr test restart
expect_eq "after a restart of Herdr nobody is running" "$(running)" ""
agents up
expect_eq "up starts the team again, over the old state/panes.tsv" "$?" "0"
expect_eq "the five agents are in new panes" "$(running)" "$TEAM"

# Scaling still works after that.
agents add implementer3 --like implementer
expect_eq "add --like starts one more implementer" "$(running)" "${TEAM}t-implementer3 "
agents remove implementer3
expect_eq "remove closes its pane" "$(running)" "$TEAM"
expect_grep "and switches its row off" '^#off t-implementer3	implementer	' "$F/team.tsv"

# The template keeps one row off for Claude Code: the pane where the assistant reads the usage.
agents add usage --dry-run
expect_eq "the template's row for a monitor on Claude Code passes the checks" "$?" "0"
expect_grep "it runs on Claude Code, with the monitor role as a file" \
  "agent start t-usage --kind claude .* --append-system-prompt-file $F/roles/monitor.md" "$SCRATCH/agents.out"

# A name that another factory took while this one was down.
herdr test restart
herdr test stranger t-spec
agents up
expect_eq "up refuses a name that another agent of the session uses" "$?" "1"
expect_grep "and names it" 'already used by other agents of this Herdr session: t-spec' "$SCRATCH/agents.out"
expect_eq "and starts nobody" "$(running)" ""

# A team on two CLIs. Each row has its own kind, and each kind takes the role file its own
# way: pi reads a file after --append-system-prompt, Claude Code reads that as the text.
PI_ARGS='--name {name} --model test/model --append-system-prompt {role_file}'
CLAUDE_ARGS='--name {name} --model test-model --permission-mode auto --append-system-prompt-file {role_file}'
team() {   # team <name> <role> <kind> <arguments> ...: team.tsv with these rows only
  : > "$F/team.tsv"
  while [ $# -gt 0 ]; do
    printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" >> "$F/team.tsv"
    shift 4
  done
}
herdr test restart > /dev/null
team t-orchestrator orchestrator pi "$PI_ARGS" t-reviewer reviewer claude "$CLAUDE_ARGS"
agents up --dry-run
expect_eq "a team with pi and Claude Code passes the checks" "$?" "0"
expect_grep "the agent on pi gets its role with pi's option" \
  "agent start t-orchestrator --kind pi .* --append-system-prompt $F/roles/orchestrator.md" "$SCRATCH/agents.out"
expect_grep "the agent on Claude Code gets its role with Claude Code's option" \
  "agent start t-reviewer --kind claude .* --append-system-prompt-file $F/roles/reviewer.md" "$SCRATCH/agents.out"
agents up
expect_eq "up starts both" "$(running)" "t-orchestrator t-reviewer "
expect_eq "list shows the CLI of each" \
  "$("$F/bin/agents.py" list | awk 'NR > 1 { printf "%s=%s ", $1, $3 }')" "t-orchestrator=pi t-reviewer=claude "

# The wrong option for the kind would start an agent without its role, and say nothing.
herdr test restart > /dev/null
team t-reviewer reviewer claude '--name {name} --model test-model --append-system-prompt {role_file}'
agents up --dry-run
expect_eq "Claude Code with pi's option for the role is refused" "$?" "1"
expect_grep "and the message names the option that takes a file" \
  't-reviewer.*--append-system-prompt-file \{role_file\}' "$SCRATCH/agents.out"
agents up
expect_eq "up refuses it too, and starts nobody" "$?$(running)" "1"
team t-spec spec pi '--name {name} --model test/model --append-system-prompt-file {role_file}'
agents up --dry-run
expect_eq "pi with Claude Code's option for the role is refused" "$?" "1"
expect_grep "and the message names pi's option" 't-spec.*--append-system-prompt \{role_file\}' "$SCRATCH/agents.out"
team t-spec spec codex '--some-option {role_file}'
agents up --dry-run
expect_eq "a CLI that agents.py does not know keeps its arguments as they are" "$?" "0"

# Claude Code takes an agent's environment from a settings file. An agent copied with
# --like needs a file of its own, and without it would start with nothing set.
team t-reviewer reviewer claude "$CLAUDE_ARGS --settings {factory}/settings/{name}.json"
agents up --dry-run
expect_eq "a settings file that does not exist is refused" "$?" "1"
expect_grep "and the message names the file" "t-reviewer name $F/settings/t-reviewer.json" "$SCRATCH/agents.out"
mkdir -p "$F/settings"
echo '{}' > "$F/settings/t-reviewer.json"
agents up
expect_eq "with its settings file the agent starts" "$(running)" "t-reviewer "
cp "$F/team.tsv" "$SCRATCH/team.before"
agents add reviewer2 --like reviewer
expect_eq "add --like refuses a copy that has no settings file of its own" "$?" "1"
if cmp -s "$F/team.tsv" "$SCRATCH/team.before"; then pass "and leaves team.tsv as it was"
else fail "and leaves team.tsv as it was" "$(diff "$SCRATCH/team.before" "$F/team.tsv")"; fi
echo '{}' > "$F/settings/t-reviewer2.json"
agents add reviewer2 --like reviewer
expect_eq "with a settings file of its own the copy starts" "$(running)" "t-reviewer t-reviewer2 "
herdr test restart > /dev/null
team t-reviewer reviewer claude "$CLAUDE_ARGS --settings '{\"env\": {}}'"
agents up --dry-run
expect_eq "settings given as JSON in the row are not taken for a file" "$?" "0"

# The skills an agent may use are dictated in its row, in a column of their own. pi is told
# which to load. Claude Code is told which to hide, in a settings file that agents.py
# writes for the agent: every installed skill that the row does not name.
row() { printf '%s\t%s\t%s\t%s\t%s\n' "$@" > "$F/team.tsv"; }
overrides() { python3 -c 'import json, sys; print(json.dumps(json.load(open(sys.argv[1])), sort_keys=True))' "$1"; }
herdr test restart > /dev/null
rm -rf "$F/settings" "$F/state/settings"
row t-spec spec claude "walden, walden-testability" "$CLAUDE_ARGS"
agents up --dry-run
expect_eq "a Claude Code row with its skills passes the checks" "$?" "0"
expect_grep "the agent starts with a settings file written for it" \
  "agent start t-spec .* --settings $F/state/settings/t-spec.json" "$SCRATCH/agents.out"
expect_gone "a dry run writes no file" "$F/state/settings/t-spec.json"
agents up
expect_eq "the file hides every other installed skill, and only those" \
  "$(overrides "$F/state/settings/t-spec.json")" '{"skillOverrides": {"cloudflare": "off", "herdr": "off", "shipit": "off", "slides": "off"}}'

# A row that has settings of its own keeps them: one file reaches the agent, with both.
herdr test restart > /dev/null
mkdir -p "$F/settings"
echo '{"env": {"A": "1"}, "skillOverrides": {"herdr": "name-only"}}' > "$F/settings/t-spec.json"
row t-spec spec claude walden "$CLAUDE_ARGS --settings {factory}/settings/{name}.json"
agents up --dry-run
expect_eq "the agent gets one settings file, the one written for it" \
  "$(grep -o -- '--settings [^ ]*' "$SCRATCH/agents.out" | tr '\n' ' ')" "--settings $F/state/settings/t-spec.json "
agents up
expect_eq "it holds the operator's settings, and what they say of a skill wins" \
  "$(overrides "$F/state/settings/t-spec.json")" \
  '{"env": {"A": "1"}, "skillOverrides": {"cloudflare": "off", "herdr": "name-only", "shipit": "off", "slides": "off", "walden-testability": "off"}}'

row t-spec spec claude "walden, nowhere" "$CLAUDE_ARGS"
agents up --dry-run
expect_eq "a skill that Claude Code would not find is refused" "$?" "1"
expect_grep "and the message names it" 'the skill nowhere of t-spec is not installed for Claude Code' "$SCRATCH/agents.out"
row t-orchestrator orchestrator pi nowhere "$PI_ARGS"
agents up --dry-run
expect_eq "a skill that pi would not find is refused" "$?" "1"
expect_grep "and the message names it" 'the skill nowhere of t-orchestrator is not where pi looks' "$SCRATCH/agents.out"

row t-implementer implementer pi none "$PI_ARGS"
agents up --dry-run
expect_grep "none: pi loads no skill" 'agent start t-implementer .* --no-skills$' "$SCRATCH/agents.out"
row t-implementer implementer pi all "$PI_ARGS"
agents up --dry-run
expect_no_grep "all: the agent sees what its CLI finds, as a row without the column does" 'no-skills' "$SCRATCH/agents.out"
row t-spec spec codex walden '--some-option {role_file}'
agents up --dry-run
expect_eq "a list of skills for a CLI that agents.py does not know is refused" "$?" "1"

herdr test restart > /dev/null
row t-implementer implementer pi walden "$PI_ARGS"
agents up
agents add implementer2 --like implementer
expect_grep "add --like copies the skills with the row" '^t-implementer2	implementer	pi	walden	' "$F/team.tsv"

# Telemetry is on and bin/telemetry.py is gone: up says so once, in its own words, and starts the
# team. No line of it is a raw "[Errno 2] ..." from the log of an agent that started.
herdr test restart > /dev/null
rm -f "$F/bin/telemetry.py"
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 agents up
expect_eq "up with telemetry on and no bin/telemetry.py exits 0" "$?" "0"
expect_eq "and starts the two agents of team.tsv" "$(running)" "t-implementer t-implementer2 "
expect_no_grep "no raw Errno line" 'Errno' "$SCRATCH/agents.out"
expect_eq "one line says that the daemon did not start" "$(grep -c 'the telemetry daemon did not start (no bin/telemetry.py)' "$SCRATCH/agents.out")" "1"
expect_no_grep "no line of the log of an agent complains of the missing file" '^agents: telemetry: ' "$SCRATCH/agents.out"
# add and remove start no daemon: each prints once, clean, that the log could not be written.
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 agents add implementer3 --like implementer
expect_eq "add with telemetry on and no bin/telemetry.py exits 0" "$?" "0"
expect_eq "add prints agents: telemetry: no bin/telemetry.py once" "$(grep -c '^agents: telemetry: no bin/telemetry.py$' "$SCRATCH/agents.out")" "1"
expect_no_grep "add prints no raw Errno line" 'Errno' "$SCRATCH/agents.out"
OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:9 agents remove implementer3
expect_eq "remove with telemetry on and no bin/telemetry.py exits 0" "$?" "0"
expect_eq "remove prints agents: telemetry: no bin/telemetry.py once" "$(grep -c '^agents: telemetry: no bin/telemetry.py$' "$SCRATCH/agents.out")" "1"
expect_no_grep "remove prints no raw Errno line" 'Errno' "$SCRATCH/agents.out"

finish
