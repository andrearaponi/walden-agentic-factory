// Package web implements the read-only loopback HTTP browser view (factory view),
// its response caching, security headers with SHA-256 CSP, and Walden HTML page.
package web

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/status"
)

// Entry is one factory folder's reading in /status.json and Page.
type Entry struct {
	Folder string       `json:"folder"`
	Data   *status.Data `json:"data,omitempty"`
	Error  string       `json:"error,omitempty"`
}

const (
	// Style is the exact inline stylesheet embedded in Page.
	Style = `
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
.health .sub{padding-left:.9rem}
.progress{overflow-wrap:anywhere}
.progress .facts{margin:0;font-family:var(--mono);font-size:.8rem;line-height:1.5}
.progress .facts div{
  display:grid;grid-template-columns:8.5rem minmax(0,1fr);gap:0 .8rem;padding:.18rem 0;
  border-bottom:1px solid var(--rule-soft);break-inside:avoid
}
.progress dt{font-size:var(--micro);font-weight:600;text-transform:uppercase;letter-spacing:.1em;color:var(--ink-mute)}
.progress dd{margin:0;color:var(--ink);overflow-wrap:anywhere}
.progress table{margin-top:.95rem}
.progress caption{
  text-align:left;padding-bottom:.45rem;font-family:var(--mono);font-size:var(--micro);font-weight:700;
  text-transform:uppercase;letter-spacing:.14em;color:var(--pine-deep)
}
.progress th:nth-child(1){width:18%}
.progress th:nth-child(2){width:26%}
.progress th:nth-child(3){width:27%}
.progress th:nth-child(4){width:29%}
.progress td{padding:.25rem .9rem .25rem 0}
.progress .none{margin-top:.7rem}
.block details summary.sum,.block details[open] summary.sum{
  font-family:var(--mono);font-size:var(--micro);font-weight:600;text-transform:none;letter-spacing:0;
  margin:.1rem 0 0;padding:0;border:0;color:var(--pine-deep);overflow-wrap:anywhere
}
summary.sum~p{margin:.15rem 0 0;padding-left:.9rem}
.now{display:block;margin-top:.2rem;font-family:var(--mono);font-size:var(--micro);color:var(--pine-deep);overflow-wrap:anywhere}
tr:has(+tr.more) td{border-bottom:0;padding-bottom:.2rem}
tr.more td{padding-top:0;font-size:.76rem;overflow-wrap:anywhere}
.more p{margin:0}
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
@media (min-width:1025px){.progress .facts{columns:2;column-gap:2.4rem}}
@media (max-width:64rem){
  .progress caption{display:block}
  .progress td{padding:.14rem 0}
  tr:has(+tr.more){border-bottom:0;padding-bottom:0}
  tr.more{padding-top:0}
}
@media (max-width:44rem){.progress .facts div{grid-template-columns:minmax(0,1fr)}}
@media print{.grain{display:none}.factory{box-shadow:none;break-inside:avoid}}
`

	// Script is the exact inline auto-refresh script embedded in Page.
	Script = `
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
`

	iconDataURI = "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20viewBox='0%200%2064%2064'%3E" +
		"%3Crect%20width='64'%20height='64'%20rx='13'%20fill='%232c4734'/%3E" +
		"%3Ctext%20x='32'%20y='46'%20font-family='Georgia,serif'%20font-size='42'%20fill='%23f2eee4'" +
		"%20text-anchor='middle'%3EW%3C/text%3E%3C/svg%3E"
)

var (
	cspPolicy string

	stepsOrder = map[string]int{
		"queued":         0,
		"preparation":    1,
		"reproduction":   2,
		"spec":           3,
		"round 0":        4,
		"implementation": 5,
		"review":         6,
		"ready":          7,
		"integrated":     8,
		"delivered":      9,
		"merged":         10,
		"done":           11,
		"dropped":        12,
	}
)

