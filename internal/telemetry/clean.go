package telemetry

import (
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Caps holds per-attribute UTF-8 byte limits smaller than MaxText.
var Caps = map[string]int{
	"gen_ai.tool.call.arguments": 4096,
	"gen_ai.tool.call.result":    4096,
	"factory.thinking":           2048,
}

var (
	userFolderRe     = regexp.MustCompile(`/(home|Users)/([^/\s"'` + "`" + `<>:;,|()\[\]{}]+)`)
	dashUserFolderRe = regexp.MustCompile(`-(home|Users)-([A-Za-z0-9._]+)`)
	pemRe            = regexp.MustCompile(`(?s)-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----.*?(?:-----END (?:[A-Z0-9]+ )*PRIVATE KEY-----|\z)`)
	bearerRe         = regexp.MustCompile(`(?i)\b(Bearer[ \t]+)[A-Za-z0-9._~+/=-]+`)
	unquotedValRe    = regexp.MustCompile(`(?i)^(?:(?:Basic|Bearer|Token|Digest)[ \t]+)?(?:\[REDACTED\]|[^\s,;&"'})\]])+`)
	tokenPatterns    = []*regexp.Regexp{
		regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
		regexp.MustCompile(`sk-[A-Za-z0-9_-]{16,}`),
	}
)

// Cleaner redacts paths, secrets, and user names, and caps text length.
type Cleaner struct {
	factoryPaths   []string
	piFactoryPaths []string
	clFactoryPaths []string
	homePaths      []string
	secretValues   []string
	userRe         *regexp.Regexp
	userPrefixRes  []*regexp.Regexp
}

// NewCleaner constructs a Cleaner for the given factory paths, home folder,
// user names, and configured secret values.
func NewCleaner(absFactory, realFactory, homeDir string, userNames, secretValues []string) *Cleaner {
	factorySet := map[string]struct{}{}
	for _, p := range []string{absFactory, realFactory} {
		if p != "" && p != "/" {
			trimmed := strings.TrimRight(p, "/")
			if trimmed == "" {
				trimmed = p
			}
			factorySet[trimmed] = struct{}{}
		}
	}
	factoryPaths := sortedLongestFirst(factorySet)

	piFactoryPaths := make([]string, 0, len(factoryPaths))
	clFactoryPaths := make([]string, 0, len(factoryPaths))
	for _, p := range factoryPaths {
		if strings.HasPrefix(p, "/") && len(p) > 1 {
			piFactoryPaths = append(piFactoryPaths, strings.ReplaceAll(p[1:], "/", "-"))
		}
		clFactoryPaths = append(clFactoryPaths, claudeDashEncode(p))
	}

	homeSet := map[string]struct{}{}
	if homeDir != "" {
		candidates := []string{homeDir}
		if realHome, err := filepath.EvalSymlinks(homeDir); err == nil && realHome != "" {
			candidates = append(candidates, realHome)
		}
		for _, p := range candidates {
			trimmed := strings.TrimRight(p, "/")
			if trimmed != "" {
				homeSet[trimmed] = struct{}{}
			}
		}
	}
	homePaths := sortedLongestFirst(homeSet)

	// Collect user names >= 3 runes, deduplicated case-insensitively, longest-first.
	seenLower := map[string]string{}
	for _, raw := range userNames {
		name := strings.TrimSpace(raw)
		if utf8.RuneCountInString(name) < 3 {
			continue
		}
		lower := strings.ToLower(name)
		if _, exists := seenLower[lower]; !exists {
			seenLower[lower] = name
		}
	}
	names := make([]string, 0, len(seenLower))
	for _, name := range seenLower {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(names[i]), utf8.RuneCountInString(names[j])
		if li != lj {
			return li > lj
		}
		return names[i] < names[j]
	})

	var userRe *regexp.Regexp
	var userPrefixRes []*regexp.Regexp
	if len(names) > 0 {
		quoted := make([]string, len(names))
		userPrefixRes = make([]*regexp.Regexp, len(names))
		for i, n := range names {
			q := regexp.QuoteMeta(n)
			quoted[i] = q
			userPrefixRes[i] = regexp.MustCompile(`(?i)^` + q)
		}
		userRe = regexp.MustCompile(`(?i)(?:` + strings.Join(quoted, "|") + `)`)
	}

	secrets := append([]string(nil), secretValues...)
	sort.Slice(secrets, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(secrets[i]), utf8.RuneCountInString(secrets[j])
		if li != lj {
			return li > lj
		}
		return secrets[i] < secrets[j]
	})

	return &Cleaner{
		factoryPaths:   factoryPaths,
		piFactoryPaths: piFactoryPaths,
		clFactoryPaths: clFactoryPaths,
		homePaths:      homePaths,
		secretValues:   secrets,
		userRe:         userRe,
		userPrefixRes:  userPrefixRes,
	}
}

