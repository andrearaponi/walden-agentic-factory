package tools

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// AgentRow holds aggregated tool-call counts and durations for one (agent, cli) pair or Total.
type AgentRow struct {
	Agent          string
	CLI            string // "pi", "claude", or "" for Total
	Sessions       int
	Responses      int
	Calls          int
	Succeeded      int
	Failed         int
	Timeouts       int
	Repeated       int
	SummedDuration time.Duration
	MergedDuration time.Duration
}

// KindRow holds aggregated shell tool-call counts and durations for one factory.cmd.kind or Total.
type KindRow struct {
	Kind           string
	Calls          int
	Succeeded      int
	Failed         int
	Timeouts       int
	Repeated       int
	SummedDuration time.Duration
	MergedDuration time.Duration
}

// ToolRow holds aggregated tool-call counts and durations for one tool name or Total.
type ToolRow struct {
	Tool           string
	Calls          int
	Succeeded      int
	Failed         int
	Timeouts       int
	Repeated       int
	SummedDuration time.Duration
	MergedDuration time.Duration
}

// FailureRow holds the count of failed tool calls for one metadata-only error.type.
type FailureRow struct {
	ErrorType string
	Calls     int
}

// Report holds the deterministic, self-reconciling tables and footer counts.
type Report struct {
	AgentRows       []AgentRow
	AgentTotal      AgentRow
	KindRows        []KindRow
	KindTotal       KindRow
	ToolRows        []ToolRow
	ToolTotal       ToolRow
	FailureRows     []FailureRow
	FailureTotal    int
	Unresolved      int
	SearchedFolders []string
}

// MergedDuration computes the total duration covered by the union of non-empty
// [StartNano, EndNano] intervals without mutating the caller's slice.
func MergedDuration(intervals []Interval) time.Duration {
	valid := make([]Interval, 0, len(intervals))
	for _, iv := range intervals {
		if iv.EndNano > iv.StartNano {
			valid = append(valid, iv)
		}
	}
	if len(valid) == 0 {
		return 0
	}
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].StartNano != valid[j].StartNano {
			return valid[i].StartNano < valid[j].StartNano
		}
		return valid[i].EndNano < valid[j].EndNano
	})

	curStart, curEnd := valid[0].StartNano, valid[0].EndNano
	var total uint64
	for _, iv := range valid[1:] {
		if iv.StartNano <= curEnd {
			if iv.EndNano > curEnd {
				curEnd = iv.EndNano
			}
		} else {
			total += curEnd - curStart
			curStart, curEnd = iv.StartNano, iv.EndNano
		}
	}
	total += curEnd - curStart
	if total > uint64(math.MaxInt64) {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(total)
}

func agentLabel(s SessionSummary) string {
	if s.Agent != "" {
		return s.Agent
	}
	limit := 8
	if s.Kind == "pi" {
		limit = 19
	}
	runes := []rune(s.File)
	if len(runes) > limit {
		return string(runes[:limit])
	}
	return s.File
}

func classificationKey(c ToolCallRecord) string {
	if c.CmdKind != "" {
		return "cmd:" + c.CmdKind
	}
	return "tool:" + c.Tool
}

type agentKey struct {
	agent string
	cli   string
}

type agentAcc struct {
	row       AgentRow
	intervals []Interval
}

type kindAcc struct {
	row       KindRow
	intervals []Interval
}

type toolAcc struct {
	row       ToolRow
	intervals []Interval
}

