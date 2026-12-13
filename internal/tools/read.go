// Package tools reads pi and Claude Code agent session files strictly read-only
// and aggregates tool-call counts, repeats, failures, timeouts, and durations.
package tools

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry/sessions"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// Options configures a read-only session tool-call lookup.
type Options struct {
	TargetDir         string                      // --cwd else --factory else binary parent
	PiSessionsDir     string                      // optional --pi-sessions override
	ClaudeProjectsDir string                      // optional --claude-projects override
	Since             *time.Time                  // optional --since cutoff instant (parsed via ParseSince(text, zone))
	LookupEnv         func(string) (string, bool) // nil: os.LookupEnv
}

// Interval represents a non-negative [StartNano, EndNano] Unix nanosecond span.
type Interval struct {
	StartNano uint64
	EndNano   uint64
}

// ToolCallRecord stores metadata-only attributes of one completed tool call.
type ToolCallRecord struct {
	Tool        string // gen_ai.tool.name (e.g. bash, Bash, read, Edit)
	CmdKind     string // factory.cmd.kind for shell calls ("" for non-shell tools)
	Failed      bool
	TimedOut    bool          // true iff Failed && ErrorType == "command_timeout"
	ErrorType   string        // metadata-only error.type when Failed, else ""
	Duration    time.Duration // clamped >= 0
	Interval    Interval
	HasInterval bool
}

