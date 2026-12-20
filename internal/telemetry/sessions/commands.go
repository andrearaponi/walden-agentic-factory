package sessions

import (
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/andrearaponi/walden-agentic-factory/internal/round"
	"github.com/andrearaponi/walden-agentic-factory/internal/telemetry"
)

const statusMessageChars = 256

var (
	errorTagsRe  = regexp.MustCompile(`</?tool_use_error>`)
	lockBusyRe   = regexp.MustCompile(`^with-lock: \S.* is still held after \d+s`)
	piExitRe     = regexp.MustCompile(`^Command exited with code (-?\d+)$`)
	claudeExitRe = regexp.MustCompile(`^Exit code (-?\d+)$`)
	pemRe        = regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`)

	permissionRe = regexp.MustCompile(`^(?:Permission (?:for this (?:action|command|tool use) was denied|denied for \S+:|to use .* has been denied)|The user doesn't want to proceed with this tool use|The server-side auto mode classifier|Blocked: )`)

	piFirstLines = []firstLineRule{
		{errType: "edit_mismatch", tools: []string{"edit"}, re: regexp.MustCompile(`^(?:Could not find (?:the exact text|edits\[\d+\])|Found \d+ occurrences of)`)},
		{errType: "aborted", re: regexp.MustCompile(`^Operation aborted`)},
		{errType: "invalid_input", re: regexp.MustCompile(`^(?:Tool \S+ not found|Validation failed for tool)`)},
	}
	claudeFirstLines = []firstLineRule{
		{errType: "edit_mismatch", tools: []string{"Edit", "MultiEdit"}, re: regexp.MustCompile(`^(?:String to replace not found|Found \d+ matches of the string to replace)`)},
		{errType: "permission_denied", re: permissionRe},
		{errType: "aborted", re: regexp.MustCompile(`^\[Request interrupted by user`)},
		{errType: "invalid_input", re: regexp.MustCompile(`^(?:No such tool available|InputValidationError|Error: Tool '.*' not found|File content \(\d+ tokens\) exceeds maximum allowed tokens)`)},
	}

	piStatusPrefixes = []string{
		"Command exited with code ",
		"Command timed out after ",
		"Command aborted",
		"Command terminated",
	}

	fixedMessages = map[string]string{
		"command_exit_nonzero": "command exited with code %d",
		"lock_busy":            "command exited with code %d",
		"command_timeout":      "command timed out",
		"edit_mismatch":        "edit text not found",
		"permission_denied":    "permission denied",
		"aborted":              "aborted",
		"invalid_input":        "invalid input",
		"unknown":              "tool error",
		"model_error":          "model error",
		"empty_model_response": "empty model response",
	}

	variableRe    = regexp.MustCompile(`\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)
	assignmentRe  = regexp.MustCompile(`(?s)^([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	skillNameRe   = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	skillPromptRe = regexp.MustCompile(`^<skill name="([^"]+)"`)
)

type firstLineRule struct {
	errType string
	tools   []string
	re      *regexp.Regexp
}

// FailureInfo describes the classified error type, optional exit code, and
// sanitized status message of a failed tool call.
type FailureInfo struct {
	Type    string
	Code    *int64
	Message string
}

// ModelFailureInfo describes the classified error type and status message of a
// failed model call.
type ModelFailureInfo struct {
	Type    string
	Message string
}

func shellToolName(kind string) string {
	if kind == "claude" {
		return "Bash"
	}
	return "bash"
}

func failureLines(text string) []string {
	cleaned := errorTagsRe.ReplaceAllString(text, "")
	raw := strings.Split(cleaned, "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		trimmed := strings.TrimRightFunc(line, unicode.IsSpace)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i]
		}
		count++
	}
	return s
}

func messageLine(text string, cleaner *telemetry.Cleaner) string {
	cleaned, _, _ := cleaner.Clean(text, telemetry.MaxText)
	return truncateRunes(cleaned, statusMessageChars)
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

// ToolFailure classifies a failed tool call from its result text. When cleaner
// is nil (metadata capture), Message is the fixed text of the error type.
func ToolFailure(kind, name, text string, cleaner *telemetry.Cleaner) FailureInfo {
	shell := name == shellToolName(kind)
	lines := failureLines(text)
	first := ""
	if len(lines) > 0 {
		first = lines[0]
	}
	statusIdx := -1
	if shell && len(lines) > 0 {
		if kind == "pi" && hasAnyPrefix(lines[len(lines)-1], piStatusPrefixes) {
			statusIdx = len(lines) - 1
		} else if kind == "claude" && claudeExitRe.MatchString(first) {
			statusIdx = 0
		}
	}
	said := ""
	if statusIdx >= 0 {
		said = lines[statusIdx]
	}
	var code *int64
	exitRe := piExitRe
	if kind == "claude" {
		exitRe = claudeExitRe
	}
	if m := exitRe.FindStringSubmatch(said); m != nil && len(m[1]) <= 18 {
		if n, err := strconv.ParseInt(m[1], 10, 64); err == nil {
			code = &n
		}
	}

	const timedOutPrefix = "Command timed out after"
	var errType string
	isTimedOut := false
	if shell {
		if kind == "pi" {
			isTimedOut = strings.HasPrefix(said, timedOutPrefix)
		} else {
			isTimedOut = strings.HasPrefix(first, timedOutPrefix) ||
				(statusIdx == 0 && len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], timedOutPrefix))
		}
	}
	lockBusy := false
	if shell && code != nil && *code == 75 {
		for _, l := range lines {
			if lockBusyRe.MatchString(l) {
				lockBusy = true
				break
			}
		}
	}

	switch {
	case isTimedOut:
		errType = "command_timeout"
	case lockBusy:
		errType = "lock_busy"
	case shell && code != nil && *code != 0:
		errType = "command_exit_nonzero"
	case said == "Command aborted":
		errType = "aborted"
	default:
		errType = "unknown"
		rules := piFirstLines
		if kind == "claude" {
			rules = claudeFirstLines
		}
		for _, r := range rules {
			if (len(r.tools) == 0 || containsStr(r.tools, name)) && r.re.MatchString(first) {
				errType = r.errType
				break
			}
		}
	}

	fixed := fixedMessages[errType]
	msg := fixed
	if strings.Contains(fixed, "%d") && code != nil {
		msg = fmt.Sprintf(fixed, *code)
	}
	if cleaner != nil && len(lines) > 0 {
		bodyParts := make([]string, 0, len(lines))
		for i, l := range lines {
			if i != statusIdx {
				bodyParts = append(bodyParts, l)
			}
		}
		body := strings.Join(bodyParts, "\n")
		bodyLines := failureLines(pemRe.ReplaceAllString(body, telemetry.Redacted))
		chosen := said
		if len(bodyLines) > 0 {
			chosen = bodyLines[len(bodyLines)-1]
		}
		msg = messageLine(chosen, cleaner)
	}

	return FailureInfo{
		Type:    errType,
		Code:    code,
		Message: msg,
	}
}

// ModelFailure classifies a failed or empty model response, returning nil when
// the response succeeded.
func ModelFailure(stop string, output any, responseID string, said any, cleaner *telemetry.Cleaner) *ModelFailureInfo {
	var errType string
	switch {
	case stop == "error":
		errType = "model_error"
	case stop == "aborted":
		errType = "aborted"
	case parseTokens(output) == 0 && responseID == "":
		errType = "empty_model_response"
	default:
		return nil
	}
	msg := fixedMessages[errType]
	if cleaner != nil {
		if s, ok := said.(string); ok {
			lines := failureLines(pemRe.ReplaceAllString(s, telemetry.Redacted))
			if len(lines) > 0 {
				msg = messageLine(lines[0], cleaner)
			}
		}
	}
	return &ModelFailureInfo{
		Type:    errType,
		Message: msg,
	}
}

// ---------------------------------------------------------------- shell lexer, comments, heredocs

type heredocEnd struct {
	stripTabs bool
	word      string
}

func isBareHeredocStop(r rune) bool {
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case ';', '&', '|', '<', '>', '(', ')', '\'', '"', '\\':
		return true
	}
	return false
}

func stripHeredocs(command string) string {
	lines := strings.Split(command, "\n")
	kept := make([]string, 0, len(lines))
	var closing []heredocEnd
	for _, line := range lines {
		if len(closing) > 0 {
			cur := closing[0]
			check := line
			if cur.stripTabs {
				check = strings.TrimLeft(line, "\t")
			}
			if check == cur.word {
				closing = closing[1:]
			}
			continue
		}
		kept = append(kept, line)
		for i := 0; i+1 < len(line); i++ {
			if line[i] != '<' || line[i+1] != '<' {
				continue
			}
			if i > 0 && line[i-1] == '<' {
				continue
			}
			if i+2 < len(line) && line[i+2] == '<' {
				continue
			}
			j := i + 2
			stripTabs := false
			if j < len(line) && line[j] == '-' {
				stripTabs = true
				j++
			}
			for j < len(line) && (line[j] == ' ' || line[j] == '\t') {
				j++
			}
			if j >= len(line) {
				break
			}
			var word string
			matched := false
			switch line[j] {
			case '\'':
				if end := strings.IndexByte(line[j+1:], '\''); end >= 0 {
					word = line[j+1 : j+1+end]
					j = j + 1 + end + 1
					matched = true
				}
			case '"':
				if end := strings.IndexByte(line[j+1:], '"'); end >= 0 {
					word = line[j+1 : j+1+end]
					j = j + 1 + end + 1
					matched = true
				}
			default:
				k := j
				if line[k] == '\\' {
					k++
				}
				wStart := k
				for k < len(line) {
					r, size := utf8.DecodeRuneInString(line[k:])
					if isBareHeredocStop(r) {
						break
					}
					k += size
				}
				if k > wStart {
					word = line[wStart:k]
					j = k
					matched = true
				}
			}
			if matched {
				closing = append(closing, heredocEnd{stripTabs: stripTabs, word: word})
				i = j - 1
			}
		}
	}
	return strings.Join(kept, "\n")
}

func isCommentDelimiter(r rune) bool {
	if unicode.IsSpace(r) {
		return true
	}
	switch r {
	case ';', '&', '|', '(', ')', '<', '>':
		return true
	}
	return false
}

// stripComments removes shell comments while preserving line ends and exact
// Python SHELL_COMMENT semantics (\\[^\n]#* consumes immediately following #
// characters after an outside-quote backslash escape, while \\\n does not).
func stripComments(command string) string {
	var b strings.Builder
	b.Grow(len(command))
	n := len(command)
	i := 0
	for i < n {
		c := command[i]
		if c == '\\' {
			if i+1 < n {
				if command[i+1] == '\n' {
					b.WriteString(command[i : i+2])
					i += 2
					continue
				}
				_, w := utf8.DecodeRuneInString(command[i+1:])
				j := i + 1 + w
				for j < n && command[j] == '#' {
					j++
				}
				b.WriteString(command[i:j])
				i = j
				continue
			}
			b.WriteByte(c)
			i++
			continue
		}
		if c == '\'' {
			if end := strings.IndexByte(command[i+1:], '\''); end >= 0 {
				j := i + 1 + end + 1
				b.WriteString(command[i:j])
				i = j
				continue
			}
			b.WriteByte(c)
			i++
			continue
		}
		if c == '"' {
			j := i + 1
			closed := false
			for j < n {
				if command[j] == '\\' && j+1 < n {
					_, w := utf8.DecodeRuneInString(command[j+1:])
					j += 1 + w
					continue
				}
				if command[j] == '"' {
					j++
					closed = true
					break
				}
				_, w := utf8.DecodeRuneInString(command[j:])
				j += w
			}
			if closed {
				b.WriteString(command[i:j])
				i = j
				continue
			}
			b.WriteByte(c)
			i++
			continue
		}
		if c == '#' {
			startsWord := i == 0
			if !startsWord {
				prev, _ := utf8.DecodeLastRuneInString(command[:i])
				startsWord = isCommentDelimiter(prev)
			}
			if startsWord {
				nl := strings.IndexByte(command[i:], '\n')
				if nl < 0 {
					i = n
				} else {
					i += nl
				}
				continue
			}
		}
		_, w := utf8.DecodeRuneInString(command[i:])
		b.WriteString(command[i : i+w])
		i += w
	}
	return b.String()
}

func isShellPunct(r rune) bool {
	switch r {
	case '(', ')', ';', '<', '>', '|', '&', '\n':
		return true
	}
	return false
}

func isShellSpace(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r'
}

// tokenizeShell matches Python shlex.shlex(text, posix=True, punctuation_chars="();<>|&\n")
// with commenters="", whitespace=" \t\r", whitespace_split=True.
func tokenizeShell(text string) ([]string, error) {
	const (
		stSpace = iota
		stWord
		stPunct
		stSingle
		stDouble
	)
	state := stSpace
	var tokens []string
	var cur strings.Builder
	quoted := false

	flush := func() {
		if state == stWord || state == stPunct {
			if cur.Len() > 0 || quoted {
				tokens = append(tokens, cur.String())
			}
			cur.Reset()
			quoted = false
			state = stSpace
		}
	}

	n := len(text)
	i := 0
	for i < n {
		r, w := utf8.DecodeRuneInString(text[i:])
		switch state {
		case stSpace:
			if isShellSpace(r) {
				i += w
				continue
			}
			if isShellPunct(r) {
				state = stPunct
				cur.WriteRune(r)
				i += w
				continue
			}
			if r == '\'' {
				state = stSingle
				quoted = true
				i += w
				continue
			}
			if r == '"' {
				state = stDouble
				quoted = true
				i += w
				continue
			}
			if r == '\\' {
				i += w
				if i >= n {
					return nil, errors.New("no escaped character")
				}
				nr, nw := utf8.DecodeRuneInString(text[i:])
				state = stWord
				cur.WriteRune(nr)
				i += nw
				continue
			}
			state = stWord
			cur.WriteRune(r)
			i += w

		case stPunct:
			if isShellPunct(r) {
				cur.WriteRune(r)
				i += w
				continue
			}
			flush()
			// re-process current rune from stSpace

		case stWord:
			if isShellSpace(r) {
				flush()
				i += w
				continue
			}
			if isShellPunct(r) {
				flush()
				// re-process current rune from stSpace
				continue
			}
			if r == '\'' {
				state = stSingle
				quoted = true
				i += w
				continue
			}
			if r == '"' {
				state = stDouble
				quoted = true
				i += w
				continue
			}
			if r == '\\' {
				i += w
				if i >= n {
					return nil, errors.New("no escaped character")
				}
				nr, nw := utf8.DecodeRuneInString(text[i:])
				cur.WriteRune(nr)
				i += nw
				continue
			}
			cur.WriteRune(r)
			i += w

		case stSingle:
			if r == '\'' {
				state = stWord
				i += w
				continue
			}
			cur.WriteRune(r)
			i += w

		case stDouble:
			if r == '"' {
				state = stWord
				i += w
				continue
			}
			if r == '\\' {
				i += w
				if i >= n {
					return nil, errors.New("no closing quotation")
				}
				nr, nw := utf8.DecodeRuneInString(text[i:])
				if nr == '"' || nr == '\\' {
					cur.WriteRune(nr)
				} else {
					cur.WriteByte('\\')
					cur.WriteRune(nr)
				}
				i += nw
				continue
			}
			cur.WriteRune(r)
			i += w
		}
	}

	if state == stSingle || state == stDouble {
		return nil, errors.New("no closing quotation")
	}
	flush()
	return tokens, nil
}

// CommandTokens strips here-documents and comments and tokenizes a shell command.
// Returns nil when command is not a string or cannot be parsed as shell words.
func CommandTokens(command any) []string {
	s, ok := command.(string)
	if !ok {
		return nil
	}
	toks, err := tokenizeShell(stripComments(stripHeredocs(s)))
	if err != nil {
		return nil
	}
	return toks
}

func isPunctuationToken(tok string) bool {
	if tok == "" {
		return false
	}
	for _, r := range tok {
		if !isShellPunct(r) {
			return false
		}
	}
	return true
}

// SimpleCommands splits shell tokens into simple commands, omitting redirections.
func SimpleCommands(tokens []string) [][]string {
	var commands [][]string
	var words []string
	target := false
	for _, tok := range tokens {
		if isPunctuationToken(tok) {
			target = tok[0] == '<' || tok[0] == '>'
			if !target {
				if len(words) > 0 {
					commands = append(commands, words)
					words = nil
				}
			}
		} else if target {
			target = false
		} else {
			words = append(words, tok)
		}
	}
	if len(words) > 0 {
		commands = append(commands, words)
	}
	return commands
}

var (
	shellKeywords = map[string]bool{
		"!": true, "if": true, "then": true, "elif": true, "else": true,
		"while": true, "until": true, "do": true, "{": true,
	}
	shellInterpreters = map[string]bool{
		"bash": true, "sh": true, "python": true, "python3": true,
	}
	kindPriority = []string{"wait", "lock", "poll", "proofs", "test", "walden", "herdr", "git"}
	skillReaders = map[string]bool{
		"cat": true, "head": true, "sed": true, "less": true, "more": true, "nl": true,
	}
)

func programName(word string) string {
	if idx := strings.LastIndexByte(word, '/'); idx >= 0 {
		return word[idx+1:]
	}
	return word
}

// Program returns the index of the effective program word of a simple command,
// skipping shell keywords, variable assignments, wrappers (env, command, exec,
// nohup, time, timeout), and interpreter invocations (bash, sh, python, python3).
func Program(words []string) (int, bool) {
	index := 0
	count := len(words)
	for index < count {
		word := words[index]
		if word == "for" {
			return 0, false
		}
		if shellKeywords[word] || word == "command" || word == "exec" || word == "nohup" || assignmentRe.MatchString(word) {
			index++
		} else if word == "env" {
			index++
			for index < count && (strings.HasPrefix(words[index], "-") || assignmentRe.MatchString(words[index])) {
				index++
			}
		} else if word == "time" {
			index++
			for index < count && words[index] == "-p" {
				index++
			}
		} else if word == "timeout" {
			index++
			for index < count && strings.HasPrefix(words[index], "-") {
				index++
			}
			index++ // duration
		} else {
			break
		}
	}
	if index >= count {
		return 0, false
	}
	name := programName(words[index])
	if !shellInterpreters[name] {
		return index, true
	}
	isPython := strings.HasPrefix(name, "python")
	for at := index + 1; at < count; at++ {
		opt := words[at]
		if !strings.HasPrefix(opt, "-") {
			return at, true
		}
		if isPython && opt == "-m" {
			if at+1 < count {
				return at + 1, true
			}
			return index, true
		}
		if isPython {
			if opt == "-c" {
				return index, true
			}
		} else {
			if !strings.HasPrefix(opt, "--") && strings.Contains(opt, "c") {
				return index, true
			}
		}
	}
	return index, true
}

func simpleKind(words []string) string {
	at, ok := Program(words)
	if !ok {
		return ""
	}
	parts := strings.Split(words[at], "/")
	name := parts[len(parts)-1]
	follows := ""
	for _, w := range words[at+1:] {
		if !strings.HasPrefix(w, "-") {
			follows = w
			break
		}
	}
	if name == "hc" || name == "herdr-core" || name == "factory" && len(words) > at+2 && words[at+1] == "agents" && (words[at+2] == "send" || words[at+2] == "read") {
		return "herdr"
	}
	if name == "walden" || name == "herdr" || name == "git" {
		return name
	}
	if name == "wait"+".py" || (name == "factory" && follows == "wait") {
		return "wait"
	}
	if name == "with-lock.sh" || (name == "factory" && follows == "lock") {
		return "lock"
	}
	if name == "sleep" {
		return "poll"
	}
	if name == "run-proofs.py" {
		return "proofs"
	}
	if strings.HasSuffix(name, ".test.sh") || name == "pytest" || name == "bats" {
		return "test"
	}
	if (name == "run.sh" || name == "lint.sh") && len(parts) >= 2 && parts[len(parts)-2] == "tests" {
		return "test"
	}
	if (name == "go" || name == "cargo" || name == "npm" || name == "pnpm" || name == "yarn" || name == "make") && follows == "test" {
		return "test"
	}
	return ""
}

// CommandKind classifies a tokenized shell command into one of wait, lock, poll,
// proofs, test, walden, herdr, git, or other.
func CommandKind(tokens []string) string {
	found := map[string]bool{}
	for _, words := range SimpleCommands(tokens) {
		if k := simpleKind(words); k != "" {
			found[k] = true
		}
	}
	for _, k := range kindPriority {
		if found[k] {
			return k
		}
	}
	return "other"
}

// ---------------------------------------------------------------- dispatches

func expandVar(word string, table map[string]string) (string, bool) {
	unknown := false
	out := variableRe.ReplaceAllStringFunc(word, func(m string) string {
		sub := variableRe.FindStringSubmatch(m)
		name := sub[1]
		if name == "" {
			name = sub[2]
		}
		val, ok := table[name]
		if !ok {
			unknown = true
			return ""
		}
		return val
	})
	if unknown || strings.Contains(out, "$") || strings.Contains(out, "`") {
		return "", false
	}
	return out, true
}

func shellStep(words []string, table map[string]string) {
	if words[0] == "cd" {
		var (
			target string
			ok     bool
		)
		if len(words) == 2 && words[1] != "-" {
			target, ok = expandVar(words[1], table)
		}
		if ok && target != "" && filepath.IsAbs(target) {
			table["PWD"] = filepath.Clean(target)
		} else if ok && target != "" {
			if cur, hasPWD := table["PWD"]; hasPWD {
				table["PWD"] = filepath.Clean(filepath.Join(cur, target))
			} else {
				delete(table, "PWD")
			}
		} else {
			delete(table, "PWD")
		}
		return
	}
	assigns := words
	if words[0] == "export" {
		assigns = words[1:]
	}
	matches := make([][]string, len(assigns))
	for i, w := range assigns {
		m := assignmentRe.FindStringSubmatch(w)
		if m == nil {
			return
		}
		matches[i] = m
	}
	for _, m := range matches {
		if text, ok := expandVar(m[2], table); ok {
			table[m[1]] = text
		} else {
			delete(table, m[1])
		}
	}
}

// DispatchRuns only inspects simple commands at their executable position.
// Never interpret a mention of a command in another program's arguments.
func DispatchRuns(tokens []string, pwd string) []DispatchRun {
	return dispatchRuns(tokens, pwd, pwd, pwd)
}

func dispatchRuns(tokens []string, pwd, factory, realFactory string) []DispatchRun {
	table := map[string]string{}
	if pwd != "" {
		table["PWD"] = pwd
	}
	runs := []DispatchRun{}
	for _, cmd := range SimpleCommands(tokens) {
		if at, ok := Program(cmd); ok {
			if run, ok := dispatch(cmd, at, table, factory, realFactory); ok {
				runs = append(runs, run)
				if len(runs) == MaxRuns {
					break
				}
			}
		}
		shellStep(cmd, table)
	}
	return runs
}

var localTarget = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func dispatch(cmd []string, at int, table map[string]string, factory, realFactory string) (DispatchRun, bool) {
	var run DispatchRun
	program := programName(cmd[at])
	args := cmd[at+1:]
	var mode string
	switch program {
	case "herdr":
		if len(args) < 2 || args[0] != "agent" || args[1] != "prompt" {
			return run, false
		}
		args = args[2:]
	case "hc", "herdr-core":
		if len(args) > 0 && args[0] == "--json" {
			args = args[1:]
		}
		if len(args) < 1 || args[0] != "send" {
			return run, false
		}
		mode, args = "hc:", args[1:]
	case "factory":
		if len(args) < 2 || args[0] != "agents" || args[1] != "send" {
			return run, false
		}
		mode, args = "factory:", args[2:]
	default:
		return run, false
	}
	if mode != "" {
		for _, key := range []string{"HC_SOCKET", "HC_SESSION"} {
			if _, set := table[key]; set {
				return run, false
			}
			for _, w := range cmd[:at] {
				if strings.HasPrefix(w, key+"=") {
					return run, false
				}
			}
		}
	}
	var positional []string
	var text string
	seen := map[string]bool{}
	flags := true
	for len(args) > 0 {
		w := args[0]
		args = args[1:]
		if flags && w == "--" {
			flags = false
			continue
		}
		if !flags || !strings.HasPrefix(w, "-") {
			positional = append(positional, w)
			continue
		}
		key, value, eq := strings.Cut(w, "=")
		if seen[key] {
			return run, false
		}
		seen[key] = true
		switch {
		case mode == "" && key == "--wait", mode == "hc:" && (key == "--json" || key == "--wait" || key == "--force"):
			if eq {
				return run, false
			}
		case mode == "factory:" && (key == "--text" || key == "--factory"), mode == "hc:" && (key == "--timeout" || key == "--if"):
			if !eq {
				if len(args) == 0 {
					return run, false
				}
				value, args = args[0], args[1:]
			}
			switch key {
			case "--text":
				text = value
			case "--factory":
				dir, ok := expandVar(value, table)
				if !ok || dir == "" {
					return run, false
				}
				if !filepath.IsAbs(dir) {
					if table["PWD"] == "" {
						return run, false
					}
					dir = filepath.Join(table["PWD"], dir)
				}
				if filepath.Clean(dir) != factory && filepath.Clean(dir) != realFactory {
					return run, false
				}
			case "--if":
				if value != "working" && value != "idle" {
					return run, false
				}
			case "--timeout":
				if n, err := strconv.ParseFloat(value, 64); err != nil || !(n > 0) || math.IsInf(n, 0) {
					return run, false
				}
			}
		default:
			return run, false
		}
	}
	if mode == "factory:" {
		if len(positional) != 1 || !seen["--text"] {
			return run, false
		}
	} else if len(positional) == 2 {
		text = positional[1]
	} else if mode != "" || len(positional) != 1 {
		return run, false
	}
	target, ok := expandVar(positional[0], table)
	if !ok || !localTarget.MatchString(target) || (mode == "factory:" && round.AddressShaped(target)) {
		return run, false
	}
	if expanded, ok := expandVar(text, table); ok {
		message := strings.TrimSpace(expanded)
		if strings.HasPrefix(message, "/") || mode != "" && message == "" {
			return run, false
		}
		if message != "" {
			run.Digest = telemetry.SHA(message, 16)
		}
	} else if mode != "" {
		return run, false
	}
	run.Agent = mode + target
	return run, true
}

// ---------------------------------------------------------------- skills and queued prompts

func validSkillName(v any) string {
	s, ok := v.(string)
	if !ok || !skillNameRe.MatchString(s) {
		return ""
	}
	return s
}

func skillOfPath(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	parts := strings.Split(s, "/")
	if len(parts) < 3 || parts[len(parts)-1] != "SKILL.md" || parts[len(parts)-3] != "skills" {
		return ""
	}
	return validSkillName(parts[len(parts)-2])
}

func mergeSkills(dst []string, more []string, most int) []string {
	if dst == nil {
		dst = []string{}
	}
	for _, name := range more {
		if name == "" || len(dst) >= most {
			continue
		}
		if !containsStr(dst, name) {
			dst = append(dst, name)
		}
	}
	return dst
}

// CallSkills returns the distinct skill names loaded by a tool call (via Claude
// Skill, pi read / Claude Read, or shell cat/head/sed/less/more/nl on
// .../skills/<name>/SKILL.md), capped at MaxCallSkills.
func CallSkills(kind, name string, arguments map[string]any, tokens []string) []string {
	var found []string
	readTool, readKey := "read", "path"
	if kind == "claude" {
		readTool, readKey = "Read", "file_path"
	}
	switch {
	case kind == "claude" && name == "Skill":
		found = append(found, validSkillName(arguments["skill"]))
	case name == readTool:
		found = append(found, skillOfPath(arguments[readKey]))
	case name == shellToolName(kind):
		for _, words := range SimpleCommands(tokens) {
			at, ok := Program(words)
			if ok && skillReaders[programName(words[at])] {
				for _, w := range words[at+1:] {
					found = append(found, skillOfPath(w))
				}
			}
		}
	}
	return mergeSkills([]string{}, found, MaxCallSkills)
}

// SkillPromptName extracts the skill name from a pi user prompt starting with
// `<skill name="<name>"`, or "" when absent or invalid.
func SkillPromptName(text string) string {
	m := skillPromptRe.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	return validSkillName(m[1])
}

// QueuedPromptText returns the prompt string of a Claude Code queued_command
// prompt attachment line, or ("", false) otherwise.
func QueuedPromptText(line map[string]any) (string, bool) {
	if line["type"] != "attachment" {
		return "", false
	}
	att, ok := line["attachment"].(map[string]any)
	if !ok {
		return "", false
	}
	if att["type"] != "queued_command" || att["commandMode"] != "prompt" {
		return "", false
	}
	p, ok := att["prompt"].(string)
	return p, ok
}
