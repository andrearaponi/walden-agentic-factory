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
import socketserver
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
/* Walden — paper, ink & pine. Two voices: Fraunces / Georgia (human) · JetBrains Mono (machine). */
:root{
  --paper:#f2eee4;--paper-2:#ece6d8;--paper-3:#e4ddcc;
  --ink:#181610;--ink-soft:rgba(24,22,16,.7);--ink-mute:rgba(24,22,16,.64);
  --rule:rgba(24,22,16,.14);--rule-soft:rgba(24,22,16,.08);
  --pine:#2c4734;--pine-deep:#1f3527;--pine-bright:#3b6049;
  --ochre:#8c520a;--ochre-soft:rgba(140,82,10,.085);
  --rust:#8f2d1e;--rust-soft:rgba(143,45,30,.075);
  --slate:#2f4f63;--slate-soft:rgba(47,79,99,.075);
  --serif:"Fraunces",Georgia,"Iowan Old Style","Times New Roman",serif;
  --mono:"JetBrains Mono",ui-monospace,"SFMono-Regular",Menlo,Consolas,monospace;
  --micro:.75rem;--pad:clamp(1.2rem,4vw,3.2rem)
}
*{box-sizing:border-box}
html{color-scheme:light}
body{
  margin:0;background:var(--paper);color:var(--ink);
  font-family:var(--serif);font-optical-sizing:auto;font-weight:380;font-size:.98rem;line-height:1.58;
  -webkit-font-smoothing:antialiased;text-rendering:optimizeLegibility;overflow-x:hidden
}
.grain{
  position:fixed;inset:0;z-index:1;pointer-events:none;opacity:.32;mix-blend-mode:multiply;
  background-image:url("data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' width='180' height='180'%3E%3Cfilter id='n'%3E%3CfeTurbulence type='fractalNoise' baseFrequency='0.85' numOctaves='2' stitchTiles='stitch'/%3E%3C/filter%3E%3Crect width='100%25' height='100%25' filter='url(%23n)' opacity='0.34'/%3E%3C/svg%3E")
}
::selection{background:var(--pine);color:var(--paper)}
:focus-visible{outline:2px solid var(--pine);outline-offset:3px;border-radius:2px}
h1,h2,h3{text-wrap:balance;margin:0}
.top{
  position:sticky;top:0;z-index:20;
  display:flex;flex-wrap:wrap;gap:.45rem 1.8rem;align-items:baseline;justify-content:space-between;
  padding:1.05rem var(--pad);
  background:color-mix(in srgb,var(--paper) 84%,transparent);backdrop-filter:blur(8px);
  border-bottom:1px solid var(--rule)
}
.brand{display:flex;align-items:baseline;gap:.75rem;min-width:0}
.top h1{font-family:var(--serif);font-size:1.3rem;font-weight:520;letter-spacing:-.01em;color:var(--ink)}
.top h1 .mark{color:var(--pine);margin-left:.1em;font-weight:400}
.tag{
  font-family:var(--mono);font-size:var(--micro);font-weight:500;letter-spacing:.12em;text-transform:uppercase;
  color:var(--pine);border:1px solid var(--rule);border-radius:3px;padding:.2em .58em;white-space:nowrap
}
.top p{margin:0;font-family:var(--mono);font-size:var(--micro);letter-spacing:.03em;color:var(--ink-mute)}
#read{color:var(--ink);font-weight:500;font-variant-numeric:tabular-nums}
.stale{
  margin:0;padding:.72rem var(--pad);background:var(--rust);color:var(--paper);
  font-family:var(--mono);font-size:.8rem;font-weight:500;border-bottom:1px solid var(--ink)
}
main{padding:2rem var(--pad) 3.5rem;display:grid;gap:2.4rem;max-width:92rem;margin:0 auto}
.factory{
  position:relative;background:var(--paper);border:1px solid var(--ink);
  box-shadow:7px 7px 0 var(--shadow,var(--pine))
}
.factory::before{content:"";display:block;height:4px;background:var(--tone,var(--rule))}
.is-waiting{--tone:var(--ochre);--tone-bg:color-mix(in srgb,var(--ochre) 9%,var(--paper-2));--shadow:var(--ochre)}
.is-attention,.is-broken{--tone:var(--rust);--tone-bg:color-mix(in srgb,var(--rust) 8%,var(--paper-2));--shadow:var(--rust)}
.is-working{--tone:var(--pine);--tone-bg:color-mix(in srgb,var(--pine) 7%,var(--paper-2));--shadow:var(--pine)}
.is-paused{--tone:var(--slate);--tone-bg:color-mix(in srgb,var(--slate) 7%,var(--paper-2));--shadow:var(--slate)}
.is-quiet{--tone:var(--ink-mute);--tone-bg:var(--paper-2);--shadow:rgba(24,22,16,.16)}
.plate{
  display:grid;grid-template-columns:auto 1fr auto;gap:.2rem 1.05rem;align-items:center;
  padding:1.15rem 1.6rem 1.05rem;background:var(--tone-bg,var(--paper-2));border-bottom:1px solid var(--ink)
}
.lamp{
  grid-row:span 2;width:.88rem;height:.88rem;border-radius:50%;background:var(--tone);
  box-shadow:0 0 0 3px var(--paper),0 0 0 4px var(--tone)
}
.is-quiet .lamp{background:transparent;box-shadow:inset 0 0 0 2px var(--ink-mute),0 0 0 3px var(--paper),0 0 0 4px var(--rule)}
.is-waiting .lamp{animation:call 1.8s ease-in-out infinite}
@keyframes call{50%{opacity:.35;box-shadow:0 0 0 3px var(--paper),0 0 0 4px rgba(140,82,10,.25)}}
@media (prefers-reduced-motion:reduce){.is-waiting .lamp{animation:none}}
.plate h2{
  font-family:var(--serif);font-weight:480;font-size:clamp(1.5rem,2.6vw,2.15rem);
  line-height:1.1;letter-spacing:-.018em;color:var(--ink)
}
.lampword{
  grid-column:3;grid-row:span 2;margin:0;
  font-family:var(--mono);font-size:var(--micro);font-weight:600;text-transform:uppercase;letter-spacing:.14em;
  padding:.42rem .78rem;border-radius:3px;white-space:nowrap;
  background:var(--tone);color:var(--paper);border:1px solid var(--tone)
}
.is-paused .lampword{background:var(--paper);color:var(--slate);border-color:var(--slate)}
.is-quiet .lampword{background:var(--paper);color:var(--ink-mute);border-color:var(--rule)}
.folder{
  grid-column:2;margin:0;font-family:var(--mono);font-size:var(--micro);letter-spacing:.02em;
  color:var(--ink-mute);overflow-wrap:anywhere
}
.counts{
  display:grid;grid-template-columns:repeat(4,minmax(0,1fr));margin:0;padding:0;list-style:none;
  background:var(--paper);border-bottom:1px solid var(--rule)
}
.count{
  padding:.9rem 1.6rem;border-right:1px solid var(--rule);
  font-family:var(--mono);font-size:var(--micro);letter-spacing:.1em;text-transform:uppercase;color:var(--ink-mute)
}
.count:last-child{border-right:none}
.count b{
  display:block;font-family:var(--mono);font-weight:500;font-size:1.78rem;line-height:1.1;
  letter-spacing:-.03em;font-variant-numeric:tabular-nums;color:var(--ink);margin-bottom:.25rem;text-transform:none
}
.count b small{font-size:.9rem;font-weight:400;color:var(--ink-mute);margin-left:.1rem}
.count.hot{background:var(--ochre-soft)}
.count.hot b{color:var(--ochre);font-weight:700}
.count.bad{background:var(--rust-soft)}
.count.bad b{color:var(--rust);font-weight:700}
.note{
  margin:0;padding:.75rem 1.6rem;background:var(--slate-soft);
  border-bottom:1px solid var(--rule);border-left:3px solid var(--slate);
  font-family:var(--mono);font-size:.8rem;color:var(--slate)
}
.error{margin:0;padding:1.35rem 1.6rem;background:var(--rust-soft);font-family:var(--mono);font-size:.84rem;color:var(--rust)}
.blocks{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:1px;background:var(--rule)}
.block{grid-column:span 2;background:var(--paper);padding:1.25rem 1.6rem 1.45rem;min-width:0}
.block.main{grid-column:span 4}
.block.wide{grid-column:1/-1}
.block h3,.block summary{
  font-family:var(--mono);font-size:var(--micro);font-weight:700;text-transform:uppercase;letter-spacing:.16em;
  color:var(--ink);margin:0 0 .95rem;padding-bottom:.6rem;border-bottom:1px solid var(--rule-soft)
}
.block h3::before{content:"§ ";color:var(--pine);font-weight:700}
.block summary{cursor:pointer;margin:0;padding-bottom:0;border-bottom:0;color:var(--pine-deep)}
.block details[open] summary{margin-bottom:.95rem;padding-bottom:.6rem;border-bottom:1px solid var(--rule-soft)}
.none{margin:0;font-family:var(--serif);font-style:italic;font-size:.98rem;color:var(--ink-mute)}
ol,ul{margin:0;padding:0;list-style:none}
.questions li{
  padding:.9rem 1.1rem;background:color-mix(in srgb,var(--ochre) 6%,var(--paper-2));
  border:1px solid rgba(140,82,10,.22);border-left:3px solid var(--ochre);border-radius:0 3px 3px 0
}
.questions li+li{margin-top:.7rem}
.questions.quiet li{background:var(--paper-2);border-color:var(--rule);border-left-color:var(--pine)}
.qhead{
  margin:0 0 .45rem;display:flex;flex-wrap:wrap;align-items:baseline;gap:.35rem .8rem;
  font-family:var(--mono);font-size:var(--micro);color:var(--ink-soft)
}
.qhead b{
  background:var(--ochre);color:var(--paper);font-weight:700;font-size:.76rem;letter-spacing:.04em;
  padding:.08em .48em;border-radius:3px
}
.quiet .qhead b{background:var(--paper-3);color:var(--pine-deep);border:1px solid var(--rule)}
.qhead .age{color:var(--ochre);font-weight:600}
.quiet .qhead .age{color:var(--ink-soft);font-weight:500}
.qtext{margin:0;font-family:var(--serif);font-size:1.02rem;line-height:1.56;color:var(--ink);overflow-wrap:anywhere;text-wrap:pretty}
.alerts li{
  padding:.72rem 1rem;background:var(--rust-soft);
  border:1px solid rgba(143,45,30,.22);border-left:3px solid var(--rust);border-radius:0 3px 3px 0;
  font-family:var(--mono);font-size:.8rem;line-height:1.55;color:var(--ink);overflow-wrap:anywhere
}
.alerts li+li{margin-top:.6rem}
table{width:100%;border-collapse:collapse;table-layout:fixed}
th:nth-child(1){width:22%}
th:nth-child(2){width:9.5rem}
th:nth-child(3){width:11.5rem}
th:nth-child(4){width:24%}
th{
  text-align:left;font-family:var(--mono);font-size:var(--micro);font-weight:600;
  text-transform:uppercase;letter-spacing:.12em;color:var(--ink-mute);
  padding:0 .9rem .55rem 0;border-bottom:1px solid var(--ink)
}
td{
  padding:.68rem .9rem .68rem 0;border-bottom:1px solid var(--rule-soft);vertical-align:top;
  font-family:var(--mono);font-size:.81rem;line-height:1.48;color:var(--ink-soft);overflow-wrap:anywhere
}
td:first-child b{font-weight:700;color:var(--pine-deep);font-size:.85rem}
td:nth-child(4){color:var(--ink)}
td small{display:block;margin-top:.12rem;font-family:var(--serif);font-size:.93rem;color:var(--ink);line-height:1.35}
tbody tr:hover td{background:var(--paper-2)}
tr.over td{opacity:.68}
.step{
  display:inline-block;padding:.14rem .52rem;border-radius:3px;
  border:1px solid var(--rule);background:var(--paper-2);color:var(--ink-mute);
  font-family:var(--mono);font-size:.71rem;font-weight:600;text-transform:uppercase;letter-spacing:.08em;white-space:nowrap
}
tr.open .step{border-color:var(--pine);background:color-mix(in srgb,var(--pine) 10%,var(--paper));color:var(--pine-deep)}
tr.held .step{border-color:var(--ochre);background:var(--ochre-soft);color:var(--ochre)}
.agents{display:flex;flex-wrap:wrap;gap:.55rem}
.agents li{
  padding:.46rem .78rem;background:var(--paper-2);border:1px solid var(--rule);border-radius:3px;
  font-family:var(--mono);font-size:.78rem;line-height:1.45
}
.agents b{font-weight:600;color:var(--ink)}
.agents span{color:var(--ink-mute)}
.agents .st::before{
  content:"";display:inline-block;width:.5rem;height:.5rem;border-radius:50%;margin:0 .38rem 0 .2rem;
  vertical-align:middle;background:var(--dot,transparent);border:1.5px solid var(--dot,var(--ink-mute))
}
.agents .working{--dot:var(--pine-bright);border-left:3px solid var(--pine)}
.agents .working .st{color:var(--pine-deep);font-weight:500}
.agents .blocked{--dot:var(--ochre);border-color:var(--ochre);border-left:3px solid var(--ochre);background:var(--ochre-soft)}
.agents .blocked .st{color:var(--ochre);font-weight:600}
.agents .free{--dot:var(--ink-mute)}
.agents .off{background:var(--paper);border-style:dashed}
.res li,.events li{
  padding:.48rem 0;border-bottom:1px solid var(--rule-soft);
  font-family:var(--mono);font-size:.79rem;line-height:1.52;color:var(--ink);overflow-wrap:anywhere
}
.res li:last-child,.events li:last-child{border-bottom:none}
.res b{font-weight:600;color:var(--pine-deep)}
.res em{font-style:normal;color:var(--ink-mute);margin-left:.35rem}
.res code{
  display:block;margin-top:.28rem;padding:.26rem .5rem;background:var(--paper-3);border-radius:3px;
  color:var(--ink-soft);font-family:var(--mono);font-size:.74rem
}
.res .dirty{
  padding:.55rem .8rem;margin:.25rem 0;background:var(--rust-soft);
  border:1px solid rgba(143,45,30,.22);border-left:3px solid var(--rust);border-radius:0 3px 3px 0
}
.res .dirty b,.res .dirty em{color:var(--rust)}
.res .dirty code{background:color-mix(in srgb,var(--rust) 9%,var(--paper-2));color:var(--ink)}
.events time{color:var(--pine);font-weight:500;margin-right:.65rem;white-space:nowrap;font-variant-numeric:tabular-nums}
.foot{
  margin:0;padding:.75rem 1.6rem;background:var(--paper-2);border-top:1px solid var(--rule);
  font-family:var(--mono);font-size:var(--micro);letter-spacing:.03em;color:var(--ink-mute)
}
@media (max-width:70rem){.block,.block.main{grid-column:span 3}.block.last{grid-column:1/-1}}
@media (max-width:64rem){
  thead{display:none}
  tr{display:block;padding:.65rem 0;border-bottom:1px solid var(--rule)}
  tbody tr:hover td{background:transparent}
  td{display:block;border:0;padding:.14rem 0}
  td:empty{display:none}
  td[data-label]::before{
    content:attr(data-label);margin-right:.6rem;color:var(--ink-mute);
    font-family:var(--mono);font-size:.7rem;font-weight:600;text-transform:uppercase;letter-spacing:.1em
  }
}
@media (max-width:44rem){
  .block,.block.main{grid-column:1/-1}
  .plate{grid-template-columns:auto 1fr;padding:1rem 1.2rem}
  .lamp{grid-row:1}
  .folder{grid-column:1/-1;order:2}
  .lampword{grid-column:1/-1;grid-row:auto;justify-self:start;order:3;margin-top:.35rem}
  .counts{grid-template-columns:repeat(2,minmax(0,1fr))}
  .count{padding:.8rem 1.2rem;border-bottom:1px solid var(--rule)}
  .count:nth-child(2n){border-right:none}
  .count:nth-child(n+3){border-bottom:none}
  .block,.foot,.note,.error{padding-left:1.2rem;padding-right:1.2rem}
  .factory{box-shadow:4px 4px 0 var(--shadow,var(--pine))}
}
@media print{.grain{display:none}.factory{box-shadow:none;break-inside:avoid}}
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