func init() {
	cspPolicy = fmt.Sprintf(
		"default-src 'none'; style-src %s; script-src %s; connect-src 'self'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		sha256Token(Style), sha256Token(Script),
	)
}

func sha256Token(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

// CSP returns the Content-Security-Policy header value matching Style and Script.
func CSP() string {
	return cspPolicy
}

// Age formats the elapsed time between asked and at ("YYYY-MM-DD HH:MM") as
// "<m> min", "<h> h <m> min", or "<d> d <h> h", or "" when missing, invalid, or
// asked is after at.
func Age(asked, at string) string {
	const layout = "2006-01-02 15:04"
	then, err := time.Parse(layout, asked)
	if err != nil {
		return ""
	}
	now, err := time.Parse(layout, at)
	if err != nil {
		return ""
	}
	if now.Before(then) {
		return ""
	}
	return status.AgeWords(int(now.Sub(then) / time.Minute))
}

func esc(s string) string {
	return html.EscapeString(s)
}

func shortPath(folder, home string) string {
	h := strings.TrimRight(home, "/")
	if h != "" && (folder == h || strings.HasPrefix(folder, h+"/")) {
		return "~" + folder[len(h):]
	}
	return folder
}

// Page renders the full HTML page for the given factory entries.
func Page(entries []Entry, clock string, every int, home string) string {
	waiting := 0
	attention := 0
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.Error != "" || entry.Data == nil {
			attention++
			names = append(names, filepath.Base(entry.Folder))
			continue
		}
		waiting += len(entry.Data.Waiting.Blocking)
		attention += len(entry.Data.Attention)
		name := entry.Data.Round
		if name == "" {
			name = filepath.Base(entry.Folder)
		}
		names = append(names, name)
	}
	mark := ""
	if waiting > 0 {
		mark = fmt.Sprintf("(%d) ", waiting)
	} else if attention > 0 {
		mark = "(!) "
	}

	var panels strings.Builder
	for i, entry := range entries {
		panels.WriteString(renderPanel(i, entry, home))
	}

	return fmt.Sprintf(
		`<!doctype html><html lang="en" data-every="%d"><head><meta charset="utf-8">`+
			`<meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex">`+
			`<link rel="icon" href="%s">`+
			`<title>%s%s — factory view</title>`+
			`<noscript><meta http-equiv="refresh" content="%d"></noscript><style>%s</style></head><body>`+
			`<div class="grain" aria-hidden="true"></div>`+
			`<header class="top"><div class="brand"><h1>Walden<span class="mark">§</span></h1>`+
			`<span class="tag">Factory view</span></div>`+
			`<p>read at <span id="read">%s</span> · again every %d s · it changes nothing</p></header>`+
			`<p class="stale" id="stale" role="alert" hidden>The page could not be read again: what you see is the last reading. Is factory view still running?</p>`+
			`<main id="view">%s</main><script>%s</script></body></html>`,
		every, iconDataURI, esc(mark), esc(strings.Join(names, " · ")),
		every, Style, esc(clock), every, panels.String(), Script,
	)
}