// Aggregate builds a deterministic Report from session summaries without mutating
// summaries, any SessionSummary.Calls slice, or searchedFolders.
func Aggregate(summaries []SessionSummary, searchedFolders []string) *Report {
	foldersCopy := make([]string, len(searchedFolders))
	copy(foldersCopy, searchedFolders)

	agents := make(map[agentKey]*agentAcc)
	kinds := make(map[string]*kindAcc)
	tools := make(map[string]*toolAcc)
	failures := make(map[string]int)

	var (
		totalAgent     = AgentRow{Agent: "Total"}
		totalIntervals []Interval
		totalKind      = KindRow{Kind: "Total"}
		kindIntervals  []Interval
		totalTool      = ToolRow{Tool: "Total"}
		totalFailed    int
		totalUnres     int
	)

	for _, s := range summaries {
		label := agentLabel(s)
		ak := agentKey{agent: label, cli: s.Kind}
		aa, exists := agents[ak]
		if !exists {
			aa = &agentAcc{row: AgentRow{Agent: label, CLI: s.Kind}}
			agents[ak] = aa
		}
		aa.row.Sessions++
		aa.row.Responses += s.Responses
		totalAgent.Sessions++
		totalAgent.Responses += s.Responses
		totalUnres += s.Unresolved

		prevKey := ""
		hasPrev := false
		for _, c := range s.Calls {
			key := classificationKey(c)
			repeated := hasPrev && key == prevKey
			prevKey = key
			hasPrev = true

			dur := c.Duration
			if dur < 0 {
				dur = 0
			}
			succeeded := 0
			failed := 0
			timeouts := 0
			if c.Failed {
				failed = 1
				if c.TimedOut {
					timeouts = 1
				}
				errType := c.ErrorType
				if errType == "" {
					errType = "unknown"
				}
				failures[errType]++
				totalFailed++
			} else {
				succeeded = 1
			}
			repInc := 0
			if repeated {
				repInc = 1
			}

			aa.row.Calls++
			aa.row.Succeeded += succeeded
			aa.row.Failed += failed
			aa.row.Timeouts += timeouts
			aa.row.Repeated += repInc
			aa.row.SummedDuration += dur

			totalAgent.Calls++
			totalAgent.Succeeded += succeeded
			totalAgent.Failed += failed
			totalAgent.Timeouts += timeouts
			totalAgent.Repeated += repInc
			totalAgent.SummedDuration += dur

			if c.HasInterval {
				aa.intervals = append(aa.intervals, c.Interval)
				totalIntervals = append(totalIntervals, c.Interval)
			}

			if c.CmdKind != "" {
				ka, ok := kinds[c.CmdKind]
				if !ok {
					ka = &kindAcc{row: KindRow{Kind: c.CmdKind}}
					kinds[c.CmdKind] = ka
				}
				ka.row.Calls++
				ka.row.Succeeded += succeeded
				ka.row.Failed += failed
				ka.row.Timeouts += timeouts
				ka.row.Repeated += repInc
				ka.row.SummedDuration += dur

				totalKind.Calls++
				totalKind.Succeeded += succeeded
				totalKind.Failed += failed
				totalKind.Timeouts += timeouts
				totalKind.Repeated += repInc
				totalKind.SummedDuration += dur

				if c.HasInterval {
					ka.intervals = append(ka.intervals, c.Interval)
					kindIntervals = append(kindIntervals, c.Interval)
				}
			}

			ta, ok := tools[c.Tool]
			if !ok {
				ta = &toolAcc{row: ToolRow{Tool: c.Tool}}
				tools[c.Tool] = ta
			}
			ta.row.Calls++
			ta.row.Succeeded += succeeded
			ta.row.Failed += failed
			ta.row.Timeouts += timeouts
			ta.row.Repeated += repInc
			ta.row.SummedDuration += dur

			totalTool.Calls++
			totalTool.Succeeded += succeeded
			totalTool.Failed += failed
			totalTool.Timeouts += timeouts
			totalTool.Repeated += repInc
			totalTool.SummedDuration += dur

			if c.HasInterval {
				ta.intervals = append(ta.intervals, c.Interval)
			}
		}
	}

	totalAgent.MergedDuration = MergedDuration(totalIntervals)
	totalKind.MergedDuration = MergedDuration(kindIntervals)
	totalTool.MergedDuration = totalAgent.MergedDuration

	agentRows := make([]AgentRow, 0, len(agents))
	for _, aa := range agents {
		aa.row.MergedDuration = MergedDuration(aa.intervals)
		agentRows = append(agentRows, aa.row)
	}
	sort.Slice(agentRows, func(i, j int) bool {
		if agentRows[i].Calls != agentRows[j].Calls {
			return agentRows[i].Calls > agentRows[j].Calls
		}
		if agentRows[i].Agent != agentRows[j].Agent {
			return agentRows[i].Agent < agentRows[j].Agent
		}
		return agentRows[i].CLI < agentRows[j].CLI
	})

	kindRows := make([]KindRow, 0, len(kinds))
	for _, ka := range kinds {
		ka.row.MergedDuration = MergedDuration(ka.intervals)
		kindRows = append(kindRows, ka.row)
	}
	sort.Slice(kindRows, func(i, j int) bool {
		if kindRows[i].Calls != kindRows[j].Calls {
			return kindRows[i].Calls > kindRows[j].Calls
		}
		return kindRows[i].Kind < kindRows[j].Kind
	})

	toolRows := make([]ToolRow, 0, len(tools))
	for _, ta := range tools {
		ta.row.MergedDuration = MergedDuration(ta.intervals)
		toolRows = append(toolRows, ta.row)
	}
	sort.Slice(toolRows, func(i, j int) bool {
		if toolRows[i].Calls != toolRows[j].Calls {
			return toolRows[i].Calls > toolRows[j].Calls
		}
		return toolRows[i].Tool < toolRows[j].Tool
	})

	failureRows := make([]FailureRow, 0, len(failures))
	for errType, count := range failures {
		failureRows = append(failureRows, FailureRow{ErrorType: errType, Calls: count})
	}
	sort.Slice(failureRows, func(i, j int) bool {
		if failureRows[i].Calls != failureRows[j].Calls {
			return failureRows[i].Calls > failureRows[j].Calls
		}
		return failureRows[i].ErrorType < failureRows[j].ErrorType
	})

	return &Report{
		AgentRows:       agentRows,
		AgentTotal:      totalAgent,
		KindRows:        kindRows,
		KindTotal:       totalKind,
		ToolRows:        toolRows,
		ToolTotal:       totalTool,
		FailureRows:     failureRows,
		FailureTotal:    totalFailed,
		Unresolved:      totalUnres,
		SearchedFolders: foldersCopy,
	}
}

