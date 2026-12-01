#!/usr/bin/env python3
"""view.py — the factory in a page of the browser. Read-only.

  bin/view.py [--port <n>] [--every <seconds>] [--open] [<factory-dir> ...]

Serves one page that shows what bin/status.py knows of a factory: the questions that wait
on the operator and for how long, what needs attention, the items with their step, who
holds each and what it waits for, the agents, the locks and the last events. The operator's
answers are the critical path of a round, and a page that stays open shows who waits for
whom without anybody asking.

The page shows the factory folder that this script is in, and every other one that is
named: several factories work on one machine, and one page holds them. Run from the
scripts/ of the skill, it needs a folder. Each folder is read with the status.py next to
this script, as `status.py --json --factory <folder>` does: a folder that an older skill
made has no --json of its own. Reading a factory runs its status checks, checks/*.status.sh,
as bin/status.py does.

It changes nothing: it has no button, and it answers GET alone. An answer to a question
still goes through the assistant. It listens on 127.0.0.1 and nowhere else, and answers
only a request that names it by that address: whoever uses this machine can read the page,
and nobody outside it. To look from another machine, forward the port over ssh. What comes
from a board is text in the page, never markup.

  /             the page, which reads itself again every --every seconds (20)
  /status.json  the same reading as data: a list with one entry for each folder, with
                "folder" and either "data", what status.py --json printed, or "error"

--port is 4780 unless you say otherwise, and 0 takes any port that is free. The first line
it prints has the address. --open opens it in the browser of this machine: without it the
script opens nothing. It runs until it is stopped: Ctrl-C, or a signal.
Exit status: 0 stopped, 1 it could not listen, 2 a wrong argument.
"""
import base64
import datetime
import hashlib
import html
import http.server
import json
import os
import signal
import subprocess
import sys
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
STATUS_PY = os.path.join(HERE, "status.py")
PORT = 4780
EVERY = 20  # seconds between two readings of the page
KEEP = float(os.environ.get("FACTORY_VIEW_KEEP") or 5)  # seconds for which a reading answers the next request too.
# The variable is for the tests of the skill: a factory does not set it.
READ_SECONDS = int(os.environ.get("FACTORY_VIEW_SECONDS") or 120)  # what status.py gets for one folder: for the tests too
# The phases of an item in the order of the template of board/STATUS.md, as status.py has them.
STEPS = ("queued", "preparation", "reproduction", "spec", "round 0", "implementation", "review", "ready",
         "integrated", "delivered", "merged", "done", "dropped")

