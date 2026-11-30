#!/usr/bin/env bash
# session-costs.test.sh — bin/session-costs.py reads what each agent used from the sessions
# that its CLI keeps: pi's and Claude Code's, in one table, for a team that runs on both.
#
# The sessions are written here, in the shape each CLI gives them. So this proves what the
# script does with such files, not that the CLIs still write them that way.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory

# Where each CLI keeps the sessions started in the factory folder. pi turns each "/" of the
# path into "-"; Claude Code turns every character that is not a letter or a digit into "-",
# and the path of a scratch factory has a dot.
PI="$SCRATCH/pi/--$(printf '%s' "${F#/}" | tr '/' '-')--"
CLAUDE="$SCRATCH/claude/$(printf '%s' "$F" | sed 's/[^A-Za-z0-9-]/-/g')"
# Times are printed in local time: the tests fix the zone.
costs() {
  TZ=UTC "$F/bin/session-costs.py" --pi-sessions "$SCRATCH/pi" --claude-projects "$SCRATCH/claude" "$@" \
    > "$SCRATCH/costs.out" 2>&1
}
# row <first cell>: that row of the table.
row() { grep -E "^\| $1 \|" "$SCRATCH/costs.out"; }

costs
expect_eq "with no session of either CLI it fails" "$?" "1"
expect_grep "and names the folder where it looked for pi's" "$PI" "$SCRATCH/costs.out"
expect_grep "and the one where it looked for Claude Code's" "$CLAUDE" "$SCRATCH/costs.out"

# pi: one agent, two sessions. A session of pi carries the cost that pi estimated.
mkdir -p "$PI"
cat > "$PI/2026-11-20_p1.jsonl" <<'EOF'
{"type":"session","id":"p1","timestamp":"2026-11-20T10:00:00.000Z","cwd":"/factory"}
{"type":"session_info","name":"t-implementer"}
{"type":"model_change","modelId":"big","timestamp":"2026-11-20T10:00:01.000Z"}
{"type":"message","timestamp":"2026-11-20T10:04:00.000Z","message":{"role":"user","content":[]}}
{"type":"message","timestamp":"2026-11-20T10:05:00.000Z","message":{"role":"assistant","usage":{"input":100000,"output":1000000,"cacheRead":5000000,"cacheWrite":200000,"cost":{"total":1.5}},"content":[{"type":"toolCall"},{"type":"text"}]}}
{"type":"compaction","timestamp":"2026-11-20T11:00:00.000Z"}
{"type":"message","timestamp":"2026-11-20T12:00:00.000Z","message":{"role":"assistant","usage":{"input":50000,"output":2000000,"cacheRead":0,"cacheWrite":0,"cost":{"total":2.5}},"content":[{"type":"toolCall"},{"type":"toolCall"}]}}
EOF
cat > "$PI/2026-11-21_p2.jsonl" <<'EOF'
{"type":"session","id":"p2","timestamp":"2026-11-21T08:59:00.000Z","cwd":"/factory"}
{"type":"session_info","name":"t-implementer"}
{"type":"model_change","modelId":"big","timestamp":"2026-11-21T08:59:01.000Z"}
{"type":"message","timestamp":"2026-11-21T09:00:00.000Z","message":{"role":"assistant","usage":{"input":0,"output":500000,"cacheRead":1000000,"cacheWrite":0,"cost":{"total":0.25}},"content":[]}}
EOF

costs --claude-projects "$SCRATCH/nothing-here"
expect_eq "a team on pi alone gets its table" "$?" "0"
expect_eq "one row per agent, with its sessions summed" "$(row t-implementer)" \
  "| t-implementer | pi | big | 2 | 2026-11-20 10:05 | 2026-11-21 09:00 | 3 | 3 | 3.50M | 0.20M | 6.00M | 0.15M | 1 | 4.25 |"

# Claude Code: one agent with a session that ended, a sub-agent of that session, and a
# session still open; and a session that nobody named. A response is written once per block
# of its content, each time with the usage of the whole response. Claude Code writes what a
# session cost when the session ends.
mkdir -p "$CLAUDE/s1/subagents"
cat > "$CLAUDE/s1.jsonl" <<'EOF'
{"type":"agent-name","agentName":"t-reviewer","sessionId":"s1"}
{"type":"user","timestamp":"2026-11-20T10:59:00.000Z","message":{"role":"user","content":"go"}}
{"type":"assistant","timestamp":"2026-11-20T11:00:00.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"text","text":"x"}]}}
{"type":"assistant","timestamp":"2026-11-20T11:00:01.000Z","message":{"id":"m1","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":300000,"cache_creation_input_tokens":400000,"cache_read_input_tokens":9000000},"content":[{"type":"tool_use","name":"Bash"}]}}
{"type":"system","subtype":"compact_boundary","timestamp":"2026-11-20T11:30:00.000Z"}
{"type":"assistant","timestamp":"2026-11-20T13:00:00.000Z","message":{"id":"m2","model":"claude-big","usage":{"input_tokens":10000,"output_tokens":700000,"cache_creation_input_tokens":0,"cache_read_input_tokens":1000000},"content":[{"type":"tool_use","name":"Read"},{"type":"tool_use","name":"Bash"}]}}
{"type":"assistant","timestamp":"2026-11-20T13:05:00.000Z","message":{"id":"m0","model":"<synthetic>","usage":{"input_tokens":0,"output_tokens":0},"content":[{"type":"text","text":"limit"}]}}
{"type":"cost-state","sessionId":"s1","totalCostUSD":4.0}
EOF
cat > "$CLAUDE/s1/subagents/agent-a1.jsonl" <<'EOF'
{"type":"assistant","timestamp":"2026-11-20T12:00:00.000Z","isSidechain":true,"message":{"id":"m9","model":"claude-small","usage":{"input_tokens":0,"output_tokens":50000,"cache_creation_input_tokens":0,"cache_read_input_tokens":100000},"content":[{"type":"text","text":"x"}]}}
EOF
cat > "$CLAUDE/s2.jsonl" <<'EOF'
{"type":"agent-name","agentName":"t-reviewer","sessionId":"s2"}
{"type":"assistant","timestamp":"2026-11-20T14:00:00.000Z","message":{"id":"m3","model":"claude-big","usage":{"input_tokens":0,"output_tokens":500000,"cache_creation_input_tokens":100000,"cache_read_input_tokens":2000000},"content":[{"type":"tool_use","name":"Bash"}]}}
EOF
cat > "$CLAUDE/feedc0de-1111-2222-3333-444455556666.jsonl" <<'EOF'
{"type":"assistant","timestamp":"2026-11-19T08:00:00.000Z","message":{"id":"m7","model":"claude-big","usage":{"input_tokens":0,"output_tokens":100000,"cache_creation_input_tokens":0,"cache_read_input_tokens":0},"content":[]}}
{"type":"cost-state","sessionId":"feedc0de","totalCostUSD":0.5}
EOF

costs --pi-sessions "$SCRATCH/nothing-here"
expect_eq "a team on Claude Code alone gets its table" "$?" "0"
expect_eq "a path with a dot is found in Claude Code's folder, and pi has no row" \
  "$(row t-reviewer | wc -l | tr -d ' ')$(row t-implementer | wc -l | tr -d ' ')" "10"

costs
expect_eq "a team on both CLIs gets one table" "$?" "0"
expect_eq "the row of the agent on pi is the same" "$(row t-implementer)" \
  "| t-implementer | pi | big | 2 | 2026-11-20 10:05 | 2026-11-21 09:00 | 3 | 3 | 3.50M | 0.20M | 6.00M | 0.15M | 1 | 4.25 |"
# Four responses: m1 once though it has two lines, m2, the sub-agent's m9, and m3. The
# message that Claude Code wrote itself (model <synthetic>) is not one.
expect_eq "the agent on Claude Code: each response once, its sub-agent with it, the open session without a cost" \
  "$(row t-reviewer)" \
  "| t-reviewer | claude | claude-big, claude-small | 2 | 2026-11-20 11:00 | 2026-11-20 14:00 | 4 | 4 | 1.55M | 0.50M | 12.10M | 0.02M | 1 | 4.00 + |"
expect_eq "a session without a name is called by its file" "$(row feedc0de)" \
  "| feedc0de | claude | claude-big | 1 | 2026-11-19 08:00 | 2026-11-19 08:00 | 1 | 0 | 0.10M | 0.00M | 0.00M | 0.00M | 0 | 0.50 |"
expect_eq "the total sums both CLIs, and says that a cost is missing" "$(row Total)" \
  "| Total | | | 5 | 2026-11-19 08:00 | 2026-11-21 09:00 | 8 | 7 | 5.15M | 0.70M | 18.10M | 0.17M | 2 | 8.75 + |"
expect_eq "the agent that wrote most comes first" "$(sed -n 3p "$SCRATCH/costs.out" | cut -d'|' -f2)" " t-implementer "
expect_grep "a line says what the + means" '^\+ .*Claude Code' "$SCRATCH/costs.out"

# From a time on: what the agents used since the last integration.
costs --since "2026-11-20 12:30"
expect_eq "--since is accepted" "$?" "0"
expect_eq "pi: only the responses from that time on, with their cost" "$(row t-implementer)" \
  "| t-implementer | pi | big | 1 | 2026-11-21 09:00 | 2026-11-21 09:00 | 1 | 0 | 0.50M | 0.00M | 1.00M | 0.00M | 0 | 0.25 |"
expect_eq "Claude Code: the same, and no cost for a session that started before" "$(row t-reviewer)" \
  "| t-reviewer | claude | claude-big | 2 | 2026-11-20 13:00 | 2026-11-20 14:00 | 2 | 3 | 1.20M | 0.10M | 3.00M | 0.01M | 0 | ? |"
expect_eq "a session that ended before that time has no row" "$(row feedc0de)" ""
expect_eq "the total covers that time only" "$(row Total)" \
  "| Total | | | 3 | 2026-11-20 13:00 | 2026-11-21 09:00 | 3 | 3 | 1.70M | 0.10M | 4.00M | 0.01M | 0 | 0.25 + |"

# A small round, or a short time: thousands, so that the table is not a column of zeros.
costs --since "2026-11-21 00:00"
expect_eq "under a million tokens of output the table counts in thousands" "$(row t-implementer)" \
  "| t-implementer | pi | big | 1 | 2026-11-21 09:00 | 2026-11-21 09:00 | 1 | 0 | 500.0K | 0.0K | 1000.0K | 0.0K | 0 | 0.25 |"
expect_grep "and says so" '^Tokens in thousands' "$SCRATCH/costs.out"

costs --since yesterday
expect_eq "a time it cannot read is refused" "$?" "2"
costs --help
expect_eq "--help prints the usage" "$?" "0"
expect_grep "with --since in it" '--since' "$SCRATCH/costs.out"

finish
