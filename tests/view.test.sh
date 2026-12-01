#!/usr/bin/env bash
# shellcheck disable=SC2016  # the backticks and the dollars are those of the boards and of the stand-ins
# view.test.sh — bin/view.py shows what bin/status.py knows in a page of the browser, for
# one factory or for several, and changes nothing. It listens on 127.0.0.1 alone, and what
# comes from a board is text in the page, never markup.
#
# The operator's answers are the critical path of a round. In one round the whole team
# waited twelve hours, and then nineteen, on a request that only the board had.
# shellcheck disable=SC1091
. "$(dirname "$0")/lib.sh"
new_factory
if [ ! -f "$F/bin/view.py" ]; then
  printf 'skip  this tree has no view.py\n'
  finish
fi
cp "$F/board/STATUS.md" "$SCRATCH/STATUS.template"
VIEW_PID=""; URL=""

# view <command...>: a view in the background. Sets URL once it has printed its address, and
# fails when it ended without one. A reading is never kept, so that each request reads again.
view() {
  : > "$SCRATCH/view.out"
  FACTORY_VIEW_KEEP=0 "$@" > "$SCRATCH/view.out" 2> "$SCRATCH/view.err" &
  VIEW_PID=$!; BG_PIDS="$BG_PIDS $VIEW_PID"
  local n=0
  while ! grep -q '^view: http://' "$SCRATCH/view.out" 2> /dev/null; do
    n=$((n + 1))
    if [ "$n" -gt 400 ] || ! kill -0 "$VIEW_PID" 2> /dev/null; then return 1; fi
    sleep 0.05
  done
  URL=$(sed -n 's|^view: \(http://[^ ]*\).*|\1|p' "$SCRATCH/view.out")
}
# stop: end the view with a signal, as a pane that is closed does. Its status is in $STOPPED.
# A view that does not end in ten seconds is killed, and its status is "it did not stop": a
# test waits for what must happen, and never without an end.
stop() {
  local n=0
  kill "$VIEW_PID" 2> /dev/null
  while kill -0 "$VIEW_PID" 2> /dev/null; do
    n=$((n + 1))
    if [ "$n" -gt 200 ]; then kill -KILL "$VIEW_PID" 2> /dev/null; wait "$VIEW_PID" 2> /dev/null; STOPPED="it did not stop"; return; fi
    sleep 0.05
  done
  wait "$VIEW_PID" 2> /dev/null; STOPPED=$?
}
# get <path> [<method> [<host>]]: an answer of the view. Its status is in $SCRATCH/code, its
# headers in $SCRATCH/head and its body in $SCRATCH/body.
get() {
  python3 - "$URL" "$SCRATCH" "$1" "${2:-GET}" "${3:-}" <<'PY'
import http.client, sys, urllib.parse
url, scratch, path, method, host = sys.argv[1:6]
where = urllib.parse.urlsplit(url)
connection = http.client.HTTPConnection(where.hostname, where.port, timeout=120)
connection.request(method, path, headers={"Host": host} if host else {})
answer = connection.getresponse()
body = answer.read()
open(scratch + "/code", "w").write("%d\n" % answer.status)
open(scratch + "/head", "w").write("".join("%s: %s\n" % pair for pair in answer.getheaders()))
open(scratch + "/body", "wb").write(body)
PY
}
code() { cat "$SCRATCH/code"; }
# policy_is_of_the_page: whether the style and the script that the policy of the last answer
# names by their digest are the ones that its page has.
policy_is_of_the_page() {
  python3 - "$SCRATCH/head" "$SCRATCH/body" <<'PY'
import base64, hashlib, re, sys
head, body = open(sys.argv[1], encoding="utf-8").read(), open(sys.argv[2], encoding="utf-8").read()
def digest(text):
    return "'sha256-%s'" % base64.b64encode(hashlib.sha256(text.encode("utf-8")).digest()).decode("ascii")
style = re.search(r"<style>(.*?)</style>", body, re.S).group(1)
script = re.search(r"<script>(.*?)</script>", body, re.S).group(1)
policy = re.search(r"(?m)^Content-Security-Policy: (.*)$", head).group(1)
print("style-src %s;" % digest(style) in policy, "script-src %s;" % digest(script) in policy)
PY
}
# has <name> <text>: the body has that text, as it is.
has() { if grep -q -F -- "$2" "$SCRATCH/body"; then pass "$1"; else fail "$1" "the page has no: $2"; fi; }
has_not() { if grep -q -F -- "$2" "$SCRATCH/body"; then fail "$1" "the page has: $2"; else pass "$1"; fi; }
# of_page <python expression of `body`>: something of the page that a pattern cannot say.
of_page() { python3 -c 'import re, sys; body = open(sys.argv[1], encoding="utf-8").read(); print(eval(sys.argv[2]))' "$SCRATCH/body" "$1" 2>&1; }
json() { json_of "$SCRATCH/body" "$1"; }
# after_the_headers <method> <path>: how many bytes the view sends after the headers of its
# answer, read from the socket itself: a client that knows HEAD would not read them.
after_the_headers() {
  python3 - "$URL" "$1" "$2" <<'PY'
import socket, sys, urllib.parse
where = urllib.parse.urlsplit(sys.argv[1])
with socket.create_connection((where.hostname, where.port), timeout=60) as line:
    line.sendall(("%s %s HTTP/1.0\r\nHost: %s\r\n\r\n" % (sys.argv[2], sys.argv[3], where.netloc)).encode("ascii"))
    answer = b""
    while True:
        part = line.recv(65536)
        if not part:
            break
        answer += part
print(len(answer.split(b"\r\n\r\n", 1)[1]) if b"\r\n\r\n" in answer else "no headers")
PY
}
# elsewhere <port>: whether that port answers at an address of this machine that is not
# 127.0.0.1: "refused", "answered", or "no other address" on a machine that has none.
elsewhere() {
  python3 - "$1" <<'PY'
import socket, sys
try:
    probe = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    probe.connect(("192.0.2.1", 9))  # no packet leaves: the socket only learns which address it would use
    address = probe.getsockname()[0]
    probe.close()
except OSError:
    address = ""
if not address or address.startswith("127."):
    print("no other address")
    sys.exit(0)
try:
    socket.create_connection((address, int(sys.argv[1])), timeout=3).close()
    print("answered")
except OSError:
    print("refused")
PY
}
ago() { python3 -c 'import datetime, sys; print((datetime.datetime.now() - datetime.timedelta(minutes=int(sys.argv[1]))).strftime("%Y-%m-%d %H:%M"))' "$1"; }
log() { printf -- '- %s — %s\n' "$1" "$2" >> "$F/board/STATUS.md"; }
sums() { (cd "$1" && find . -type f ! -path './bin/__pycache__/*' -exec cksum {} + | LC_ALL=C sort -k 3); }