STYLE = """
:root{--bg:#0e1012;--panel:#15181b;--well:#101315;--line:#2b3036;--ink:#ebe8df;--dim:#8d949c;--amber:#ffb000;
--red:#ff5a45;--green:#42d98a;--blue:#74b9ff;
--display:"DIN Condensed","DIN Alternate","Bahnschrift","Avenir Next Condensed","Roboto Condensed","Arial Narrow",sans-serif;
--data:ui-monospace,"SF Mono","Cascadia Mono","JetBrains Mono",Menlo,Consolas,"DejaVu Sans Mono",monospace}
*{box-sizing:border-box}
html{color-scheme:dark}
body{margin:0;background:var(--bg);color:var(--ink);font:400 .875rem/1.5 var(--data);
background-image:linear-gradient(rgba(255,255,255,.025) 1px,transparent 1px),linear-gradient(90deg,rgba(255,255,255,.025) 1px,transparent 1px);
background-size:2.5rem 2.5rem}
h1,h2,h3,.count b,.lampword{font-family:var(--display);font-weight:700;text-transform:uppercase;letter-spacing:.06em;margin:0}
.top{display:flex;flex-wrap:wrap;gap:.5rem 2rem;align-items:baseline;justify-content:space-between;padding:1rem 1.5rem;
border-bottom:1px solid var(--line);background:rgba(14,16,18,.92)}
.top h1{font-size:1.15rem;color:var(--dim)}
.top h1 span{color:var(--ink)}
.top p{margin:0;color:var(--dim);font-size:.8rem}
.stale{margin:0;padding:.6rem 1.5rem;background:var(--red);color:#170300;font-weight:700}
main{padding:1.5rem;display:grid;gap:1.75rem;max-width:110rem;margin:0 auto}
.factory{background:var(--panel);border:1px solid var(--line);border-top:.4rem solid var(--tone,var(--line))}
.is-waiting{--tone:var(--amber)}
.is-attention,.is-broken{--tone:var(--red)}
.is-working{--tone:var(--green)}
.is-paused{--tone:var(--blue)}
.is-quiet{--tone:#59616a}
.is-waiting{border-top:0}
.is-waiting::before{content:"";display:block;height:.55rem;
background:repeating-linear-gradient(-45deg,var(--amber) 0 .7rem,#17191c .7rem 1.4rem)}
.plate{display:grid;grid-template-columns:auto 1fr auto;gap:.25rem 1.25rem;align-items:center;padding:1.1rem 1.5rem 1rem;
border-bottom:1px solid var(--line)}
.lamp{grid-row:span 2;width:2.6rem;height:2.6rem;border-radius:50%;background:var(--tone);
box-shadow:0 0 0 .3rem #0b0d0e,0 0 1.6rem var(--tone)}
.is-waiting .lamp{animation:call 1.4s ease-in-out infinite}
@keyframes call{50%{opacity:.35;box-shadow:0 0 0 .3rem #0b0d0e,0 0 .2rem var(--tone)}}
@media (prefers-reduced-motion:reduce){.is-waiting .lamp{animation:none}}
.plate h2{font-size:clamp(1.9rem,4vw,3rem);line-height:1}
.lampword{grid-column:3;grid-row:span 2;font-size:1.05rem;color:var(--tone);border:1px solid var(--tone);padding:.35rem .7rem}
.folder{grid-column:2;margin:0;color:var(--dim);font-size:.78rem;overflow-wrap:anywhere}
.counts{display:flex;flex-wrap:wrap;margin:0;padding:0;list-style:none;border-bottom:1px solid var(--line)}
.count{flex:1 1 9rem;padding:.8rem 1.5rem;border-right:1px solid var(--line);color:var(--dim);font-size:.78rem}
.count b{display:block;font-size:2.3rem;line-height:1;color:var(--ink)}
.count b small{font-size:1.1rem;color:var(--dim)}
.count.hot b{color:var(--amber)}
.count.bad b{color:var(--red)}
.note{margin:0;padding:.7rem 1.5rem;border-bottom:1px solid var(--line);color:var(--blue)}
.error{margin:0;padding:1.25rem 1.5rem;color:var(--red)}
.blocks{display:grid;grid-template-columns:repeat(6,1fr);gap:1px;background:var(--line)}
.block{grid-column:span 2;background:var(--panel);padding:1.1rem 1.5rem 1.3rem;min-width:0}
.block.main{grid-column:span 4}
.block.wide{grid-column:1/-1}
.block h3,.block summary{font:700 1rem var(--display);text-transform:uppercase;letter-spacing:.08em;color:var(--dim);margin:0 0 .7rem}
.block summary{cursor:pointer;margin:0}
.block summary:focus-visible{outline:2px solid var(--amber);outline-offset:.2rem}
.block details[open] summary{margin-bottom:.7rem}
.none{margin:0;color:var(--dim)}
ol,ul{margin:0;padding:0;list-style:none}
.questions li{padding:.75rem .9rem;background:var(--well);border-left:.25rem solid var(--amber)}
.questions li+li{margin-top:.6rem}
.questions.quiet li{border-left-color:var(--line)}
.qhead{margin:0 0 .3rem;display:flex;flex-wrap:wrap;gap:.3rem .9rem;color:var(--dim);font-size:.78rem}
.qhead b{color:var(--amber);font:700 1rem var(--display);letter-spacing:.06em}
.quiet .qhead b{color:var(--ink)}
.qhead .age{color:var(--ink)}
.qtext{margin:0;overflow-wrap:anywhere}
.alerts li{padding:.55rem .9rem;background:var(--well);border-left:.25rem solid var(--red);overflow-wrap:anywhere}
.alerts li+li{margin-top:.5rem}
table{width:100%;border-collapse:collapse;table-layout:fixed}
th:nth-child(1){width:22%}
th:nth-child(2){width:9.5rem}
th:nth-child(3){width:11.5rem}
th:nth-child(4){width:24%}
th{text-align:left;font:700 .8rem var(--display);text-transform:uppercase;letter-spacing:.08em;color:var(--dim);
padding:0 .9rem .45rem 0;border-bottom:1px solid var(--line)}
td{padding:.55rem .9rem .55rem 0;border-bottom:1px solid var(--line);vertical-align:top;overflow-wrap:anywhere}
td small{display:block;color:var(--dim)}
tr.over td{opacity:.5}
.step{display:inline-block;padding:.05rem .5rem;border:1px solid var(--line);font:700 .85rem var(--display);
text-transform:uppercase;letter-spacing:.06em;white-space:nowrap}
tr.open .step{border-color:var(--green);color:var(--green)}
tr.held .step{border-color:var(--amber);color:var(--amber)}
.agents{display:flex;flex-wrap:wrap;gap:.5rem}
.agents li{padding:.4rem .7rem;background:var(--well);border:1px solid var(--line)}
.agents b{font-weight:600}
.agents span{color:var(--dim)}
.agents .st::before{content:"";display:inline-block;width:.6rem;height:.6rem;border-radius:50%;margin-right:.4rem;
background:var(--dot,transparent);border:1px solid var(--dot,var(--dim))}
.agents .working{--dot:var(--green)}
.agents .working .st{color:var(--green)}
.agents .blocked{--dot:var(--amber);border-color:var(--amber)}
.agents .blocked .st{color:var(--amber)}
.agents .free{--dot:#59616a}
.res li,.events li{padding:.35rem 0;border-bottom:1px solid var(--line);overflow-wrap:anywhere}
.res b{font-weight:600}
.res .dirty b,.res .dirty em{color:var(--red)}
.res em{font-style:normal;color:var(--dim)}
.res code{display:block;color:var(--dim);font:inherit;font-size:.78rem}
.events time{color:var(--dim);margin-right:.6rem;white-space:nowrap}
.foot{margin:0;padding:.7rem 1.5rem;color:var(--dim);font-size:.78rem;border-top:1px solid var(--line)}
@media (max-width:70rem){.block,.block.main{grid-column:span 3}.block.last{grid-column:1/-1}}
@media (max-width:64rem){thead{display:none}tr{display:block;padding:.5rem 0;border-bottom:1px solid var(--line)}
td{display:block;border:0;padding:.1rem 0}td:empty{display:none}
td[data-label]::before{content:attr(data-label);margin-right:.6rem;color:var(--dim);font:700 .75rem var(--display);
text-transform:uppercase;letter-spacing:.08em}}
@media (max-width:44rem){.block,.block.main{grid-column:1/-1}.plate{grid-template-columns:auto 1fr}
.lampword{grid-column:1/-1;grid-row:auto;justify-self:start;order:3}.count{flex-basis:50%}}
"""

