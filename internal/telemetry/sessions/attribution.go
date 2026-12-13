package sessions

import (
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

// AttributedResponse holds usage and attribution fields for one counted response
// read strictly read-only by ReadAttributed (R21).
type AttributedResponse struct {
	Timestamp  *time.Time // discover.go timestamp (drives --since, First, Last)
	StartNano  uint64     // reader.go start instant (drives opts.PhaseAt / R13.AC1; 0 on subagents)
	Model      string     // discover.go display model ("-" when missing; normalized to "" for ModelAttr)
	Item       string     // reader.go item attribution ("" for round trace, agent-session-tracing R4)
	ItemSource string     // "prompt", "path", "holder", or ""
	Phase      string     // "" when Subagent, Item == "", StartNano == 0, or no phase at StartNano (R13.AC1)
	Output     int64      // discover.go raw output / output_tokens
	CacheWrite int64      // discover.go raw cacheWrite / cache_creation_input_tokens
	CacheRead  int64      // discover.go raw cacheRead / cache_read_input_tokens
	Input      int64      // discover.go raw uncached input / input_tokens (never adding cache tokens)
	Tools      int        // discover.go count of all toolCall / tool_use parts regardless of id
	Cost       *float64   // pi native per-response cost (non-nil, 0.0 when omitted); ALWAYS nil for Claude Code
	Subagent   bool       // true when read from <stem>/subagents/*.jsonl
}

// AttributedSession holds read-only usage, cost, and independent per-dimension
// attribution for one pi or Claude Code session file.
type AttributedSession struct {
	Kind         string // "pi" or "claude"
	Path         string
	File         string
	Agent        string
	Role         string // from team.tsv via ReadRoles, or ""
	Started      *time.Time
	First        *time.Time
	Last         *time.Time
	Responses    []AttributedResponse
	Compactions  int
	Cost         *float64 // nil when unknown (Claude without numeric cost-state, untimestamped under --since, or Started < Since)
	HasCostState bool     // true when Claude main file had a valid numeric cost-state
	ItemAttr     DimensionAttribution
	PhaseAttr    DimensionAttribution
	ModelAttr    DimensionAttribution
	RoleAttr     DimensionAttribution
}

// ReadAttributedOptions configures read-only offline session attribution.
type ReadAttributedOptions struct {
	Discover         DiscoverOptions
	Since            *time.Time
	IncludeSubagents bool
	PhaseAt          func(item string, startNano uint64) string // e.g. lifecycle.PhaseResolver(absFactory)
}

// AttributedReport is the read-only offline attribution result returned by ReadAttributed.
type AttributedReport struct {
	Sessions        []AttributedSession
	SearchedFolders []string
}

// ReadAttributed discovers and reads pi and Claude Code session files for
// absFactory/realFactory strictly read-only, without opening, locking, creating,
// or modifying anything under state/telemetry/ or any session folder.
func ReadAttributed(absFactory, realFactory string, opts ReadAttributedOptions) *AttributedReport {
	folderRefs := DiscoverFolders(absFactory, realFactory, opts.Discover)
	searched := make([]string, 0, len(folderRefs))
	seenFolders := make(map[string]struct{}, len(folderRefs))
	for _, ref := range folderRefs {
		if _, dup := seenFolders[ref.Path]; !dup {
			seenFolders[ref.Path] = struct{}{}
			searched = append(searched, ref.Path)
		}
	}

	items := ReadItems(absFactory, realFactory)
	roles := ReadRoles(absFactory)
	files := DiscoverFiles(absFactory, realFactory, opts.Discover)

	sessionsOut := make([]AttributedSession, 0, len(files))
	for _, ref := range files {
		var (
			sess AttributedSession
			err  error
		)
		switch ref.Kind {
		case "pi":
			sess, err = readPiAttributed(ref.Path, items, roles, opts)
		case "claude":
			sess, err = readClaudeAttributed(ref.Path, items, roles, opts)
		default:
			continue
		}
		if err != nil || len(sess.Responses) == 0 {
			continue
		}
		sessionsOut = append(sessionsOut, sess)
	}

	return &AttributedReport{
		Sessions:        sessionsOut,
		SearchedFolders: searched,
	}
}

func cloneTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	cp := *t
	return &cp
}