# --- A factory worth looking at -------------------------------------------------------------------
# Seven items from the queue to the delivery, two questions that wait on the operator, two
# choices taken by default, a lock that is held and a resource that was left dirty. A text
# of the board that looks like markup: an item, a question and an event have one.

asked=$(ago 134)
printf '%s\n' \
  '| 1 | A | `cart-totals` (Walden: cart-totals) | delivered (PR #12) | — | |' \
  '| 2 | B | `checkout` | integrated — @4be91c2; verify passed | t-implementer | the final verify, then the OK of the operator |' \
  '| 3 | C | `guest-orders` | review — round 2 | t-reviewer | the fix of finding 2.1 |' \
  '| 4 | D | `stock-alerts` | implementation — task 3 of 5 | t-implementer2 | |' \
  '| 5 | E | `invoice-pdf` | round 0 — <b>the design</b> is read | t-reviewer | the answer to question 7 |' \
  '| 6 | F | `returns` | spec | t-spec | |' \
  '| 7 | G | `gift-cards` | queued | | D |' \
  '| 8 | H | `wishlist` | somewhere that is no phase | | |' > "$SCRATCH/rows"
awk -v rows="$SCRATCH/rows" \
  -v first="- **7** ($asked, E) — Which tax rule for an invoice? Options: A reverse charge; B by the VAT number. Recommended: B. Risk: <script>alert(1)</script> & \"an invoice\" issued again. Waiting behind it: E" \
  -v second="- **8** (2031-01-01 10:00, C) — A question that is dated after now. Options: A; B. Recommended: A" \
  -v chosen="- **5** ($(ago 3270), D) — Which threshold? Decided by default: 5 pieces, because the plan has it. Risk: none" '
  { print }
  /^\| --- / && !done { while ((getline row < rows) > 0) print row; done = 1 }
  /^### Blocking/ { print ""; print first; print second }
  /^### Non-blocking/ { print ""; print chosen }' "$SCRATCH/STATUS.template" > "$F/board/STATUS.md"
