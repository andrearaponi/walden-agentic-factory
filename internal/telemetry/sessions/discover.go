// Package sessions implements the Go session reader, cursor state, shell
// command analyzer, and telemetry.Source for pi and Claude Code agent sessions.
package sessions

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// FileRef identifies one session folder or session file and its CLI kind ("pi" or "claude").
type FileRef struct {
	Kind string // "pi" or "claude"
	Path string
}

// DiscoverOptions configures session folder and file discovery.
type DiscoverOptions struct {
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
	PiSessionsDir     string                      // overrides <home>/.pi/agent/sessions when non-empty
	ClaudeProjectsDir string                      // overrides <claudeConfig>/projects when non-empty
}

// UsageSummary holds read-only usage totals extracted from one session file
// (and its subagent files when IncludeSubagents is true).
type UsageSummary struct {
	Kind        string
	File        string // filepath.Base(path), matching scripts/session-costs.py
	Agent       string
	Models      map[string]int
	First       *time.Time
	Last        *time.Time
	Started     *time.Time // earliest response timestamp ignoring Since
	Responses   int
	Tools       int
	Compactions int
	Output      int64
	CacheWrite  int64
	CacheRead   int64
	Input       int64
	Cost        *float64 // non-nil (>= 0.0) for pi; nil for Claude when uncosted or Started < Since
}

// ReadUsageOptions controls read-only usage extraction for factory costs.
type ReadUsageOptions struct {
	Since            *time.Time
	IncludeSubagents bool // true for factory costs; false for telemetry export
}

func resolveHome(lookup func(string) (string, bool)) string {
	if v, ok := lookup("HOME"); ok && v != "" {
		return v
	}
	h, _ := os.UserHomeDir()
	return h
}