func renderPanel(index int, entry Entry, home string) string {
	id := fmt.Sprintf("f%d", index)
	if entry.Error != "" || entry.Data == nil {
		title := filepath.Base(entry.Folder)
		if title == "" || title == "." {
			title = entry.Folder
		}
		return fmt.Sprintf(
			`<section class="factory is-broken" aria-labelledby="%s"><header class="plate">`+
				`<span class="lamp" aria-hidden="true"></span><h2 id="%s">%s</h2><p class="lampword">not read</p>`+
				`<p class="folder">%s</p></header><p class="error">%s</p></section>`,
			id, id, esc(title), esc(shortPath(entry.Folder, home)), esc(entry.Error),
		)
	}
	d := entry.Data
	blocking := d.Waiting.Blocking
	others := d.Waiting.NonBlocking
	working, unknown := 0, 0
	for _, ag := range d.Agents {
		switch ag.Status {
		case "working":
			working++
		case "unknown", "?":
			unknown++
		}
	}
	openItems := 0
	for _, it := range d.Items {
		if it.Open {
			openItems++
		}
	}

	stateClass, word := "is-quiet", "quiet"
	switch {
	case len(blocking) > 0:
		stateClass, word = "is-waiting", "waiting on you"
	case len(d.Attention) > 0:
		stateClass, word = "is-attention", "attention"
	case d.PausedSince != nil:
		stateClass, word = "is-paused", "paused"
	case working > 0:
		stateClass, word = "is-working", "working"
	}

	var b strings.Builder
	fmt.Fprintf(&b,
		`<section class="factory %s" aria-labelledby="%s"><header class="plate"><span class="lamp" aria-hidden="true">`+
			`</span><h2 id="%s">%s</h2><p class="lampword">%s</p><p class="folder">%s</p></header>`,
		stateClass, id, id, esc(d.Round), word, esc(shortPath(entry.Folder, home)),
	)

	hotClass := ""
	if len(blocking) > 0 {
		hotClass = " hot"
	}
	badClass := ""
	if len(d.Attention) > 0 {
		badClass = " bad"
	}
	workingStr, workingLabel := "?", "agents working"
	if d.Herdr {
		workingStr = fmt.Sprintf("%d", working)
		if unknown > 0 {
			workingLabel += fmt.Sprintf(", %d unknown", unknown)
		}
	}
	fmt.Fprintf(&b,
		`<ul class="counts"><li class="count%s"><b>%d</b>waiting on you</li>`+
			`<li class="count%s"><b>%d</b>need attention</li>`+
			`<li class="count"><b>%d<small>/%d</small></b>items open</li>`+
			`<li class="count"><b>%s<small>/%d</small></b>%s</li></ul>`,
		hotClass, len(blocking), badClass, len(d.Attention), openItems, len(d.Items), workingStr, len(d.Agents), workingLabel,
	)

	if d.PausedSince != nil {
		fmt.Fprintf(&b, `<p class="note">Paused since %s.</p>`, esc(*d.PausedSince))
	}
	if !d.Herdr {
		b.WriteString(`<p class="note">Agent status is unavailable. Check the selected Herdr session.</p>`)
	}

	b.WriteString(`<div class="blocks">`)

	if d.Progress != nil {
		b.WriteString(renderProgress(id, d.Progress))
	}

	// Waiting on you
	b.WriteString(`<section class="block main"><h3>Waiting on you</h3>`)
	if len(blocking) > 0 {
		b.WriteString(renderQuestions(blocking, d.At, false))
	} else {
		b.WriteString(`<p class="none">Nothing waits on you.</p>`)
	}
	b.WriteString(`</section>`)

	// Attention
	b.WriteString(`<section class="block"><h3>Attention</h3>`)
	if len(d.Attention) > 0 {
		b.WriteString(`<ul class="alerts">`)
		for _, line := range d.Attention {
			fmt.Fprintf(&b, `<li>%s</li>`, esc(line))
		}
		b.WriteString(`</ul>`)
	} else {
		b.WriteString(`<p class="none">Nothing needs attention.</p>`)
	}
	b.WriteString(`</section>`)

	// Items
	b.WriteString(`<section class="block wide"><h3>Items</h3>`)
	if len(d.Items) > 0 {
		b.WriteString(renderItems(id, d.Items))
	} else {
		b.WriteString(`<p class="none">The board has no item.</p>`)
	}
	b.WriteString(`</section>`)

	// Health
	if len(d.Health) > 0 {
		b.WriteString(`<section class="block wide"><h3>Health</h3>`)
		b.WriteString(renderHealth(d.Health))
		b.WriteString(`</section>`)
	}

	// Agents
	b.WriteString(`<section class="block"><h3>Agents</h3>`)
	if len(d.Agents) > 0 {
		b.WriteString(renderAgents(d.Agents))
	} else {
		b.WriteString(`<p class="none">team.tsv has no agent.</p>`)
	}
	b.WriteString(`</section>`)

	// Exclusive resources
	b.WriteString(`<section class="block"><h3>Exclusive resources</h3>`)
	switch {
	case len(d.Resources) > 0:
		b.WriteString(renderResources(d.Resources))
	case d.ResourcesUnknown:
		b.WriteString(`<p class="none">Unknown: the lock folder cannot be listed.</p>`)
	default:
		b.WriteString(`<p class="none">None in use.</p>`)
	}
	b.WriteString(`</section>`)

	// Last events
	b.WriteString(`<section class="block last"><h3>Last events</h3>`)
	if len(d.Events) > 0 {
		b.WriteString(renderEvents(d.Events))
	} else {
		b.WriteString(`<p class="none">The log is empty.</p>`)
	}
	b.WriteString(`</section>`)

	// Non-blocking questions in collapsible details
	if len(others) > 0 {
		fmt.Fprintf(&b,
			`<section class="block wide"><details id="%s-others"><summary>Not blocking, or decided by default (%d)</summary>%s</details></section>`,
			id, len(others), renderQuestions(others, d.At, true),
		)
	}

	at := d.At
	if at == "" {
		at = "?"
	}
	fmt.Fprintf(&b, `</div><p class="foot">%.1f GB free on the disk of the folder · read by factory status at %s</p></section>`,
		d.DiskFreeGB, esc(at))
	return b.String()
}