log "$(ago 150)" "A ready; first integration green"
log "$asked" "question 7 written: <i>E</i> waits for the operator"
mkdir -p "$LOCKS/e2e.lock"
echo "$$ 2026-11-20T18:00:00 $F/wt/app/checkout pnpm e2e" > "$LOCKS/e2e.lock/owner"
echo "left by 4242 at 2026-11-20T17:00:00: the stack was not put back" > "$LOCKS/db.dirty"
sums "$F" > "$SCRATCH/before.sums"

# --- The page -----------------------------------------------------------------------------------------

if ! view env -u HERDR_ENV "$F/bin/view.py" --port 0; then
  fail "bin/view.py starts, and prints its address" "$(cat "$SCRATCH/view.out" "$SCRATCH/view.err")"
  finish
fi
pass "bin/view.py starts, and prints its address"
expect_grep "the address is on 127.0.0.1, and the line says how to stop it" \
  '^view: http://127\.0\.0\.1:[0-9]+/  \(1 factory folder\(s\), read again every 20 s; Ctrl-C stops it\)$' "$SCRATCH/view.out"
get /
expect_eq "the page is there" "$(code)" "200"
expect_grep "it is a page of HTML, in UTF-8" '^Content-Type: text/html; charset=utf-8$' "$SCRATCH/head"
has "it has the name of the round" '<h2 id="f0">test round</h2>'
has "and the folder of the factory, with ~ where the home is" "<p class=\"folder\">$(printf '%s' "$F" | sed "s|^${HOME%/}/|~/|")</p>"
expect_eq "the title starts with the number of questions that wait on the operator: the tab of the browser shows it" \
  "$(of_page 're.search(r"<title>(.*?)</title>", body).group(1)')" "(2) test round — factory view"
has "the lamp says that the factory waits on the operator" '<section class="factory is-waiting" aria-labelledby="f0">'
has "in words too, for whoever does not see its colour" '<p class="lampword">waiting on you</p>'
has "it counts the questions" '<li class="count hot"><b>2</b>waiting on you</li>'
has "what needs attention" '<li class="count bad"><b>1</b>need attention</li>'
has "the items that are not ready yet" '<b>6<small>/8</small></b>items open'
has "and the agents, which outside Herdr it cannot ask about" '<b>?<small>/5</small></b>agents working'
has "it says where to run it to know" 'Herdr could not be asked what the agents are doing'
expect_eq "a question has its number, its item, for how long it has waited and when it was asked" \
  "$(grep -c -E "<p class=\"qhead\"><b>7</b><span>E</span><span class=\"age\">waiting for 2 h 1[45] min</span><span>asked $asked</span></p>" "$SCRATCH/body")" "1"
has "and its text" 'Which tax rule for an invoice? Options: A reverse charge; B by the VAT number. Recommended: B.'
has "a question that is dated after now has no age" '<p class="qhead"><b>8</b><span>C</span><span>asked 2031-01-01 10:00</span></p>'
has "a text of the board that looks like markup is text in the page" 'Risk: &lt;script&gt;alert(1)&lt;/script&gt; &amp; &quot;an invoice&quot; issued again.'
has_not "and no script of the board is in it" '<script>alert(1)'
expect_eq "the page has one script, its own" "$(of_page 'len(re.findall(r"<script", body))')" "1"
has "the detail of an item is text too" 'round 0</span></td><td data-label="Holder">t-reviewer</td><td data-label="Waiting for">the answer to question 7</td><td data-label="Detail">&lt;b&gt;the design&lt;/b&gt; is read</td>'
has "and so is an event, which has its time without the year" "<li><time>${asked#*-}</time>question 7 written: &lt;i&gt;E&lt;/i&gt; waits for the operator</li>"
has "what needs attention is there, as bin/status.py says it" '<ul class="alerts"><li>db was left dirty: nobody can use it until `bin/with-lock.sh db --recover`'
expect_eq "the items that are not over come first, the nearest to its delivery at the top, then those that are over" \
  "$(of_page '" ".join(re.findall(r"<tr class=\"[a-z]+\"><td><b>([A-Z])</b>", body))')" "B C D E F G H A"