func updateFirstLast(sess *AttributedSession, at *time.Time) {
	if at == nil {
		return
	}
	t := *at
	if sess.First == nil || t.Before(*sess.First) {
		cp := t
		sess.First = &cp
	}
	if sess.Last == nil || t.After(*sess.Last) {
		cp := t
		sess.Last = &cp
	}
}

func finalizeSessionAttributions(sess *AttributedSession, roles map[string]string) {
	sess.Role = roles[sess.Agent]
	sess.RoleAttr = ClassifyDimension([]string{sess.Role})

	mainItems := make([]string, 0, len(sess.Responses))
	mainPhases := make([]string, 0, len(sess.Responses))
	allModels := make([]string, 0, len(sess.Responses))
	for _, r := range sess.Responses {
		if !r.Subagent {
			mainItems = append(mainItems, r.Item)
			mainPhases = append(mainPhases, r.Phase)
		}
		m := r.Model
		if m == "-" {
			m = ""
		}
		allModels = append(allModels, m)
	}
	sess.ItemAttr = ClassifyDimension(mainItems)
	sess.PhaseAttr = ClassifyDimension(mainPhases)
	sess.ModelAttr = ClassifyDimension(allModels)
}

func readPiAttributed(filePath string, items map[string]ItemInfo, roles map[string]string, opts ReadAttributedOptions) (AttributedSession, error) {
	sess := AttributedSession{
		Kind: "pi",
		Path: filePath,
		File: filepath.Base(filePath),
	}
	model := ""
	stickyItem := ""
	var lastTime *big.Rat
	totalCost := 0.0

	err := forEachUsageEvent(filePath, func(event map[string]any) {
		evType, _ := event["type"].(string)
		at := parseUsageTime(event["timestamp"])
		var moment *big.Rat
		if ts, ok := event["timestamp"].(string); ok {
			if m, valid := ParseISOSeconds(ts); valid {
				moment = m
			}
		}

		switch evType {
		case "session_info":
			if name, ok := event["name"].(string); ok && name != "" {
				sess.Agent = name
			}
		case "model_change":
			if mid, ok := event["modelId"].(string); ok && mid != "" {
				model = mid
			}
		case "compaction":
			if usageInside(at, opts.Since) {
				sess.Compactions++
			}
		case "message":
			msg, _ := event["message"].(map[string]any)
			if msg == nil {
				break
			}
			role, _ := msg["role"].(string)
			switch role {
			case "user":
				text, _ := textParts(msg["content"])
				if matched := matchPromptItem(items, text); matched != "" {
					stickyItem = matched
				}
			case "assistant":
				respAt := at
				if respAt == nil {
					respAt = parseUsageTime(msg["timestamp"])
				}
				if !usageInside(respAt, opts.Since) {
					break
				}
				usage, _ := msg["usage"].(map[string]any)
				m := model
				if mm, ok := msg["model"].(string); ok && mm != "" {
					m = mm
				}
				if m == "" {
					m = "-"
				}

				tools := 0
				names := map[string]bool{}
				if parts, ok := msg["content"].([]any); ok {
					for _, elem := range parts {
						pm, ok := elem.(map[string]any)
						if !ok || pm["type"] != "toolCall" {
							continue
						}
						tools++
						if cid, ok := parseNonEmptyStr(pm["id"]); ok && cid != "" {
							if argVal, hasArg := pm["arguments"]; hasArg {
								if b, err := telemetry.MarshalJSONNoEscape(argVal); err == nil && len(b) > 0 {
									for _, wt := range extractWorktreeNames(string(b)) {
										names[wt] = true
									}
								}
							}
						}
					}
				}

				item, source := chooseItem(items, stickyItem, sess.Agent, names)
				begin, ok := ParseMSSeconds(msg["timestamp"])
				if !ok {
					if moment != nil {
						begin = moment
					} else {
						begin = lastTime
					}
				}
				var startNano uint64
				if nanos, ok := RatToNanos(begin); ok {
					startNano = nanos
				}
				phase := ""
				if item != "" && startNano != 0 && opts.PhaseAt != nil {
					phase = opts.PhaseAt(item, startNano)
				}

				var outTok, cwTok, crTok, inTok int64
				respCost := 0.0
				if usage != nil {
					outTok = usageInt64(usage["output"])
					cwTok = usageInt64(usage["cacheWrite"])
					crTok = usageInt64(usage["cacheRead"])
					inTok = usageInt64(usage["input"])
					spent := usage["cost"]
					if cm, ok := spent.(map[string]any); ok {
						spent = cm["total"]
					}
					if c, ok := usageFloat64(spent); ok {
						respCost = c
					}
				}
				totalCost += respCost
				rc := respCost
				updateFirstLast(&sess, respAt)

				sess.Responses = append(sess.Responses, AttributedResponse{
					Timestamp:  cloneTimePtr(respAt),
					StartNano:  startNano,
					Model:      m,
					Item:       item,
					ItemSource: source,
					Phase:      phase,
					Output:     outTok,
					CacheWrite: cwTok,
					CacheRead:  crTok,
					Input:      inTok,
					Tools:      tools,
					Cost:       &rc,
					Subagent:   false,
				})
			}
		}

		if moment != nil {
			lastTime = moment
		}
	})
	if err != nil {
		return AttributedSession{}, err
	}

	tc := totalCost
	sess.Cost = &tc
	sess.HasCostState = false
	finalizeSessionAttributions(&sess, roles)
	return sess, nil
}