func expandTilde(p, home string) string {
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func encodePiFolder(factoryPath string) string {
	trimmed := strings.Trim(factoryPath, "/")
	return "--" + strings.ReplaceAll(trimmed, "/", "-") + "--"
}

func encodeClaudeFolder(factoryPath string) string {
	var b strings.Builder
	b.Grow(len(factoryPath))
	for _, r := range factoryPath {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// DiscoverFolders returns the pi and Claude Code session folders for absFactory
// (and realFactory when it differs), sharing the exact encoding rules of
// telemetry export and bin/factory costs.
func DiscoverFolders(absFactory, realFactory string, opts DiscoverOptions) []FileRef {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	home := resolveHome(lookup)

	piBase := opts.PiSessionsDir
	if piBase != "" {
		piBase = expandTilde(piBase, home)
	} else {
		piBase = filepath.Join(home, ".pi", "agent", "sessions")
	}

	projects := opts.ClaudeProjectsDir
	if projects != "" {
		projects = expandTilde(projects, home)
	} else {
		claudeCfg, _ := lookup("CLAUDE_CONFIG_DIR")
		if claudeCfg != "" {
			claudeCfg = expandTilde(claudeCfg, home)
		} else {
			claudeCfg = filepath.Join(home, ".claude")
		}
		projects = filepath.Join(claudeCfg, "projects")
	}

	paths := []string{absFactory}
	if realFactory != "" && realFactory != absFactory {
		paths = append(paths, realFactory)
	}

	var folders []FileRef
	seen := map[FileRef]struct{}{}
	add := func(kind, p string) {
		ref := FileRef{Kind: kind, Path: p}
		if _, exists := seen[ref]; !exists {
			seen[ref] = struct{}{}
			folders = append(folders, ref)
		}
	}

	for _, p := range paths {
		add("pi", filepath.Join(piBase, encodePiFolder(p)))
	}
	for _, p := range paths {
		encoded := encodeClaudeFolder(p)
		if len(encoded) <= 200 {
			add("claude", filepath.Join(projects, encoded))
			continue
		}
		prefix := encoded[:200]
		entries, err := os.ReadDir(projects)
		matched := false
		if err == nil {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if strings.HasPrefix(e.Name(), prefix) {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			for _, name := range names {
				add("claude", filepath.Join(projects, name))
				matched = true
			}
		}
		if !matched {
			add("claude", filepath.Join(projects, prefix))
		}
	}
	return folders
}

// DiscoverFiles lists all *.jsonl files directly inside the factory's session
// folders, deduplicated by resolved symlink path (preserving first-seen kind)
// and sorted by path. Missing or unreadable folders are ignored cleanly.
func DiscoverFiles(absFactory, realFactory string, opts DiscoverOptions) []FileRef {
	folders := DiscoverFolders(absFactory, realFactory, opts)
	found := map[string]string{}
	for _, folder := range folders {
		entries, err := os.ReadDir(folder.Path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !strings.HasSuffix(e.Name(), ".jsonl") {
				continue
			}
			full := filepath.Join(folder.Path, e.Name())
			resolved, err := filepath.EvalSymlinks(full)
			if err != nil {
				resolved = filepath.Clean(full)
			}
			if _, exists := found[resolved]; !exists {
				found[resolved] = folder.Kind
			}
		}
	}
	paths := make([]string, 0, len(found))
	for p := range found {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]FileRef, 0, len(paths))
	for _, p := range paths {
		out = append(out, FileRef{Kind: found[p], Path: p})
	}
	return out
}

// ReadUsage extracts a read-only usage summary from a pi or Claude Code session
// file without writing to state/telemetry/ or making network calls.
func ReadUsage(kind, path string, opts ReadUsageOptions) (UsageSummary, error) {
	switch kind {
	case "pi":
		return readPiUsage(path, opts)
	case "claude":
		return readClaudeUsage(path, opts)
	default:
		return UsageSummary{}, fmt.Errorf("unknown session kind %q", kind)
	}
}

func forEachUsageEvent(path string, fn func(map[string]any)) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReaderSize(f, 64*1024)
	for {
		raw, readErr := r.ReadBytes('\n')
		if len(raw) > 0 {
			clean := strings.ToValidUTF8(string(raw), "")
			if obj, ok := decodeJSONObject([]byte(clean)); ok {
				fn(obj)
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return nil
			}
			return readErr
		}
	}
}

func decodeJSONObject(raw []byte) (map[string]any, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var val any
	if err := dec.Decode(&val); err != nil {
		return nil, false
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return nil, false
	}
	obj, ok := val.(map[string]any)
	return obj, ok
}

func parseUsageTime(v any) *time.Time {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		// Match Python datetime.fromtimestamp(value / 1000.0, tz=UTC) bounds (years 0001..9999).
		secF := f / 1000.0
		if secF < -62135596800 || secF > 253402300799 {
			return nil
		}
		if !isStrictDecimal(string(x)) {
			return nil
		}
		rat, ok := new(big.Rat).SetString(string(x))
		if !ok {
			return nil
		}
		// nanoseconds = ms * 1_000_000
		nsRat := new(big.Rat).Mul(rat, big.NewRat(1_000_000, 1))
		nsInt := new(big.Int).Quo(nsRat.Num(), nsRat.Denom())
		secInt := new(big.Int)
		remInt := new(big.Int)
		secInt.QuoRem(nsInt, big.NewInt(1_000_000_000), remInt)
		if remInt.Sign() < 0 {
			secInt.Sub(secInt, big.NewInt(1))
			remInt.Add(remInt, big.NewInt(1_000_000_000))
		}
		t := time.Unix(secInt.Int64(), remInt.Int64()).UTC()
		return &t
	case string:
		if x == "" {
			return nil
		}
		s := strings.Replace(x, "Z", "+00:00", 1)
		layouts := []struct {
			layout string
			hasTZ  bool
		}{
			{"2006-01-02T15:04:05.999999999-07:00", true},
			{"2006-01-02T15:04:05-07:00", true},
			{"2006-01-02 15:04:05.999999999-07:00", true},
			{"2006-01-02 15:04:05-07:00", true},
			{"2006-01-02T15:04:05.999999999", false},
			{"2006-01-02T15:04:05", false},
			{"2006-01-02 15:04:05.999999999", false},
			{"2006-01-02 15:04:05", false},
			{"2006-01-02", false},
		}
		for _, l := range layouts {
			var (
				t   time.Time
				err error
			)
			if l.hasTZ {
				t, err = time.Parse(l.layout, s)
			} else {
				t, err = time.ParseInLocation(l.layout, s, time.UTC)
			}
			if err == nil {
				return &t
			}
		}
		return nil
	default:
		return nil
	}
}

func usageInside(at, since *time.Time) bool {
	return since == nil || (at != nil && !at.Before(*since))
}

func usageInt64(v any) int64 {
	num, ok := v.(json.Number)
	if !ok {
		return 0
	}
	if n, err := strconv.ParseInt(string(num), 10, 64); err == nil {
		return n
	}
	if f, err := num.Float64(); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int64(f)
	}
	return 0
}