has "an item has its step, who holds it and what it waits for" '<tr class="held"><td><b>B</b><small>checkout</small></td><td><span class="step">integrated</span></td><td data-label="Holder">t-implementer</td><td data-label="Waiting for">the final verify, then the OK of the operator</td><td data-label="Detail">@4be91c2; verify passed</td></tr>'
has "an item that is over is marked as such" '<tr class="over"><td><b>A</b><small>cart-totals (Walden: cart-totals)</small></td><td><span class="step">delivered</span></td>'
has "an item whose phase is none of the template has a question mark for its step, and its phase as the detail" '<td><span class="step">?</span></td><td data-label="Holder"></td><td data-label="Waiting for"></td><td data-label="Detail">somewhere that is no phase</td>'
has "a lock says who holds it" "<li><b>e2e</b> <em>held by this factory</em><code>$$ 2026-11-20T18:00:00 $F/wt/app/checkout pnpm e2e</code></li>"
has "and a resource that was left dirty says so" '<li class="dirty"><b>db</b> <em>left dirty</em><code>left by 4242 at 2026-11-20T17:00:00: the stack was not put back</code></li>'
has "the choices that were taken by default are there, closed until somebody opens them" '<details id="f0-others"><summary>Not blocking, or decided by default (1)</summary><ol class="questions quiet">'
expect_eq "one of them, asked days ago, says for how many" "$(grep -c -E '<b>5</b><span>D</span><span class="age">waiting for 2 d 6 h</span>' "$SCRATCH/body")" "1"
has "the page says that it changes nothing" 'it changes nothing'
has "it reads itself again, every twenty seconds" '<html lang="en" data-every="20">'
has "also in a browser that runs no script" '<noscript><meta http-equiv="refresh" content="20"></noscript>'
has "and it has what tells the operator that it could not" '<p class="stale" id="stale" role="alert" hidden>'

# --- What the page may run, and who may ask ----------------------------------------------------

expect_grep "nothing of another place can run in the page, or be loaded by it" "^Content-Security-Policy: default-src 'none'; style-src 'sha256-[A-Za-z0-9+/=]+'; script-src 'sha256-[A-Za-z0-9+/=]+'; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'\$" "$SCRATCH/head"
expect_eq "the style and the script that the policy lets through are those of the page, to the byte" "$(policy_is_of_the_page)" "True True"
expect_grep "the answer is not kept by a browser" '^Cache-Control: no-store$' "$SCRATCH/head"
expect_grep "and is taken for what it says it is" '^X-Content-Type-Options: nosniff$' "$SCRATCH/head"
expect_no_grep "the answer does not say which Python serves it" '^Server: .*Python' "$SCRATCH/head"
port=${URL##*:}; port=${port%/}
case "$(elsewhere "$port")" in
  refused) pass "it listens on 127.0.0.1 alone: the other address of this machine does not answer" ;;
  "no other address") printf 'skip  this machine has no address but 127.0.0.1: where the view listens cannot be seen\n' ;;
  *) fail "it listens on 127.0.0.1 alone: the other address of this machine does not answer" "port $port answers there" ;;
esac
get / GET "localhost:$port"
expect_eq "the page answers to the name localhost too" "$(code)" "200"
get / GET "factory.example:$port"
expect_eq "a request that names another host is refused: a page of another site cannot read this one" "$(code)" "403"
has_not "and gets nothing of the factory" 'test round'
get / GET "127.0.0.1:1"
expect_eq "so is one that names another port" "$(code)" "403"
get /status.json GET "factory.example:$port"
expect_eq "the data is refused in the same way" "$(code)" "403"
get / POST
expect_eq "the view answers GET alone: a POST is refused" "$(code)" "405"
get / DELETE
expect_eq "and so is a DELETE" "$(code)" "405"
get / HEAD
expect_eq "HEAD is answered" "$(code)" "200"
expect_eq "with the headers of the page, and no byte after them" "$(after_the_headers HEAD /)" "0"
get /board/STATUS.md
expect_eq "a file of the factory is not served" "$(code)" "404"
get /../factory.env
expect_eq "nor is one that a path with dots would reach" "$(code)" "404"
get "/?anything=1"
expect_eq "what follows a question mark is not read" "$(code)" "200"

# --- The same reading as data ---------------------------------------------------------------------