SCRIPT = """
(function () {
  var every = Number(document.documentElement.getAttribute("data-every")) * 1000;
  function again() {
    fetch("/", {cache: "no-store"}).then(function (answer) {
      if (!answer.ok) { throw new Error(answer.status); }
      return answer.text();
    }).then(function (text) {
      var next = new DOMParser().parseFromString(text, "text/html");
      var open = Array.prototype.map.call(document.querySelectorAll("details[open]"), function (d) { return d.id; });
      document.getElementById("view").replaceWith(next.getElementById("view"));
      document.getElementById("read").textContent = next.getElementById("read").textContent;
      open.forEach(function (id) { var d = id && document.getElementById(id); if (d) { d.open = true; } });
      document.title = next.title;
      document.getElementById("stale").hidden = true;
    }).catch(function () { document.getElementById("stale").hidden = false; });
  }
  setInterval(again, every);
})();
"""


def digest(text):
    return "'sha256-%s'" % base64.b64encode(hashlib.sha256(text.encode("utf-8")).digest()).decode("ascii")


# Nothing runs in the page but the script above, and nothing styles it but the style above.
POLICY = ("default-src 'none'; style-src %s; script-src %s; connect-src 'self'; img-src data:; "
          "base-uri 'none'; form-action 'none'; frame-ancestors 'none'" % (digest(STYLE), digest(SCRIPT)))