func renderQuestions(found []status.Question, at string, quiet bool) string {
	var b strings.Builder
	cls := "questions"
	if quiet {
		cls = "questions quiet"
	}
	fmt.Fprintf(&b, `<ol class="%s">`, cls)
	for _, q := range found {
		var head strings.Builder
		if q.Number != nil && *q.Number != "" {
			fmt.Fprintf(&head, `<b>%s</b>`, esc(*q.Number))
		}
		if q.Item != nil && *q.Item != "" {
			fmt.Fprintf(&head, `<span>%s</span>`, esc(*q.Item))
		}
		asked := ""
		if q.Asked != nil {
			asked = *q.Asked
		}
		if waited := Age(asked, at); waited != "" {
			fmt.Fprintf(&head, `<span class="age">waiting for %s</span>`, esc(waited))
		}
		if asked != "" {
			fmt.Fprintf(&head, `<span>asked %s</span>`, esc(asked))
		}
		b.WriteString(`<li>`)
		if head.Len() > 0 {
			fmt.Fprintf(&b, `<p class="qhead">%s</p>`, head.String())
		}
		fmt.Fprintf(&b, `<p class="qtext">%s</p></li>`, esc(q.Text))
	}
	b.WriteString(`</ol>`)
	return b.String()
}

func renderItems(panel string, found []status.Item) string {
	type indexed struct {
		idx  int
		item status.Item
	}
	rows := make([]indexed, len(found))
	for i, it := range found {
		rows[i] = indexed{idx: i, item: it}
	}
	stepRank := func(step string) int {
		if r, ok := stepsOrder[strings.ToLower(strings.TrimSpace(step))]; ok {
			return r
		}
		return -1
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.item.Over != b.item.Over {
			return !a.item.Over
		}
		ra, rb := stepRank(a.item.Step), stepRank(b.item.Step)
		if ra != rb {
			return ra > rb
		}
		return a.idx < b.idx
	})

	var b strings.Builder
	b.WriteString(`<table><thead><tr><th scope="col">Item</th><th scope="col">Step</th><th scope="col">Holder</th>` +
		`<th scope="col">Waiting for</th><th scope="col">Detail</th></tr></thead><tbody>`)
	for _, r := range rows {
		it := r.item
		step := it.Step
		detail := it.Phase
		if step != "" && strings.HasPrefix(strings.ToLower(it.Phase), strings.ToLower(step)) {
			detail = strings.TrimLeft(it.Phase[len(step):], " \t—–-:;,")
		}
		shownStep := step
		if shownStep == "" {
			shownStep = "?"
		}
		kind := "held"
		if it.Open {
			kind = "open"
		} else if it.Over {
			kind = "over"
		}
		fmt.Fprintf(&b,
			`<tr class="%s"><td><b>%s</b><small>%s</small></td><td><span class="step">%s</span>%s</td>`+
				`<td data-label="Holder">%s</td><td data-label="Waiting for">%s</td><td data-label="Detail">%s</td></tr>`,
			kind, esc(it.Item), esc(it.Feature), esc(shownStep), renderItemState(it.Progress), esc(it.Holder),
			esc(it.WaitingFor), esc(detail),
		)
		b.WriteString(renderItemMore(kind, fmt.Sprintf("%s-item-%d", panel, r.idx), it))
	}
	b.WriteString(`</tbody></table>`)
	return b.String()
}