get /status.json
expect_eq "/status.json is there" "$(code)" "200"
expect_grep "it is JSON" '^Content-Type: application/json$' "$SCRATCH/head"
expect_eq "it is a list with an entry for each folder: the folder, and what status.py --json printed" \
  "$(json '[len(d), sorted(d[0]), d[0]["folder"], d[0]["data"]["format"], d[0]["data"]["round"]]')" "[1, [\"data\", \"folder\"], \"$F\", 1, \"test round\"]"
expect_eq "with the questions as the page shows them" "$(json '[q["number"] for q in d[0]["data"]["waiting"]["blocking"]]')" '["7", "8"]'

# --- It changes nothing ------------------------------------------------------------------------------

expect_eq "after all these requests the folder of the factory is as it was, file by file" "$(sums "$F")" "$(cat "$SCRATCH/before.sums")"

# --- It reads again ----------------------------------------------------------------------------------

awk '{ print } /^### Blocking/ { print ""; print "- **9** (2026-11-20 10:00, D) — A question that was written while the page was open. Options: A; B. Recommended: A" }' \
  "$F/board/STATUS.md" > "$SCRATCH/STATUS.new" && cp "$SCRATCH/STATUS.new" "$F/board/STATUS.md"
get /
expect_eq "a question that is written later is in the next reading" "$(of_page 're.search(r"<title>(.*?)</title>", body).group(1)')" "(3) test round — factory view"

# --- It stops when it is told --------------------------------------------------------------------------

stop
expect_eq "a signal ends it, and it ends well" "$STOPPED" "0"
if view env -u HERDR_ENV "$F/bin/view.py" --port "$port" --every 7; then pass "its port is free again: a view starts on it"
else fail "its port is free again: a view starts on it" "$(cat "$SCRATCH/view.err")"; fi
expect_grep "--every says how often the page reads itself again" 'read again every 7 s' "$SCRATCH/view.out"
get /
has "and the page has it" '<html lang="en" data-every="7">'
has "for a browser without scripts too" '<noscript><meta http-equiv="refresh" content="7"></noscript>'
env -u HERDR_ENV "$F/bin/view.py" --port "$port" > "$SCRATCH/second.out" 2>&1
expect_eq "a second view on a port that is taken does not start" "$?" "1"
expect_grep "it says that the port is taken, and what to do" "it cannot listen on port $port of 127\\.0\\.0\\.1 .*Give another with --port, or 0 for any that is free" "$SCRATCH/second.out"
stop
if view env -u HERDR_ENV "$F/bin/view.py" --port 0 --every 1; then pass "a view that is told to read every second starts"
else fail "a view that is told to read every second starts" "$(cat "$SCRATCH/view.err")"; fi
expect_grep "and reads every two: a factory is not read more often than that" 'read again every 2 s' "$SCRATCH/view.out"
stop

# --- Inside Herdr: what the agents are doing --------------------------------------------------------

fake_herdr
printf 't-orchestrator\tw1:p1\nt-spec\tw1:p2\nt-implementer\tw1:p3\nt-reviewer\tw1:p4\n' > "$F/state/panes.tsv"
printf '%s\n' '#!/bin/sh' 'if [ "$1 $2" = "agent list" ]; then' \
  '  echo '"'"'{"result": {"agents": [{"name": "t-orchestrator", "pane_id": "w1:p1", "agent_status": "working"}, {"name": "t-spec", "pane_id": "w1:p2", "agent_status": "blocked"}, {"name": "t-implementer", "pane_id": "w1:p3", "agent_status": "idle"}, {"name": "t-reviewer", "pane_id": "w9:p9", "agent_status": "working"}]}}'"'"'' \
  '  exit 0' 'fi' 'exit 1' > "$FAKE/herdr"