type attributedClaudeHeld struct {
	idKey     string
	startNano uint64
	names     map[string]bool
	respIdx   int // index in sess.Responses if this held response was counted; else -1
}

func readClaudeAttributed(filePath string, items map[string]ItemInfo, roles map[string]string, opts ReadAttributedOptions) (AttributedSession, error) {
	sess := AttributedSession{
		Kind: "claude",
		Path: filePath,
		File: filepath.Base(filePath),
	}

	sources := []string{filePath}
	if opts.IncludeSubagents {
		stem := strings.TrimSuffix(filePath, filepath.Ext(filePath))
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
	hasUntimestampedAssistant := false

	for index, source := range sources {
		isMain := index == 0
		seenIdx := map[string]int{}

		stickyItem := ""
		var lastTime *big.Rat
		var queuedItems []string
		var held *attributedClaudeHeld

		finalizeHeld := func() {
			if held == nil {
				return
			}
			h := held
			held = nil
			if h.respIdx >= 0 {
				item, src := chooseItem(items, stickyItem, sess.Agent, h.names)
				resp := &sess.Responses[h.respIdx]
				resp.Item = item
				resp.ItemSource = src
				if item != "" && resp.StartNano != 0 && opts.PhaseAt != nil {
					resp.Phase = opts.PhaseAt(item, resp.StartNano)
				}
			}
		}

		takeQueued := func() {
			if len(queuedItems) == 0 {
				return
			}
			q := queuedItems
			queuedItems = nil
			for _, qi := range q {
				finalizeHeld()
				if qi != "" {
					stickyItem = qi
				}
			}
		}

		err := forEachUsageEvent(source, func(event map[string]any) {
			if isMain {
				if side, _ := event["isSidechain"].(bool); side {
					return
				}
			}

			evType, _ := event["type"].(string)
			at := parseUsageTime(event["timestamp"])
			var moment *big.Rat
			if isMain {
				if ts, ok := event["timestamp"].(string); ok {
					if m, valid := ParseISOSeconds(ts); valid {
						moment = m
					}
				}
			}

			queued := false
			if isMain {
				if an, ok := event["agentName"].(string); ok && an != "" {
					sess.Agent = an
				}
				_, queued = QueuedPromptText(event)
			}

			switch {
			case evType == "cost-state" && isMain:
				if c, ok := usageFloat64(event["totalCostUSD"]); ok {
					cp := c
					recorded = &cp
				} else {
					recorded = nil
				}

			case evType == "system" && event["subtype"] == "compact_boundary":
				if usageInside(at, opts.Since) {
					sess.Compactions++
				}

			case evType == "user" && isMain:
				msg, _ := event["message"].(map[string]any)
				if msg != nil {
					content := msg["content"]
					hasToolResult := false
					if list, ok := content.([]any); ok {
						for _, elem := range list {
							if pm, ok := elem.(map[string]any); ok && pm["type"] == "tool_result" {
								hasToolResult = true
								break
							}
						}
					}
					if !hasToolResult {
						isPrompt := false
						if _, ok := content.(string); ok {
							isPrompt = true
						} else if list, ok := content.([]any); ok {
							for _, elem := range list {
								if pm, ok := elem.(map[string]any); ok && pm["type"] == "text" {
									isPrompt = true
									break
								}
							}
						}
						if isPrompt {
							takeQueued()
							finalizeHeld()
							text, _ := textParts(content)
							if matched := matchPromptItem(items, text); matched != "" {
								stickyItem = matched
							}
						}
					}
				}

			case evType == "assistant":
				msg, _ := event["message"].(map[string]any)
				m := ""
				if msg != nil {
					m, _ = msg["model"].(string)
				}
				if m == "" {
					m = "-"
				}
				if strings.HasPrefix(m, "<") {
					break
				}
				if at != nil {
					if sess.Started == nil || at.Before(*sess.Started) {
						cp := *at
						sess.Started = &cp
					}
				} else {
					hasUntimestampedAssistant = true
				}

				idKey := ""
				if msg != nil {
					if rawID, exists := msg["id"]; exists && rawID != nil {
						idKey = fmt.Sprintf("%T:%v", rawID, rawID)
					}
				}

				if isMain {
					isContiguous := held != nil && idKey != "" && held.idKey == idKey
					if !isContiguous {
						takeQueued()
						finalizeHeld()
						begin := lastTime
						if begin == nil {
							begin = moment
						}
						var startNano uint64
						if nanos, ok := RatToNanos(begin); ok {
							startNano = nanos
						}
						held = &attributedClaudeHeld{
							idKey:     idKey,
							startNano: startNano,
							names:     map[string]bool{},
							respIdx:   -1,
						}
					}
					if msg != nil {
						if parts, ok := msg["content"].([]any); ok {
							for _, elem := range parts {
								pm, ok := elem.(map[string]any)
								if !ok || pm["type"] != "tool_use" {
									continue
								}
								if cid, ok := parseNonEmptyStr(pm["id"]); ok && cid != "" {
									if inVal, hasIn := pm["input"]; hasIn {
										if b, err := telemetry.MarshalJSONNoEscape(inVal); err == nil && len(b) > 0 {
											for _, wt := range extractWorktreeNames(string(b)) {
												held.names[wt] = true
											}
										}
									}
								}
							}
						}
					}
				}

				if !usageInside(at, opts.Since) {
					break
				}

				lineTools := 0
				if msg != nil {
					if parts, ok := msg["content"].([]any); ok {
						for _, elem := range parts {
							if pm, ok := elem.(map[string]any); ok && pm["type"] == "tool_use" {
								lineTools++
							}
						}
					}
				}

				if idKey != "" {
					if idx, dup := seenIdx[idKey]; dup {
						sess.Responses[idx].Tools += lineTools
						break
					}
				}

				var usage map[string]any
				if msg != nil {
					usage, _ = msg["usage"].(map[string]any)
				}
				var outTok, cwTok, crTok, inTok int64
				if usage != nil {
					outTok = usageInt64(usage["output_tokens"])
					cwTok = usageInt64(usage["cache_creation_input_tokens"])
					crTok = usageInt64(usage["cache_read_input_tokens"])
					inTok = usageInt64(usage["input_tokens"])
				}
				updateFirstLast(&sess, at)

				var startNano uint64
				if isMain && held != nil {
					startNano = held.startNano
				}
				resp := AttributedResponse{
					Timestamp:  cloneTimePtr(at),
					StartNano:  startNano,
					Model:      m,
					Output:     outTok,
					CacheWrite: cwTok,
					CacheRead:  crTok,
					Input:      inTok,
					Tools:      lineTools,
					Cost:       nil,
					Subagent:   !isMain,
				}
				idx := len(sess.Responses)
				sess.Responses = append(sess.Responses, resp)
				if idKey != "" {
					seenIdx[idKey] = idx
				}
				if isMain && held != nil && held.respIdx < 0 {
					held.respIdx = idx
				}

			default:
				if isMain {
					if qtext, ok := QueuedPromptText(event); ok {
						queuedItems = append(queuedItems, matchPromptItem(items, qtext))
					}
				}
			}

			if isMain && moment != nil && !queued {
				lastTime = moment
			}
		})
		if err != nil {
			if isMain {
				return AttributedSession{}, err
			}
			continue
		}
		if isMain {
			takeQueued()
			finalizeHeld()
		}
	}

	sess.HasCostState = recorded != nil
	if recorded != nil {
		if opts.Since == nil || (!hasUntimestampedAssistant && sess.Started != nil && !sess.Started.Before(*opts.Since)) {
			c := *recorded
			sess.Cost = &c
		}
	}
	finalizeSessionAttributions(&sess, roles)
	return sess, nil
}