func usageFloat64(v any) (float64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := num.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func countResponseUsage(sum *UsageSummary, at *time.Time, model string, usage map[string]any, outKey, cwKey, crKey, inKey string) {
	sum.Responses++
	if model == "" {
		model = "-"
	}
	sum.Models[model]++
	if at != nil {
		t := *at
		if sum.First == nil || t.Before(*sum.First) {
			cp := t
			sum.First = &cp
		}
		if sum.Last == nil || t.After(*sum.Last) {
			cp := t
			sum.Last = &cp
		}
	}
	if usage != nil {
		sum.Output += usageInt64(usage[outKey])
		sum.CacheWrite += usageInt64(usage[cwKey])
		sum.CacheRead += usageInt64(usage[crKey])
		sum.Input += usageInt64(usage[inKey])
	}
}

func readPiUsage(path string, opts ReadUsageOptions) (UsageSummary, error) {
	sum := UsageSummary{
		Kind:   "pi",
		File:   filepath.Base(path),
		Models: map[string]int{},
	}
	model := ""
	cost := 0.0
	err := forEachUsageEvent(path, func(event map[string]any) {
		evType, _ := event["type"].(string)
		at := parseUsageTime(event["timestamp"])
		switch evType {
		case "session_info":
			if name, ok := event["name"].(string); ok && name != "" {
				sum.Agent = name
			}
		case "model_change":
			if mid, ok := event["modelId"].(string); ok && mid != "" {
				model = mid
			}
		case "compaction":
			if usageInside(at, opts.Since) {
				sum.Compactions++
			}
		case "message":
			msg, _ := event["message"].(map[string]any)
			if msg == nil {
				return
			}
			role, _ := msg["role"].(string)
			if role != "assistant" {
				return
			}
			if at == nil {
				at = parseUsageTime(msg["timestamp"])
			}
			if !usageInside(at, opts.Since) {
				return
			}
			usage, _ := msg["usage"].(map[string]any)
			m := model
			if mm, ok := msg["model"].(string); ok && mm != "" {
				m = mm
			}
			countResponseUsage(&sum, at, m, usage, "output", "cacheWrite", "cacheRead", "input")
			if usage != nil {
				spent := usage["cost"]
				if cm, ok := spent.(map[string]any); ok {
					spent = cm["total"]
				}
				if c, ok := usageFloat64(spent); ok {
					cost += c
				}
			}
			if parts, ok := msg["content"].([]any); ok {
				for _, p := range parts {
					if pm, ok := p.(map[string]any); ok && pm["type"] == "toolCall" {
						sum.Tools++
					}
				}
			}
		}
	})
	if err != nil {
		return UsageSummary{}, err
	}
	sum.Cost = &cost
	return sum, nil
}

func readClaudeUsage(path string, opts ReadUsageOptions) (UsageSummary, error) {
	sum := UsageSummary{
		Kind:   "claude",
		File:   filepath.Base(path),
		Models: map[string]int{},
	}

	sources := []string{path}
	if opts.IncludeSubagents {
		stem := strings.TrimSuffix(path, filepath.Ext(path))
		subDir := filepath.Join(stem, "subagents")
		if entries, err := os.ReadDir(subDir); err == nil {
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), ".jsonl") {
					names = append(names, e.Name())
				}
			}
			sort.Strings(names)
			for _, name := range names {
				sources = append(sources, filepath.Join(subDir, name))
			}
		}
	}

	var recorded *float64
	for index, source := range sources {
		seen := map[string]struct{}{}
		err := forEachUsageEvent(source, func(event map[string]any) {
			evType, _ := event["type"].(string)
			at := parseUsageTime(event["timestamp"])
			if index == 0 {
				if an, ok := event["agentName"].(string); ok && an != "" {
					sum.Agent = an
				}
			}
			if evType == "cost-state" && index == 0 {
				if c, ok := usageFloat64(event["totalCostUSD"]); ok {
					cp := c
					recorded = &cp
				} else {
					recorded = nil
				}
				return
			}
			if evType == "system" && event["subtype"] == "compact_boundary" && usageInside(at, opts.Since) {
				sum.Compactions++
				return
			}
			if evType != "assistant" {
				return
			}
			msg, _ := event["message"].(map[string]any)
			m := ""
			if msg != nil {
				m, _ = msg["model"].(string)
			}
			if m == "" {
				m = "-"
			}
			if strings.HasPrefix(m, "<") {
				return
			}
			if at != nil && (sum.Started == nil || at.Before(*sum.Started)) {
				cp := *at
				sum.Started = &cp
			}
			if !usageInside(at, opts.Since) {
				return
			}
			if msg != nil {
				if parts, ok := msg["content"].([]any); ok {
					for _, p := range parts {
						if pm, ok := p.(map[string]any); ok && pm["type"] == "tool_use" {
							sum.Tools++
						}
					}
				}
				if rawID, exists := msg["id"]; exists && rawID != nil {
					key := fmt.Sprintf("%T:%v", rawID, rawID)
					if _, dup := seen[key]; dup {
						return
					}
					seen[key] = struct{}{}
				}
			}
			var usage map[string]any
			if msg != nil {
				usage, _ = msg["usage"].(map[string]any)
			}
			countResponseUsage(&sum, at, m, usage,
				"output_tokens", "cache_creation_input_tokens", "cache_read_input_tokens", "input_tokens")
		})
		if err != nil {
			if index == 0 {
				return UsageSummary{}, err
			}
			continue
		}
	}

	if recorded != nil && usageInside(sum.Started, opts.Since) {
		c := *recorded
		sum.Cost = &c
	}
	return sum, nil
}