ICON = ("data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20viewBox='0%200%2064%2064'%3E"
        "%3Crect%20width='64'%20height='64'%20rx='13'%20fill='%232c4734'/%3E"
        "%3Ctext%20x='32'%20y='46'%20font-family='Georgia,serif'%20font-size='42'%20fill='%23f2eee4'"
        "%20text-anchor='middle'%3EW%3C/text%3E%3C/svg%3E")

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
            '<link rel="icon" href="%s">'
            '<title>%s%s — factory view</title>'
            '<noscript><meta http-equiv="refresh" content="%d"></noscript><style>%s</style></head><body>'
            '<div class="grain" aria-hidden="true"></div>'
            '<header class="top"><div class="brand"><h1>Walden<span class="mark">§</span></h1>'
            '<span class="tag">Factory view</span></div>'
            '<p>read at <span id="read">%s</span> · again every %d s · it changes nothing</p></header>'
            '<p class="stale" id="stale" role="alert" hidden>The page could not be read again: what you see is the '
            "last reading. Is bin/view.py still running?</p>"
            '<main id="view">%s</main><script>%s</script></body></html>'
            % (every, ICON, esc(mark), esc(" · ".join(names)), every, STYLE, esc(clock), every,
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


class Server(http.server.ThreadingHTTPServer):
    def server_bind(self):
        # Not HTTPServer.server_bind: it asks a resolver for the name of the address, which takes
        # half a minute on some machines, before the page answers. Nothing here uses that name.
        socketserver.TCPServer.server_bind(self)
        self.server_name, self.server_port = self.server_address[:2]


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
        server = Server(("127.0.0.1", port), Handler)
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