// SessionSummary holds tool-call metadata extracted from one session file.
type SessionSummary struct {
	Kind       string // "pi" or "claude"
	File       string // filepath.Base(path)
	Agent      string // latest non-empty agent name, or ""
	Responses  int    // counted responses
	Calls      []ToolCallRecord
	Unresolved int // tool calls in counted responses with no matching result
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
func Read(opts Options) ([]SessionSummary, []string, error) {
	lookup := opts.LookupEnv
	if lookup == nil {
		lookup = os.LookupEnv
	}
	absPath, realPath, err := ResolvePaths(opts.TargetDir, lookup)
	if err != nil {
		return nil, nil, err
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
	var summaries []SessionSummary
	for _, ref := range fileRefs {
		sum, ok, err := ReadSessionFile(ref.Kind, ref.Path, opts.Since)
		if err != nil || !ok {
			continue
		}
		summaries = append(summaries, sum)
	}
	if len(summaries) == 0 {
		return nil, searchedFolders, &ErrNoSessions{
			Since:   opts.Since != nil,
			Folders: searchedFolders,
		}
	}
	return summaries, searchedFolders, nil
}

type pendingCall struct {
	tool     string
	cmdKind  string
	callTime *time.Time
}

// ReadSessionFile streams a single pi or Claude Code JSONL file strictly read-only,
// extracting metadata-only tool-call records and discarding raw commands and outputs.
// It returns ok=true when the file contains at least one counted response.
func ReadSessionFile(kind, path string, since *time.Time) (SessionSummary, bool, error) {
	if kind != "pi" && kind != "claude" {
		return SessionSummary{}, false, fmt.Errorf("unknown session kind %q", kind)
	}

	f, err := os.Open(path)
	if err != nil {
		return SessionSummary{}, false, err
	}
	defer func() { _ = f.Close() }()

	if info, err := f.Stat(); err == nil && info.IsDir() {
		return SessionSummary{}, false, fmt.Errorf("%s: is a directory", path)
	}

	sum := SessionSummary{
		Kind: kind,
		File: filepath.Base(path),
	}
	pending := make(map[string]pendingCall)
	seenCallIDs := make(map[string]struct{})
	msgCounted := make(map[string]bool)

	r := bufio.NewReaderSize(f, 64*1024)
	for {
		raw, readErr := r.ReadBytes('\n')
		if len(raw) > 0 {
			if obj, ok := decodeJSONObject(raw); ok {
				if kind == "pi" {
					processPiLine(&sum, obj, since, pending, seenCallIDs)
				} else {
					processClaudeLine(&sum, obj, since, pending, seenCallIDs, msgCounted)
				}
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return SessionSummary{}, false, readErr
		}
	}

	sum.Unresolved = len(pending)
	if sum.Responses == 0 {
		return sum, false, nil
	}
	return sum, true, nil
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

func extractText(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var parts []string
		for _, p := range c {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			if pm["type"] == "text" {
				if t, ok := pm["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n")
	default:
		return ""
	}
}

func ratToTime(r *big.Rat) (*time.Time, bool) {
	nanos, ok := sessions.RatToNanos(r)
	if !ok {
		return nil, false
	}
	t := time.Unix(int64(nanos/1_000_000_000), int64(nanos%1_000_000_000)).UTC()
	return &t, true
}

func parseISOTime(v any) (*time.Time, bool) {
	s, ok := v.(string)
	if !ok || s == "" {
		return nil, false
	}
	r, ok := sessions.ParseISOSeconds(s)
	if !ok {
		return nil, false
	}
	return ratToTime(r)
}

func parsePiTimestamp(msg map[string]any, outerTS any) (*time.Time, bool) {
	if msg != nil {
		if v, exists := msg["timestamp"]; exists && v != nil {
			if r, ok := sessions.ParseMSSeconds(v); ok {
				return ratToTime(r)
			}
			if t, ok := parseISOTime(v); ok {
				return t, true
			}
		}
	}
	return parseISOTime(outerTS)
}

func inside(at, since *time.Time) bool {
	return since == nil || (at != nil && !at.Before(*since))
}

func parseDurationInt(v any) (int64, bool) {
	num, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	s := string(num)
	if s == "" || strings.ContainsAny(s, ".eE") {
		return 0, false
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func timeToNano(t time.Time) uint64 {
	ns := t.UnixNano()
	if ns < 0 {
		return 0
	}
	return uint64(ns)
}

func processPiLine(sum *SessionSummary, obj map[string]any, since *time.Time, pending map[string]pendingCall, seenCallIDs map[string]struct{}) {
	evType, _ := obj["type"].(string)
	switch evType {
	case "session_info":
		if name, ok := obj["name"].(string); ok && name != "" {
			sum.Agent = name
		}
	case "message":
		msg, ok := obj["message"].(map[string]any)
		if !ok {
			return
		}
		role, _ := msg["role"].(string)
		switch role {
		case "assistant":
			callTime, _ := parsePiTimestamp(msg, obj["timestamp"])
			if !inside(callTime, since) {
				return
			}
			sum.Responses++
			parts, ok := msg["content"].([]any)
			if !ok {
				return
			}
			for _, elem := range parts {
				pm, ok := elem.(map[string]any)
				if !ok || pm["type"] != "toolCall" {
					continue
				}
				cid, ok := pm["id"].(string)
				if !ok || cid == "" {
					continue
				}
				if _, dup := seenCallIDs[cid]; dup {
					continue
				}
				seenCallIDs[cid] = struct{}{}
				toolName, _ := pm["name"].(string)
				cmdKind := ""
				if toolName == "bash" {
					var rawCmd any
					if args, ok := pm["arguments"].(map[string]any); ok {
						rawCmd = args["command"]
					}
					cmdKind = sessions.CommandKind(sessions.CommandTokens(rawCmd))
				}
				pending[cid] = pendingCall{
					tool:     toolName,
					cmdKind:  cmdKind,
					callTime: callTime,
				}
			}
		case "toolResult":
			callID, ok := msg["toolCallId"].(string)
			if !ok || callID == "" {
				return
			}
			pc, found := pending[callID]
			if !found {
				return
			}
			delete(pending, callID)

			endTime, _ := parsePiTimestamp(msg, obj["timestamp"])
			var dur time.Duration
			if durMs, hasDur := parseDurationInt(msg["durationMs"]); hasDur {
				if durMs > 0 {
					dur = time.Duration(durMs) * time.Millisecond
				}
			} else if endTime != nil && pc.callTime != nil {
				if d := endTime.Sub(*pc.callTime); d > 0 {
					dur = d
				}
			}

			var iv Interval
			hasInterval := false
			durNano := uint64(dur.Nanoseconds())
			if endTime != nil {
				endNano := timeToNano(*endTime)
				var startNano uint64
				if durNano < endNano {
					startNano = endNano - durNano
				}
				iv = Interval{StartNano: startNano, EndNano: endNano}
				hasInterval = true
			} else if pc.callTime != nil {
				startNano := timeToNano(*pc.callTime)
				iv = Interval{StartNano: startNano, EndNano: startNano + durNano}
				hasInterval = true
			}

			failed, _ := msg["isError"].(bool)
			errType := ""
			timedOut := false
			if failed {
				text := extractText(msg["content"])
				fi := sessions.ToolFailure("pi", pc.tool, text, nil)
				errType = fi.Type
				timedOut = errType == "command_timeout"
			}

			sum.Calls = append(sum.Calls, ToolCallRecord{
				Tool:        pc.tool,
				CmdKind:     pc.cmdKind,
				Failed:      failed,
				TimedOut:    timedOut,
				ErrorType:   errType,
				Duration:    dur,
				Interval:    iv,
				HasInterval: hasInterval,
			})
		}
	}
}

func processClaudeLine(sum *SessionSummary, obj map[string]any, since *time.Time, pending map[string]pendingCall, seenCallIDs map[string]struct{}, msgCounted map[string]bool) {
	if side, _ := obj["isSidechain"].(bool); side {
		return
	}
	if an, ok := obj["agentName"].(string); ok && an != "" {
		sum.Agent = an
	}

	evType, _ := obj["type"].(string)
	msg, _ := obj["message"].(map[string]any)
	if msg == nil {
		return
	}
	lineTime, _ := parseISOTime(obj["timestamp"])

	switch evType {
	case "assistant":
		if m, ok := msg["model"].(string); ok && strings.HasPrefix(m, "<") {
			return
		}
		mid, _ := msg["id"].(string)
		var counted bool
		if mid != "" {
			if prev, seen := msgCounted[mid]; seen {
				counted = prev
			} else {
				counted = inside(lineTime, since)
				msgCounted[mid] = counted
				if counted {
					sum.Responses++
				}
			}
		} else {
			counted = inside(lineTime, since)
			if counted {
				sum.Responses++
			}
		}
		if !counted {
			return
		}

		parts, ok := msg["content"].([]any)
		if !ok {
			return
		}
		for _, elem := range parts {
			pm, ok := elem.(map[string]any)
			if !ok || pm["type"] != "tool_use" {
				continue
			}
			cid, ok := pm["id"].(string)
			if !ok || cid == "" {
				continue
			}
			if _, dup := seenCallIDs[cid]; dup {
				continue
			}
			seenCallIDs[cid] = struct{}{}
			toolName, _ := pm["name"].(string)
			cmdKind := ""
			if toolName == "Bash" {
				var rawCmd any
				if inMap, ok := pm["input"].(map[string]any); ok {
					rawCmd = inMap["command"]
				}
				cmdKind = sessions.CommandKind(sessions.CommandTokens(rawCmd))
			}
			pending[cid] = pendingCall{
				tool:     toolName,
				cmdKind:  cmdKind,
				callTime: lineTime,
			}
		}

	case "user":
		parts, ok := msg["content"].([]any)
		if !ok {
			return
		}
		for _, elem := range parts {
			pm, ok := elem.(map[string]any)
			if !ok || pm["type"] != "tool_result" {
				continue
			}
			callID, ok := pm["tool_use_id"].(string)
			if !ok || callID == "" {
				continue
			}
			pc, found := pending[callID]
			if !found {
				continue
			}
			delete(pending, callID)

			var dur time.Duration
			var iv Interval
			hasInterval := false
			switch {
			case pc.callTime != nil && lineTime != nil:
				if d := lineTime.Sub(*pc.callTime); d > 0 {
					dur = d
				}
				startNano := timeToNano(*pc.callTime)
				endNano := startNano + uint64(dur.Nanoseconds())
				iv = Interval{StartNano: startNano, EndNano: endNano}
				hasInterval = true
			case pc.callTime != nil:
				startNano := timeToNano(*pc.callTime)
				iv = Interval{StartNano: startNano, EndNano: startNano}
				hasInterval = true
			case lineTime != nil:
				endNano := timeToNano(*lineTime)
				iv = Interval{StartNano: endNano, EndNano: endNano}
				hasInterval = true
			}

			failed, _ := pm["is_error"].(bool)
			errType := ""
			timedOut := false
			if failed {
				text := extractText(pm["content"])
				fi := sessions.ToolFailure("claude", pc.tool, text, nil)
				errType = fi.Type
				timedOut = errType == "command_timeout"
			}

			sum.Calls = append(sum.Calls, ToolCallRecord{
				Tool:        pc.tool,
				CmdKind:     pc.cmdKind,
				Failed:      failed,
				TimedOut:    timedOut,
				ErrorType:   errType,
				Duration:    dur,
				Interval:    iv,
				HasInterval: hasInterval,
			})
		}
	}
}