def esc(text):
    return html.escape(str(text), quote=True)


def short(folder):
    """A folder as the page shows it: with ~ where the home of whoever runs this is."""
    home = (os.environ.get("HOME") or "").rstrip("/")
    return "~" + folder[len(home):] if home and (folder == home or folder.startswith(home + "/")) else folder


def age(asked, at):
    """For how long a question has waited, between the time it was asked and the time of the
    reading: "12 min", "3 h 5 min", "2 d 4 h". "" when a time is missing or is not one, or
    when the question is dated after the reading."""
    try:
        then = datetime.datetime.strptime(asked, "%Y-%m-%d %H:%M")
        now = datetime.datetime.strptime(at, "%Y-%m-%d %H:%M")
    except (TypeError, ValueError):
        return ""
    minutes = int((now - then).total_seconds() // 60)
    if minutes < 0:
        return ""
    days, rest = divmod(minutes, 1440)
    hours, minutes = divmod(rest, 60)
    if days:
        return "%d d %d h" % (days, hours)
    if hours:
        return "%d h %d min" % (hours, minutes)
    return "%d min" % minutes


def read(folder):
    """One folder, read by status.py: {"folder", "data"}, or {"folder", "error"} with why not."""
    if not os.path.isfile(os.path.join(folder, "team.tsv")):
        return {"folder": folder, "error": "It is not a factory folder: it has no team.tsv."}
    try:
        done = subprocess.run([sys.executable or "python3", STATUS_PY, "--json", "--factory", folder],
                              capture_output=True, text=True, errors="replace", stdin=subprocess.DEVNULL,
                              timeout=READ_SECONDS)
    except subprocess.TimeoutExpired:
        return {"folder": folder, "error": "status.py took more than %d seconds to read it." % READ_SECONDS}
    except OSError as error:
        return {"folder": folder, "error": "status.py could not be run: %s." % error}
    if done.returncode != 0:
        said = (done.stderr.strip().splitlines() or ["status %d" % done.returncode])[-1]
        return {"folder": folder, "error": "status.py could not read it: %s" % said[:300]}
    try:
        data = json.loads(done.stdout)
    except ValueError:
        data = None
    if not isinstance(data, dict) or data.get("format") != 1:
        return {"folder": folder, "error": "status.py printed data in a form that this page does not know."}
    return {"folder": folder, "data": data}


class Reading:
    """The last reading of every folder. It answers the requests of KEEP seconds: two pages
    that are open, or a page and a program, do not make status.py run twice."""

    def __init__(self, folders):
        self.folders, self.lock, self.at, self.entries, self.clock = folders, threading.Lock(), None, [], ""

    def get(self):
        with self.lock:
            if self.at is None or time.monotonic() - self.at > KEEP:
                self.entries = [read(folder) for folder in self.folders]
                self.at, self.clock = time.monotonic(), time.strftime("%H:%M:%S")
            return self.entries, self.clock


def questions(found, at, quiet=False):
    out = ['<ol class="questions%s">' % (" quiet" if quiet else "")]
    for one in found:
        head = []
        if one.get("number"):
            head.append("<b>%s</b>" % esc(one["number"]))
        if one.get("item"):
            head.append("<span>%s</span>" % esc(one["item"]))
        waited = age(one.get("asked"), at)
        if waited:
            head.append('<span class="age">waiting for %s</span>' % esc(waited))
        if one.get("asked"):
            head.append("<span>asked %s</span>" % esc(one["asked"]))
        out.append('<li>%s<p class="qtext">%s</p></li>'
                   % ('<p class="qhead">%s</p>' % "".join(head) if head else "", esc(one.get("text") or "")))
    out.append("</ol>")
    return "".join(out)


def items(found):
    """The items as a table. Those that are not over come first, the nearest to its delivery
    at the top: what is about to need the operator is what they look for. Then those that
    are over. Items of one step keep the order of the board."""
    def place(pair):
        index, item = pair
        step = STEPS.index(item["step"]) if item.get("step") in STEPS else -1
        return (1 if item.get("over") else 0, -step, index)

    out = ['<table><thead><tr><th scope="col">Item</th><th scope="col">Step</th><th scope="col">Holder</th>'
           '<th scope="col">Waiting for</th><th scope="col">Detail</th></tr></thead><tbody>']
    for _, item in sorted(enumerate(found), key=place):
        step, phase = item.get("step") or "", item.get("phase") or ""
        detail = phase[len(step):].lstrip(" \t—–-:;,") if step and phase.lower().startswith(step) else phase
        kind = "open" if item.get("open") else "over" if item.get("over") else "held"
        out.append('<tr class="%s"><td><b>%s</b><small>%s</small></td><td><span class="step">%s</span></td>'
                   '<td data-label="Holder">%s</td><td data-label="Waiting for">%s</td><td data-label="Detail">%s</td></tr>'
                   % (kind, esc(item.get("item") or ""), esc(item.get("feature") or ""), esc(step or "?"),
                      esc(item.get("holder") or ""), esc(item.get("waiting_for") or ""), esc(detail)))
    out.append("</tbody></table>")
    return "".join(out)


def agents(found):
    out = ['<ul class="agents">']
    for agent in found:
        status = agent.get("status") or "?"
        kind, said = {"working": ("working", "working"), "blocked": ("blocked", "blocked: a question waits in its pane"),
                      "idle": ("free", "free"), "done": ("free", "free")}.get(status, ("off", status))
        if "taken_by_pane" in agent:
            said = "not running: another agent has its name, in pane %s" % agent["taken_by_pane"]
        out.append('<li class="%s"><b>%s</b> <span>%s</span> <span class="st">%s</span></li>'
                   % (kind, esc(agent.get("name") or ""), esc(agent.get("role") or ""), esc(said)))
    out.append("</ul>")
    return "".join(out)


def resources(found):
    out = ['<ul class="res">']
    for one in found:
        if one.get("state") == "dirty":
            out.append('<li class="dirty"><b>%s</b> <em>left dirty</em><code>%s</code></li>'
                       % (esc(one.get("name") or ""), esc(one.get("mark") or "its mark cannot be read")))
        else:
            out.append("<li><b>%s</b> <em>held by %s</em><code>%s</code></li>"
                       % (esc(one.get("name") or ""), esc(one.get("by") or "somebody"), esc(one.get("owner") or "")))
    out.append("</ul>")
    return "".join(out)


def events(found):
    out = ['<ol class="events">']
    for one in found:
        at = one.get("at") or ""
        out.append("<li>%s%s</li>" % ("<time>%s</time>" % esc(at[5:]) if at else "", esc(one.get("text") or "")))
    out.append("</ol>")
    return "".join(out)


def panel(index, entry):
    """One factory as a section of the page."""
    name = "f%d" % index
    if "error" in entry:
        return ('<section class="factory is-broken" aria-labelledby="%s"><header class="plate">'
                '<span class="lamp" aria-hidden="true"></span><h2 id="%s">%s</h2><p class="lampword">not read</p>'
                '<p class="folder">%s</p></header><p class="error">%s</p></section>'
                % (name, name, esc(os.path.basename(entry["folder"]) or entry["folder"]), esc(short(entry["folder"])),
                   esc(entry["error"])))
    data = entry["data"]
    waiting = data.get("waiting") or {}
    blocking, others = waiting.get("blocking") or [], waiting.get("non_blocking") or []
    attention, team, all_items = data.get("attention") or [], data.get("agents") or [], data.get("items") or []
    working = len([agent for agent in team if agent.get("status") == "working"])
    still_open = len([item for item in all_items if item.get("open")])
    paused = data.get("paused_since")
    state, word = (("is-waiting", "waiting on you") if blocking else ("is-attention", "attention") if attention
                   else ("is-paused", "paused") if paused else ("is-working", "working") if working
                   else ("is-quiet", "quiet"))
    out = ['<section class="factory %s" aria-labelledby="%s"><header class="plate"><span class="lamp" aria-hidden="true">'
           '</span><h2 id="%s">%s</h2><p class="lampword">%s</p><p class="folder">%s</p></header>'
           % (state, name, name, esc(data.get("round") or ""), word, esc(short(entry["folder"])))]
    out.append('<ul class="counts"><li class="count%s"><b>%d</b>waiting on you</li>'
               '<li class="count%s"><b>%d</b>need attention</li>'
               "<li class=\"count\"><b>%d<small>/%d</small></b>items open</li>"
               "<li class=\"count\"><b>%s<small>/%d</small></b>agents working</li></ul>"
               % (" hot" if blocking else "", len(blocking), " bad" if attention else "", len(attention),
                  still_open, len(all_items), working if data.get("herdr") else "?", len(team)))
    if paused:
        out.append('<p class="note">Paused since %s.</p>' % esc(paused))
    if not data.get("herdr"):
        out.append('<p class="note">Herdr could not be asked what the agents are doing: start bin/view.py in a pane '
                   "inside Herdr.</p>")
    out.append('<div class="blocks"><section class="block main"><h3>Waiting on you</h3>%s</section>'
               % (questions(blocking, data.get("at")) if blocking else '<p class="none">Nothing waits on you.</p>'))
    out.append('<section class="block"><h3>Attention</h3>%s</section>'
               % ('<ul class="alerts">%s</ul>' % "".join("<li>%s</li>" % esc(line) for line in attention) if attention
                  else '<p class="none">Nothing needs attention.</p>'))
    out.append('<section class="block wide"><h3>Items</h3>%s</section>'
               % (items(all_items) if all_items else '<p class="none">The board has no item.</p>'))
    out.append('<section class="block"><h3>Agents</h3>%s</section>'
               % (agents(team) if team else '<p class="none">team.tsv has no agent.</p>'))
    held = data.get("resources") or []
    out.append('<section class="block"><h3>Exclusive resources</h3>%s</section>'
               % (resources(held) if held else '<p class="none">None in use.</p>'))
    out.append('<section class="block last"><h3>Last events</h3>%s</section>'
               % (events(data.get("events") or []) if data.get("events") else '<p class="none">The log is empty.</p>'))
    if others:
        out.append('<section class="block wide"><details id="%s-others"><summary>Not blocking, or decided by default '
                   "(%d)</summary>%s</details></section>" % (name, len(others), questions(others, data.get("at"), True)))
    free = data.get("disk_free_gb")
    out.append('</div><p class="foot">%sread by status.py at %s</p></section>'
               % ("%s GB free on the disk of the folder · " % esc(free) if free is not None else "", esc(data.get("at") or "?")))
    return "".join(out)


def page(entries, clock, every):
    """The whole page. Its title starts with the number of questions that wait on the operator,
    so that the tab of the browser shows it."""
    waiting = attention = 0
    names = []
    for entry in entries:
        data = entry.get("data") or {}
        waiting += len((data.get("waiting") or {}).get("blocking") or [])
        attention += len(data.get("attention") or []) + (1 if "error" in entry else 0)
        names.append(data.get("round") or os.path.basename(entry["folder"]))
    mark = "(%d) " % waiting if waiting else "(!) " if attention else ""
    return ('<!doctype html><html lang="en" data-every="%d"><head><meta charset="utf-8">'
            '<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex">'
            '<link rel="icon" href="data:,"><title>%s%s — factory view</title>'
            '<noscript><meta http-equiv="refresh" content="%d"></noscript><style>%s</style></head><body>'
            '<header class="top"><h1>Walden Agentic Factory <span>view</span></h1>'
            '<p>read at <span id="read">%s</span> · again every %d s · it changes nothing</p></header>'
            '<p class="stale" id="stale" role="alert" hidden>The page could not be read again: what you see is the '
            "last reading. Is bin/view.py still running?</p>"
            '<main id="view">%s</main><script>%s</script></body></html>'
            % (every, esc(mark), esc(" · ".join(names)), every, STYLE, esc(clock), every,
               "".join(panel(index, entry) for index, entry in enumerate(entries)), SCRIPT))


class Handler(http.server.BaseHTTPRequestHandler):
    server_version, sys_version = "factory-view", ""

    def log_message(self, *_):
        pass  # the pane that runs this is not a log of who looked

    def answer(self, status, kind, body):
        body = body.encode("utf-8")
        self.send_response(status)
        for name, value in (("Content-Type", kind), ("Content-Length", str(len(body))), ("Cache-Control", "no-store"),
                            ("Content-Security-Policy", POLICY), ("X-Content-Type-Options", "nosniff"),
                            ("Referrer-Policy", "no-referrer")):
            self.send_header(name, value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def do_GET(self):
        # A page of another site can make a browser ask this address under a name of its own:
        # only a request that names this address is answered.
        if self.headers.get("Host") not in self.server.names:
            return self.answer(403, "text/plain; charset=utf-8", "This view answers at %s alone.\n" % self.server.names[0])
        path = self.path.split("?", 1)[0]
        if path == "/":
            entries, clock = self.server.reading.get()
            return self.answer(200, "text/html; charset=utf-8", page(entries, clock, self.server.every))
        if path == "/status.json":
            entries, _ = self.server.reading.get()
            return self.answer(200, "application/json", json.dumps(entries, indent=2) + "\n")
        return self.answer(404, "text/plain; charset=utf-8", "This view has / and /status.json.\n")

    do_HEAD = do_GET

    def refuse(self):
        self.answer(405, "text/plain; charset=utf-8", "This view answers GET alone: it changes nothing.\n")

    do_POST = do_PUT = do_PATCH = do_DELETE = do_OPTIONS = refuse


def die(message, status=1):
    print("view: " + message, file=sys.stderr)
    sys.exit(status)


def main():
    port, every, opening, folders, args = PORT, EVERY, False, [], sys.argv[1:]
    while args:
        word = args.pop(0)
        if word in ("--port", "--every") and args and args[0].isdigit():
            if word == "--port":
                port = int(args.pop(0))
            else:
                every = max(2, int(args.pop(0)))
        elif word == "--open":
            opening = True
        elif word in ("-h", "--help"):
            print(__doc__.strip())
            return 0
        elif word.startswith("-"):
            print("view: %s is not an argument of this script, or it needs a number" % word, file=sys.stderr)
            print(__doc__.strip(), file=sys.stderr)
            return 2
        else:
            folders.append(os.path.abspath(word))
    # The folder that this script is in comes first, when it is the bin/ of a factory.
    if os.path.basename(HERE) == "bin" and os.path.isfile(os.path.join(ROOT, "team.tsv")):
        folders.insert(0, ROOT)
    seen, unique = set(), []
    for folder in folders:
        if os.path.realpath(folder) not in seen:
            seen.add(os.path.realpath(folder))
            unique.append(folder)
    if not unique:
        print("view: %s is not the bin/ of a factory folder: name the factory folders to show" % HERE, file=sys.stderr)
        return 2
    if not os.path.isfile(STATUS_PY):
        die("%s is not there: this page shows what it reads" % STATUS_PY)
    try:
        server = http.server.ThreadingHTTPServer(("127.0.0.1", port), Handler)
    except OSError as error:
        die("it cannot listen on port %d of 127.0.0.1 (%s): another view may be there. Give another with --port, "
            "or 0 for any that is free" % (port, error))
    server.daemon_threads = True
    port = server.server_address[1]
    server.names = ("127.0.0.1:%d" % port, "localhost:%d" % port)
    server.reading, server.every = Reading(unique), every
    url = "http://127.0.0.1:%d/" % port
    # Before the address is printed: whoever reads it may stop the view at once.
    for number in (signal.SIGTERM, signal.SIGHUP):
        signal.signal(number, lambda *_: sys.exit(0))
    print("view: %s  (%d factory folder(s), read again every %d s; Ctrl-C stops it)" % (url, len(unique), every), flush=True)
    if opening:
        import webbrowser
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()
    return 0


if __name__ == "__main__":
    sys.exit(main())
