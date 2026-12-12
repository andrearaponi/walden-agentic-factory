// Package costs reads pi and Claude Code agent session files strictly read-only
// and formats per-agent usage and estimated cost tables as Markdown.
package costs

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// Options configures a read-only session cost lookup.
type Options struct {
	TargetDir         string                      // target folder (--cwd else --factory else binary parent)
	PiSessionsDir     string                      // optional --pi-sessions override
	ClaudeProjectsDir string                      // optional --claude-projects override
	Since             *time.Time                  // optional --since cutoff instant
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
}

// Row holds aggregated usage and cost totals for one (agent, cli) pair or the Total row.
type Row struct {
	Agent       string
	CLI         string // "pi", "claude", or "" for Total
	Models      map[string]int
	Sessions    int
	Costed      int
	Cost        float64
	First       *time.Time
	Last        *time.Time
	Responses   int
	Tools       int
	Compactions int
	Output      int64
	CacheWrite  int64
	CacheRead   int64
	Input       int64
}

// Report holds the sorted agent rows, overall totals, and deduplicated searched folders.
type Report struct {
	Rows            []Row // sorted by Output desc, Agent asc, CLI asc
	Total           Row
	SearchedFolders []string // deduplicated searched folder paths in discovery order
}

// ErrNoSessions is returned by Read when no session with a counted response is found.
type ErrNoSessions struct {
	Since   bool
	Folders []string
}

func (e *ErrNoSessions) Error() string {
	var b strings.Builder
	if e.Since {
		b.WriteString("no session with a response since then in:")
	} else {
		b.WriteString("no session with a response in:")
	}
	for _, folder := range e.Folders {
		b.WriteString("\n  ")
		b.WriteString(folder)
	}
	return b.String()
}

// ExpandTilde expands a leading "~" or "~/" using HOME from lookupEnv
// (falling back to os.UserHomeDir when unset or empty).
func ExpandTilde(path string, lookupEnv func(string) (string, bool)) string {
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return path
	}
	lookup := lookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	home, ok := lookup("HOME")
	if !ok || home == "" {
		home, _ = os.UserHomeDir()
	}
	if path == "~" {
		return home
	}
	return filepath.Join(home, path[2:])
}

// ResolvePaths expands a leading tilde on target, converts it to an absolute path,
// and resolves ancestor symlinks via a prefix walk (matching os.path.realpath even
// when trailing path segments do not exist on disk).
func ResolvePaths(target string, lookupEnv func(string) (string, bool)) (absPath, realPath string, err error) {
	expanded := ExpandTilde(target, lookupEnv)
	absPath, err = filepath.Abs(expanded)
	if err != nil {
		return "", "", err
	}
	return absPath, evalSymlinksPrefix(absPath), nil
}

func evalSymlinksPrefix(absPath string) string {
	if resolved, err := filepath.EvalSymlinks(absPath); err == nil {
		return resolved
	}
	var tail []string
	cur := absPath
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return absPath
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...)
		}
	}
}

func isSinceShape(s string) bool {
	if len(s) != 16 {
		return false
	}
	for i := 0; i < 16; i++ {
		switch i {
		case 4, 7:
			if s[i] != '-' {
				return false
			}
		case 10:
			if s[i] != ' ' {
				return false
			}
		case 13:
			if s[i] != ':' {
				return false
			}
		default:
			if s[i] < '0' || s[i] > '9' {
				return false
			}
		}
	}
	return true
}

// ParseSince parses a strict 16-character "YYYY-MM-DD HH:MM" local timestamp in zone
// (defaulting to view.MachineZone() when zone is nil).
func ParseSince(text string, zone *time.Location) (time.Time, error) {
	if zone == nil {
		zone = view.MachineZone()
	}
	if !isSinceShape(text) {
		return time.Time{}, fmt.Errorf(`--since takes a local time as "YYYY-MM-DD HH:MM", not %q`, text)
	}
	t, err := time.ParseInLocation("2006-01-02 15:04", text, zone)
	if err != nil {
		return time.Time{}, fmt.Errorf(`--since takes a local time as "YYYY-MM-DD HH:MM", not %q`, text)
	}
	return t, nil
}