func sortedLongestFirst(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for p := range set {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool {
		li, lj := utf8.RuneCountInString(out[i]), utf8.RuneCountInString(out[j])
		if li != lj {
			return li > lj
		}
		return out[i] < out[j]
	})
	return out
}

func claudeDashEncode(p string) string {
	var b strings.Builder
	b.Grow(len(p))
	for _, r := range p {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

func isPathChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
}

func isDashLeftChar(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_'
}

func isASCIIAlnum(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func isASCIIAlnumOrHyphen(c byte) bool {
	return isASCIIAlnum(c) || c == '-'
}

func isKeyChar(c byte) bool {
	return isASCIIAlnum(c) || c == '_' || c == '.' || c == '-'
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func atPathStart(s string, start int) bool {
	i := start
	for i > 0 && isPathChar(s[i-1]) {
		i--
	}
	return !(0 < i && i < start && s[i-1] == '/')
}

func replacePathAtStart(s, literal, replacement string) string {
	if literal == "" || !strings.Contains(s, literal) {
		return s
	}
	var b strings.Builder
	copied := 0
	pos := 0
	for pos < len(s) {
		rel := strings.Index(s[pos:], literal)
		if rel < 0 {
			break
		}
		start := pos + rel
		end := start + len(literal)
		if end < len(s) && isPathChar(s[end]) {
			pos = start + 1
			continue
		}
		if !atPathStart(s, start) {
			pos = end
			continue
		}
		b.WriteString(s[copied:start])
		b.WriteString(replacement)
		copied = end
		pos = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

func replacePiDashPath(s, encoded string) string {
	if encoded == "" || !strings.Contains(s, encoded) {
		return s
	}
	var b strings.Builder
	copied := 0
	pos := 0
	for pos < len(s) {
		rel := strings.Index(s[pos:], encoded)
		if rel < 0 {
			break
		}
		start := pos + rel
		end := start + len(encoded)
		if start < 2 || s[start-2:start] != "--" || (end < len(s) && isASCIIAlnum(s[end])) {
			pos = start + 1
			continue
		}
		b.WriteString(s[copied:start])
		b.WriteString("<factory>")
		copied = end
		pos = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

func replaceClaudeDashPath(s, encoded string) string {
	if encoded == "" || !strings.Contains(s, encoded) {
		return s
	}
	var b strings.Builder
	copied := 0
	pos := 0
	for pos < len(s) {
		rel := strings.Index(s[pos:], encoded)
		if rel < 0 {
			break
		}
		start := pos + rel
		end := start + len(encoded)
		if (start > 0 && isASCIIAlnumOrHyphen(s[start-1])) || (end < len(s) && isASCIIAlnum(s[end])) {
			pos = start + 1
			continue
		}
		b.WriteString(s[copied:start])
		b.WriteString("<factory>")
		copied = end
		pos = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

func replaceUserFolders(s string) string {
	matches := userFolderRe.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		return s
	}
	var b strings.Builder
	copied := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		if !atPathStart(s, start) {
			continue
		}
		b.WriteString(s[copied:start])
		b.WriteByte('/')
		b.WriteString(s[m[2]:m[3]])
		b.WriteString("/<user>")
		copied = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

func replaceDashUserFolders(s string) string {
	matches := dashUserFolderRe.FindAllStringSubmatchIndex(s, -1)
	if len(matches) == 0 {
		return s
	}
	var b strings.Builder
	copied := 0
	for _, m := range matches {
		start, end := m[0], m[1]
		if start > 0 && isDashLeftChar(s[start-1]) {
			continue
		}
		b.WriteString(s[copied:start])
		b.WriteByte('-')
		b.WriteString(s[m[2]:m[3]])
		b.WriteString("-<user>")
		copied = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

// IsSecretName reports whether key is a secret key/attribute name:
// all bytes in [A-Za-z0-9_.-], and lowercased key contains any of
// password, passwd, secret, authorization, api_key, apikey, api-key anywhere,
// OR token at an index not immediately followed by an ASCII letter [a-z].
func IsSecretName(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		if !isKeyChar(key[i]) {
			return false
		}
	}
	lower := strings.ToLower(key)
	for _, word := range []string{"password", "passwd", "secret", "authorization", "api_key", "apikey", "api-key"} {
		if strings.Contains(lower, word) {
			return true
		}
	}
	offset := 0
	for {
		idx := strings.Index(lower[offset:], "token")
		if idx < 0 {
			return false
		}
		end := offset + idx + len("token")
		if end == len(lower) || lower[end] < 'a' || lower[end] > 'z' {
			return true
		}
		offset = offset + idx + 1
	}
}

// IsSecretName delegates to the package-level IsSecretName function.
func (c *Cleaner) IsSecretName(key string) bool {
	return IsSecretName(key)
}

// redactKeyValues replaces values following secret keys with [REDACTED],
// preserving quotes around quoted values and leaving empty quoted values intact.
func redactKeyValues(text string) string {
	var out strings.Builder
	pos := 0
	scan := 0
	n := len(text)
	for scan < n {
		if !isKeyChar(text[scan]) {
			scan++
			continue
		}
		if scan > 0 && isASCIIAlnum(text[scan-1]) {
			// Skip past any characters that cannot start a key not preceded by alnum.
			scan++
			continue
		}
		kStart := scan
		kEnd := kStart
		for kEnd < n && isKeyChar(text[kEnd]) {
			kEnd++
		}
		key := text[kStart:kEnd]
		if !IsSecretName(key) {
			scan = kEnd
			continue
		}

		// Optional closing quote of key name (e.g. JSON "password": "val")
		p := kEnd
		if p < n && (text[p] == '"' || text[p] == '\'') {
			p++
		}
		for p < n && (text[p] == ' ' || text[p] == '\t') {
			p++
		}
		if p >= n || (text[p] != '=' && text[p] != ':') {
			scan = kEnd
			continue
		}
		p++ // consume '=' or ':'
		for p < n && (text[p] == ' ' || text[p] == '\t') {
			p++
		}
		valStart := p

		if valStart < n && (text[valStart] == '"' || text[valStart] == '\'') {
			quote := text[valStart]
			end := strings.IndexByte(text[valStart+1:], quote)
			if end < 0 {
				end = n
			} else {
				end = valStart + 1 + end
			}
			if end > valStart+1 {
				out.WriteString(text[pos : valStart+1])
				out.WriteString(Redacted)
				pos = end
				scan = end
			} else {
				out.WriteString(text[pos:end])
				pos = end
				scan = end
			}
			continue
		}

		loc := unquotedValRe.FindStringIndex(text[valStart:])
		if loc == nil {
			out.WriteString(text[pos:valStart])
			pos = valStart
			scan = valStart
			continue
		}
		matched := text[valStart : valStart+loc[1]]
		if matched == Redacted {
			out.WriteString(text[pos:valStart])
			pos = valStart
			scan = valStart
			continue
		}
		out.WriteString(text[pos:valStart])
		out.WriteString(Redacted)
		pos = valStart + loc[1]
		scan = pos
	}
	if pos == 0 {
		return text
	}
	out.WriteString(text[pos:])
	return out.String()
}

func (c *Cleaner) replaceUserNames(s string) string {
	if c.userRe == nil {
		return s
	}
	var b strings.Builder
	copied := 0
	pos := 0
	for pos < len(s) {
		loc := c.userRe.FindStringIndex(s[pos:])
		if loc == nil {
			break
		}
		start := pos + loc[0]
		end := pos + loc[1]

		prevWord := false
		if start > 0 {
			r, _ := utf8.DecodeLastRuneInString(s[:start])
			prevWord = isWordRune(r)
		}
		nextWord := false
		if end < len(s) {
			r, _ := utf8.DecodeRuneInString(s[end:])
			nextWord = isWordRune(r)
		}
		if !prevWord && nextWord {
			// Match Python alternation backtracking: if a longer name (e.g. "foo-bar")
			// fails the trailing word boundary, try shorter names matching at start.
			for _, pRe := range c.userPrefixRes {
				m := pRe.FindStringIndex(s[start:])
				if m == nil {
					continue
				}
				candEnd := start + m[1]
				if candEnd >= end {
					continue
				}
				candNextWord := false
				if candEnd < len(s) {
					r, _ := utf8.DecodeRuneInString(s[candEnd:])
					candNextWord = isWordRune(r)
				}
				if !candNextWord {
					end = candEnd
					nextWord = false
					break
				}
			}
		}
		if prevWord || nextWord {
			_, w := utf8.DecodeRuneInString(s[start:])
			if w <= 0 {
				w = 1
			}
			pos = start + w
			continue
		}

		if start > 0 && end < len(s) {
			wrapped := s[start-1 : end+1]
			if wrapped == "<user>" || wrapped == "<factory>" || wrapped == Redacted {
				pos = end
				continue
			}
		}

		b.WriteString(s[copied:start])
		b.WriteString("<user>")
		copied = end
		pos = end
	}
	if copied == 0 {
		return s
	}
	b.WriteString(s[copied:])
	return b.String()
}

// Basic cleans text without truncating it: UTF-8 normalization, paths,
// secrets, and whole-word user names (in that order).
func (c *Cleaner) Basic(text string) string {
	s := strings.ToValidUTF8(text, "\ufffd")

	// 1. Paths
	for _, p := range c.factoryPaths {
		s = replacePathAtStart(s, p, "<factory>")
	}
	for _, p := range c.piFactoryPaths {
		s = replacePiDashPath(s, p)
	}
	for _, p := range c.clFactoryPaths {
		s = replaceClaudeDashPath(s, p)
	}
	for _, p := range c.homePaths {
		s = replacePathAtStart(s, p, "~")
	}
	s = replaceUserFolders(s)
	s = replaceDashUserFolders(s)

	// 2. Secrets
	s = pemRe.ReplaceAllString(s, Redacted)
	s = redactKeyValues(s)
	s = bearerRe.ReplaceAllString(s, "${1}"+Redacted)
	for _, re := range tokenPatterns {
		s = re.ReplaceAllString(s, Redacted)
	}
	for _, v := range c.secretValues {
		s = strings.ReplaceAll(s, v, Redacted)
	}

	// 3. User names (after paths and secrets)
	s = c.replaceUserNames(s)
	return s
}

// Clean runs Basic and truncates the result to at most limit UTF-8 bytes at a
// rune boundary, returning (cleaned, truncated, originalBytesAfterRedaction).
func (c *Cleaner) Clean(text string, limit int) (string, bool, int) {
	if limit <= 0 {
		limit = MaxText
	}
	redacted := c.Basic(text)
	orig := len(redacted)
	if orig <= limit {
		return redacted, false, orig
	}
	return TruncateUTF8(redacted, limit), true, orig
}

// TruncateUTF8 truncates s to at most limit bytes on a valid UTF-8 rune boundary.
func TruncateUTF8(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	n := limit
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