func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for i := 0; i < len(s); i++ {
		if s[i] == ' ' {
			if prevSpace {
				continue
			}
			prevSpace = true
		} else {
			prevSpace = false
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func formatTableLine(cells []string) string {
	return collapseSpaces("| " + strings.Join(cells, " | ") + " |")
}

// Format writes rep as Markdown tables (By agent, By command kind, By tool,
// and Failures when Failed > 0) with %.1fs durations and neutral footer notes.
func Format(w io.Writer, rep *Report) error {
	if rep == nil {
		rep = &Report{}
	}

	var buf bytes.Buffer

	// ## By agent
	buf.WriteString("## By agent\n\n")
	buf.WriteString(formatTableLine([]string{
		"Agent", "CLI", "Sessions", "Responses", "Calls",
		"Succeeded", "Failed", "Timeouts", "Repeated",
		"Summed duration", "Merged duration",
	}))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine([]string{
		"---", "---", "---", "---", "---",
		"---", "---", "---", "---",
		"---", "---",
	}))
	buf.WriteByte('\n')
	for _, r := range rep.AgentRows {
		buf.WriteString(formatTableLine([]string{
			r.Agent, r.CLI,
			strconv.Itoa(r.Sessions), strconv.Itoa(r.Responses),
			strconv.Itoa(r.Calls), strconv.Itoa(r.Succeeded),
			strconv.Itoa(r.Failed), strconv.Itoa(r.Timeouts),
			strconv.Itoa(r.Repeated),
			formatDuration(r.SummedDuration), formatDuration(r.MergedDuration),
		}))
		buf.WriteByte('\n')
	}
	buf.WriteString(formatTableLine([]string{
		"Total", "",
		strconv.Itoa(rep.AgentTotal.Sessions), strconv.Itoa(rep.AgentTotal.Responses),
		strconv.Itoa(rep.AgentTotal.Calls), strconv.Itoa(rep.AgentTotal.Succeeded),
		strconv.Itoa(rep.AgentTotal.Failed), strconv.Itoa(rep.AgentTotal.Timeouts),
		strconv.Itoa(rep.AgentTotal.Repeated),
		formatDuration(rep.AgentTotal.SummedDuration), formatDuration(rep.AgentTotal.MergedDuration),
	}))
	buf.WriteByte('\n')

	// ## By command kind
	buf.WriteString("\n## By command kind\n\n")
	buf.WriteString(formatTableLine([]string{
		"Kind", "Calls", "Succeeded", "Failed", "Timeouts", "Repeated",
		"Summed duration", "Merged duration",
	}))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine([]string{
		"---", "---", "---", "---", "---", "---", "---", "---",
	}))
	buf.WriteByte('\n')
	for _, r := range rep.KindRows {
		buf.WriteString(formatTableLine([]string{
			r.Kind,
			strconv.Itoa(r.Calls), strconv.Itoa(r.Succeeded),
			strconv.Itoa(r.Failed), strconv.Itoa(r.Timeouts),
			strconv.Itoa(r.Repeated),
			formatDuration(r.SummedDuration), formatDuration(r.MergedDuration),
		}))
		buf.WriteByte('\n')
	}
	buf.WriteString(formatTableLine([]string{
		"Total",
		strconv.Itoa(rep.KindTotal.Calls), strconv.Itoa(rep.KindTotal.Succeeded),
		strconv.Itoa(rep.KindTotal.Failed), strconv.Itoa(rep.KindTotal.Timeouts),
		strconv.Itoa(rep.KindTotal.Repeated),
		formatDuration(rep.KindTotal.SummedDuration), formatDuration(rep.KindTotal.MergedDuration),
	}))
	buf.WriteByte('\n')

	// ## By tool
	buf.WriteString("\n## By tool\n\n")
	buf.WriteString(formatTableLine([]string{
		"Tool", "Calls", "Succeeded", "Failed", "Timeouts", "Repeated",
		"Summed duration", "Merged duration",
	}))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine([]string{
		"---", "---", "---", "---", "---", "---", "---", "---",
	}))
	buf.WriteByte('\n')
	for _, r := range rep.ToolRows {
		buf.WriteString(formatTableLine([]string{
			r.Tool,
			strconv.Itoa(r.Calls), strconv.Itoa(r.Succeeded),
			strconv.Itoa(r.Failed), strconv.Itoa(r.Timeouts),
			strconv.Itoa(r.Repeated),
			formatDuration(r.SummedDuration), formatDuration(r.MergedDuration),
		}))
		buf.WriteByte('\n')
	}
	buf.WriteString(formatTableLine([]string{
		"Total",
		strconv.Itoa(rep.ToolTotal.Calls), strconv.Itoa(rep.ToolTotal.Succeeded),
		strconv.Itoa(rep.ToolTotal.Failed), strconv.Itoa(rep.ToolTotal.Timeouts),
		strconv.Itoa(rep.ToolTotal.Repeated),
		formatDuration(rep.ToolTotal.SummedDuration), formatDuration(rep.ToolTotal.MergedDuration),
	}))
	buf.WriteByte('\n')

	// ## Failures (omitted when Failed == 0)
	if rep.FailureTotal > 0 {
		buf.WriteString("\n## Failures\n\n")
		buf.WriteString(formatTableLine([]string{"Error type", "Calls"}))
		buf.WriteByte('\n')
		buf.WriteString(formatTableLine([]string{"---", "---"}))
		buf.WriteByte('\n')
		for _, r := range rep.FailureRows {
			buf.WriteString(formatTableLine([]string{r.ErrorType, strconv.Itoa(r.Calls)}))
			buf.WriteByte('\n')
		}
		buf.WriteString(formatTableLine([]string{"Total", strconv.Itoa(rep.FailureTotal)}))
		buf.WriteByte('\n')
	}

	// Footer notes
	if rep.Unresolved > 0 {
		fmt.Fprintf(&buf, "\n+ %d tool call(s) without a result yet are not included in the counts or durations.\n", rep.Unresolved)
	}
	buf.WriteString("\nSummed duration adds individual call durations across concurrent calls and agents; it is not elapsed round time. Merged duration is the union of call intervals. Timeouts are included in Failed. No cost per tool is estimated, and repeated counts are factual observations of consecutive same-kind calls within a session.\n")

	_, err := w.Write(buf.Bytes())
	return err
}