// Read discovers and reads pi and Claude Code session files for opts.TargetDir
// strictly read-only, skipping unreadable files and zero-response sessions.
func Read(opts Options) (*Report, error) {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	absPath, realPath, err := ResolvePaths(opts.TargetDir, lookup)
	if err != nil {
		return nil, err
	}
	discOpts := sessions.DiscoverOptions{
		LookupEnv:         lookup,
		PiSessionsDir:     ExpandTilde(opts.PiSessionsDir, lookup),
		ClaudeProjectsDir: ExpandTilde(opts.ClaudeProjectsDir, lookup),
	}

	folderRefs := sessions.DiscoverFolders(absPath, realPath, discOpts)
	searchedFolders := make([]string, 0, len(folderRefs))
	seenFolder := make(map[string]struct{}, len(folderRefs))
	for _, ref := range folderRefs {
		if _, exists := seenFolder[ref.Path]; !exists {
			seenFolder[ref.Path] = struct{}{}
			searchedFolders = append(searchedFolders, ref.Path)
		}
	}

	fileRefs := sessions.DiscoverFiles(absPath, realPath, discOpts)
	readOpts := sessions.ReadUsageOptions{
		Since:            opts.Since,
		IncludeSubagents: true,
	}

	var summaries []sessions.UsageSummary
	for _, ref := range fileRefs {
		sum, err := sessions.ReadUsage(ref.Kind, ref.Path, readOpts)
		if err != nil {
			continue
		}
		if sum.Responses == 0 {
			continue
		}
		summaries = append(summaries, sum)
	}
	if len(summaries) == 0 {
		return nil, &ErrNoSessions{
			Since:   opts.Since != nil,
			Folders: searchedFolders,
		}
	}
	return Aggregate(summaries, searchedFolders), nil
}

type groupKey struct {
	agent string
	cli   string
}

func agentLabel(s sessions.UsageSummary) string {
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

func accumulate(row *Row, s sessions.UsageSummary) {
	row.Sessions++
	if row.Models == nil {
		row.Models = make(map[string]int)
	}
	for m, n := range s.Models {
		row.Models[m] += n
	}
	row.Responses += s.Responses
	row.Tools += s.Tools
	row.Compactions += s.Compactions
	row.Output += s.Output
	row.CacheWrite += s.CacheWrite
	row.CacheRead += s.CacheRead
	row.Input += s.Input
	if s.First != nil {
		t := *s.First
		if row.First == nil || t.Before(*row.First) {
			cp := t
			row.First = &cp
		}
	}
	if s.Last != nil {
		t := *s.Last
		if row.Last == nil || t.After(*row.Last) {
			cp := t
			row.Last = &cp
		}
	}
	if s.Cost != nil {
		row.Costed++
		row.Cost += *s.Cost
	}
}

// Aggregate groups non-empty session usage summaries by (agent, cli) and computes
// sorted rows and overall totals.
func Aggregate(summaries []sessions.UsageSummary, searchedFolders []string) *Report {
	groups := make(map[groupKey]*Row)
	total := Row{
		Agent:  "Total",
		Models: make(map[string]int),
	}
	for _, s := range summaries {
		if s.Responses == 0 {
			continue
		}
		key := groupKey{agent: agentLabel(s), cli: s.Kind}
		row, ok := groups[key]
		if !ok {
			row = &Row{
				Agent:  key.agent,
				CLI:    key.cli,
				Models: make(map[string]int),
			}
			groups[key] = row
		}
		accumulate(row, s)
		accumulate(&total, s)
	}

	rows := make([]Row, 0, len(groups))
	for _, row := range groups {
		rows = append(rows, *row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Output != rows[j].Output {
			return rows[i].Output > rows[j].Output
		}
		if rows[i].Agent != rows[j].Agent {
			return rows[i].Agent < rows[j].Agent
		}
		return rows[i].CLI < rows[j].CLI
	})

	return &Report{
		Rows:            rows,
		Total:           total,
		SearchedFolders: append([]string(nil), searchedFolders...),
	}
}

func formatModels(models map[string]int) string {
	type modelCount struct {
		name  string
		count int
	}
	items := make([]modelCount, 0, len(models))
	for name, count := range models {
		items = append(items, modelCount{name: name, count: count})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].count != items[j].count {
			return items[i].count > items[j].count
		}
		return items[i].name < items[j].name
	})
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.name
	}
	return strings.Join(names, ", ")
}