// renderHealth writes the lines of the text with every name in full.
func renderHealth(entries []status.HealthEntry) string {
	var b strings.Builder
	b.WriteString(`<ul class="res health">`)
	for _, entry := range entries {
		b.WriteString(`<li>`)
		for i, l := range entry {
			if i == 0 {
				b.WriteString(`<div>`)
			} else {
				b.WriteString(`<div class="sub">`)
			}
			for _, p := range l.Parts {
				if p.Name {
					fmt.Fprintf(&b, `<b>%s</b>`, esc(p.Text))
				} else {
					b.WriteString(esc(p.Text))
				}
			}
			b.WriteString(`</div>`)
		}
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ul>`)
	return b.String()
}

func renderAgents(found []status.Agent) string {
	var b strings.Builder
	b.WriteString(`<ul class="agents">`)
	for _, ag := range found {
		st := ag.Status
		if st == "" {
			st = "?"
		}
		kind, said := "off", st
		switch st {
		case "working":
			kind, said = "working", "working"
		case "blocked":
			kind, said = "blocked", "blocked: check the terminal for a question or approval"
		case "error":
			kind, said = "blocked", "error: inspect the terminal"
		case "idle", "done":
			kind, said = "free", st+" (free)"
		}
		if ag.Cause != "" {
			kind, said = "off", st+": "+ag.Cause
		}
		if ag.TakenByPane != "" {
			kind = "off"
			said = fmt.Sprintf("not running: another agent has its name, in terminal %s", ag.TakenByPane)
		}
		fmt.Fprintf(&b, `<li class="%s"><b>%s</b> <span>%s</span> <span class="st">%s</span></li>`,
			kind, esc(ag.Name), esc(ag.Role), esc(said))
	}
	b.WriteString(`</ul>`)
	return b.String()
}

func renderResources(found []status.Resource) string {
	var b strings.Builder
	b.WriteString(`<ul class="res">`)
	for _, r := range found {
		if r.State == "dirty" {
			mark := "its mark cannot be read"
			if r.Mark != nil && *r.Mark != "" {
				mark = *r.Mark
			}
			fmt.Fprintf(&b, `<li class="dirty"><b>%s</b> <em>left dirty</em><code>%s</code></li>`,
				esc(r.Name), esc(mark))
		} else {
			by := r.By
			if by == "" {
				by = "somebody"
			}
			fmt.Fprintf(&b, `<li><b>%s</b> <em>held by %s</em><code>%s</code></li>`,
				esc(r.Name), esc(by), esc(r.Owner))
		}
	}
	b.WriteString(`</ul>`)
	return b.String()
}

func renderEvents(found []status.Event) string {
	var b strings.Builder
	b.WriteString(`<ol class="events">`)
	for _, ev := range found {
		b.WriteString(`<li>`)
		if ev.At != nil && *ev.At != "" {
			shownAt := *ev.At
			if len(shownAt) > 5 {
				shownAt = shownAt[5:]
			}
			fmt.Fprintf(&b, `<time>%s</time>`, esc(shownAt))
		}
		b.WriteString(esc(ev.Text))
		b.WriteString(`</li>`)
	}
	b.WriteString(`</ol>`)
	return b.String()
}