# No question waits any more, and the factory is paused.
awk '!/^- \*\*[789]\*\* /' "$F/board/STATUS.md" > "$SCRATCH/STATUS.new" && cp "$SCRATCH/STATUS.new" "$F/board/STATUS.md"
paused=$(ago 5)
log "$paused" "factory paused: the budget is reached"
if ! view env HERDR_ENV=1 PATH="$FAKE:$PATH" "$F/bin/view.py" --port 0; then fail "a view inside Herdr starts" "$(cat "$SCRATCH/view.err")"; finish; fi
get /
has "inside Herdr the page counts the agents that work" '<b>1<small>/5</small></b>agents working'
has_not "and does not say that Herdr could not be asked" 'Herdr could not be asked'
has "an agent that works" '<li class="working"><b>t-orchestrator</b> <span>orchestrator</span> <span class="st">working</span></li>'
has "one that is blocked, with what that means" '<li class="blocked"><b>t-spec</b> <span>spec</span> <span class="st">blocked: a question waits in its pane</span></li>'
has "one that is free" '<li class="free"><b>t-implementer</b> <span>implementer</span> <span class="st">free</span></li>'
has "one that does not run" '<li class="off"><b>t-implementer2</b> <span>implementer</span> <span class="st">not running</span></li>'
has "and one whose name another agent has" '<li class="off"><b>t-reviewer</b> <span>reviewer</span> <span class="st">not running: another agent has its name, in pane w9:p9</span></li>'
has "with no question, what needs attention sets the lamp" '<section class="factory is-attention" aria-labelledby="f0">'
expect_eq "and the title has a mark in place of a number" "$(of_page 're.search(r"<title>(.*?)</title>", body).group(1)')" "(!) test round — factory view"
has "nothing waits on the operator, and the page says so" '<p class="none">Nothing waits on you.</p>'
has "a factory that is paused says since when" "<p class=\"note\">Paused since $paused.</p>"
stop

# --- Several factories on one page ----------------------------------------------------------------------
# A second factory with nothing to say, a folder that is no factory, and the first one named
# again by another path.

OTHER="$SCRATCH/other"
"$SKILL/scripts/factory-init.sh" "$OTHER" --name "a quiet <round>" --prefix q > /dev/null 2>&1
grep -v '^LOCK_DIR=' "$OTHER/factory.env" > "$SCRATCH/other.env" && printf 'LOCK_DIR="%s"\n' "$SCRATCH/no-locks" >> "$SCRATCH/other.env" && cp "$SCRATCH/other.env" "$OTHER/factory.env"
mkdir -p "$SCRATCH/plain folder"
ln -s "$F" "$SCRATCH/the-same"
if ! view env -u HERDR_ENV HOME="$SCRATCH" "$F/bin/view.py" --port 0 "$OTHER" "$SCRATCH/plain folder" "$SCRATCH/the-same"; then fail "a view of several folders starts" "$(cat "$SCRATCH/view.err")"; finish; fi
expect_grep "it counts the folders, and a folder that is named twice is one" '\(3 factory folder\(s\)' "$SCRATCH/view.out"
get /
has "a folder in the home of whoever runs the view is shown from it" '<p class="folder">~/factory</p>'
expect_eq "the page has a section for each: the factory that the script is in comes first" \
  "$(of_page 're.findall(r"<h2 id=\"f[0-9]\">(.*?)</h2>", body)')" "['test round', 'a quiet &lt;round&gt;', 'plain folder']"
has "a factory with nothing to say is quiet" '<section class="factory is-quiet" aria-labelledby="f1">'
has "and has no item" '<p class="none">The board has no item.</p>'
has "a folder that is no factory is said, and the others are still shown" '<p class="lampword">not read</p>'
has "with the reason" '<p class="error">It is not a factory folder: it has no team.tsv.</p>'
expect_eq "the title names them all, and a folder that could not be read counts as something to look at" \
  "$(of_page 're.search(r"<title>(.*?)</title>", body).group(1)')" "(!) test round · a quiet &lt;round&gt; · plain folder — factory view"
get /status.json
expect_eq "the data has the three, the last with why it could not be read" \
  "$(json '[sorted(entry) for entry in d]')" '[["data", "folder"], ["data", "folder"], ["error", "folder"]]'
stop

# From the scripts/ of the skill there is no factory to show: it needs a folder.
"$SKILL/scripts/view.py" --port 0 > "$SCRATCH/skill.out" 2>&1
expect_eq "the view.py of the skill, without a folder, does not start" "$?" "2"
expect_grep "it says what it needs" 'is not the bin/ of a factory folder: name the factory folders to show' "$SCRATCH/skill.out"
if view env -u HERDR_ENV "$SKILL/scripts/view.py" --port 0 "$OTHER"; then pass "with a folder it shows that one, read with the status.py of the skill"
else fail "with a folder it shows that one, read with the status.py of the skill" "$(cat "$SCRATCH/view.err")"; fi
get /
has "the page has its round" '<h2 id="f0">a quiet &lt;round&gt;</h2>'
stop