func formatMinutes(t *time.Time, zone *time.Location) string {
	if t == nil {
		return ""
	}
	return t.In(zone).Format("2006-01-02 15:04")
}

func normalizeZero(v float64) float64 {
	if v == 0 || (v < 0 && v > -0.005) {
		return 0
	}
	return v
}

func formatCost(row Row) string {
	if row.Costed == 0 {
		if row.Sessions > 0 {
			return "?"
		}
		return ""
	}
	v := normalizeZero(row.Cost)
	if row.Costed < row.Sessions {
		return fmt.Sprintf("%.2f +", v)
	}
	return fmt.Sprintf("%.2f", v)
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

func rowCells(first string, row Row, models string, zone *time.Location, formatTokens func(int64) string) []string {
	return []string{
		first,
		row.CLI,
		models,
		strconv.Itoa(row.Sessions),
		formatMinutes(row.First, zone),
		formatMinutes(row.Last, zone),
		strconv.Itoa(row.Responses),
		strconv.Itoa(row.Tools),
		formatTokens(row.Output),
		formatTokens(row.CacheWrite),
		formatTokens(row.CacheRead),
		formatTokens(row.Input),
		strconv.Itoa(row.Compactions),
		formatCost(row),
	}
}

func formatTableLine(cells []string) string {
	return collapseSpaces("| " + strings.Join(cells, " | ") + " |")
}

// Format renders rep as the 14-column Markdown table and footer notes in zone
// (defaulting to view.MachineZone() when zone is nil).
func Format(w io.Writer, rep *Report, zone *time.Location) error {
	if rep == nil {
		rep = &Report{}
	}
	if zone == nil {
		zone = view.MachineZone()
	}

	unit := "thousands"
	formatTokens := func(n int64) string {
		return fmt.Sprintf("%.1fK", float64(n)/1e3)
	}
	if rep.Total.Output >= 1_000_000 {
		unit = "millions"
		formatTokens = func(n int64) string {
			return fmt.Sprintf("%.2fM", float64(n)/1e6)
		}
	}

	head := []string{
		"Agent", "CLI", "Models", "Sessions", "From", "To",
		"Responses", "Tool calls", "Output", "Cache written",
		"Cache read", "Input", "Compactions", "Cost (est.)",
	}
	sep := []string{
		"---", "---", "---", "---", "---", "---",
		"---", "---", "---", "---", "---", "---", "---", "---",
	}

	var buf bytes.Buffer
	buf.WriteString(formatTableLine(head))
	buf.WriteByte('\n')
	buf.WriteString(formatTableLine(sep))
	buf.WriteByte('\n')
	for _, row := range rep.Rows {
		cells := rowCells(row.Agent, row, formatModels(row.Models), zone, formatTokens)
		buf.WriteString(formatTableLine(cells))
		buf.WriteByte('\n')
	}
	totalRow := rep.Total
	totalRow.CLI = ""
	buf.WriteString(formatTableLine(rowCells("Total", totalRow, "", zone, formatTokens)))
	buf.WriteByte('\n')

	missing := rep.Total.Sessions - rep.Total.Costed
	if missing > 0 {
		fmt.Fprintf(&buf, "\n+ %d session(s) are not in the cost: Claude Code writes the cost of a session when the session ends, and for the whole session. A session still open, or one that started before --since, has none here. ? means that none of the agent's sessions has one.\n", missing)
	}
	fmt.Fprintf(&buf, "\nTokens in %s. The cost is what each CLI estimated at list prices: with a subscription it is an equivalent, not a bill.\n", unit)

	_, err := w.Write(buf.Bytes())
	return err
}