# --- A factory that cannot be read -----------------------------------------------------------------------
# The folders are read by the status.py next to the view. A stand-in takes its place: one
# that fails, one that prints data of another form, one that prints no data, one that never ends.

BROKEN="$SCRATCH/broken"
"$SKILL/scripts/factory-init.sh" "$BROKEN" --name "broken" --prefix b > /dev/null 2>&1
# stand_in <line of Python> [...]: the status.py of that factory. The view runs it with Python.
stand_in() { { printf '#!/usr/bin/env python3\n'; printf '%s\n' "$@"; } > "$BROKEN/bin/status.py"; }
shown() { get /; of_page 're.search(r"<p class=\"error\">(.*?)</p>", body).group(1)'; }
stand_in 'import sys' 'sys.stderr.write("status: the board has a byte that is not text\n")' 'sys.exit(1)'
if ! view env -u HERDR_ENV FACTORY_VIEW_SECONDS=2 "$BROKEN/bin/view.py" --port 0; then fail "a view of a factory that cannot be read starts all the same" "$(cat "$SCRATCH/view.err")"; finish; fi
expect_eq "a status.py that fails is said, with its last words" "$(shown)" "status.py could not read it: status: the board has a byte that is not text"
expect_eq "the page is still an answer" "$(code)" "200"
expect_eq "and its title has the mark: a folder that could not be read is something to look at" \
  "$(of_page 're.search(r"<title>(.*?)</title>", body).group(1)')" "(!) broken — factory view"
stand_in 'print("{\"format\": 2, \"round\": \"of another form\"}")'
expect_eq "data of a form that the page does not know is not shown as if it were known" "$(shown)" "status.py printed data in a form that this page does not know."
stand_in 'print("== Agents")'
expect_eq "nor is what is not data" "$(shown)" "status.py printed data in a form that this page does not know."
stand_in 'import time' 'time.sleep(30)'
expect_eq "a status.py that does not end is stopped, and said" "$(shown)" "status.py took more than 2 seconds to read it."
stop

# --- Arguments ---------------------------------------------------------------------------------------------

"$F/bin/view.py" --help > "$SCRATCH/help.out" 2>&1
expect_eq "--help prints the usage" "$?" "0"
expect_grep "with the line of the command" '^  bin/view\.py \[--port <n>\] \[--every <seconds>\] \[--open\] \[<factory-dir> \.\.\.\]$' "$SCRATCH/help.out"
"$F/bin/view.py" --port eighty > "$SCRATCH/help.out" 2>&1
expect_eq "a port that is not a number is a mistake of the caller" "$?" "2"
"$F/bin/view.py" --listen 0.0.0.0 > "$SCRATCH/help.out" 2>&1
expect_eq "there is no argument that makes it listen elsewhere" "$?" "2"

# --- For how long a question has waited ---------------------------------------------------------------------

# waited <asked> <read at>: what the page says between the two times.
waited() {
  python3 -B -c '
import importlib.util, sys
spec = importlib.util.spec_from_file_location("view", sys.argv[1])
view = importlib.util.module_from_spec(spec)
spec.loader.exec_module(view)
print("[%s]" % view.age(sys.argv[2] or None, sys.argv[3]))' "$F/bin/view.py" "$1" "$2" 2>&1
}
expect_eq "a question of this minute" "$(waited "2026-11-20 10:00" "2026-11-20 10:00")" "[0 min]"
expect_eq "of minutes ago" "$(waited "2026-11-20 10:00" "2026-11-20 10:59")" "[59 min]"
expect_eq "of an hour ago" "$(waited "2026-11-20 10:00" "2026-11-20 11:00")" "[1 h 0 min]"
expect_eq "of hours ago" "$(waited "2026-11-20 10:00" "2026-11-21 09:59")" "[23 h 59 min]"
expect_eq "of a day ago" "$(waited "2026-11-20 10:00" "2026-11-21 10:00")" "[1 d 0 h]"
expect_eq "of days ago, across the end of a month" "$(waited "2026-11-29 22:30" "2026-12-02 03:10")" "[2 d 4 h]"
expect_eq "a question that is dated after the reading has no age" "$(waited "2026-11-20 10:01" "2026-11-20 10:00")" "[]"
expect_eq "nor has one without a time" "$(waited "" "2026-11-20 10:00")" "[]"
expect_eq "nor one whose time is not one" "$(waited "yesterday" "2026-11-20 10:00")" "[]"

finish
