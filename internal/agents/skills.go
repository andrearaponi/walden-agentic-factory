package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// What the preview shows of the skills of a row: the files that the CLI gets,
// and what hides them from the agent. Nothing here changes what a row accepts
// or what a start writes, and what is not read is never reported as unmarked.

// skillFile is one file that an agent CLI can load as a skill.
type skillFile struct {
	path    string
	folder  string // the name of its folder
	other   string // the name of its file, when that is not SKILL.md
	name    string // the name that the agent sees
	hidden  bool   // disable-model-invocation: true
	unclear bool   // the words of the mark are there, and no value was read
	unread  bool   // the front matter has a form that is not read here
	problem string // why pi loads nothing from it
}

const cannotRead = "it cannot be read"

// skillEntry is one entry of the skills column with the path that the CLI gets for it.
type skillEntry struct{ entry, path string }

var topKeyRE = regexp.MustCompile(`^([A-Za-z0-9_.-]+):(?:[ \t]+(.*))?$`)

// frontHead gives the text between the two lines of dashes.
func frontHead(raw string) (string, bool) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.ReplaceAll(strings.ReplaceAll(raw, "\r\n", "\n"), "\r", "\n")
	if !strings.HasPrefix(raw, "---") {
		return "", false
	}
	head, _, ok := strings.Cut(raw[3:], "\n---")
	return head, ok
}

// frontMatter gives the top-level scalars. It is no YAML parser: it reads plain,
// quoted and block text under a plain key, and says when the head has more.
func frontMatter(head string) (values map[string]string, unread bool) {
	values = map[string]string{}
	key := ""
	lines := strings.Split(head, "\n")
	for _, line := range lines[1:] { // the first is what follows the dashes
		text := strings.TrimSpace(line)
		indented := text != "" && (line[0] == ' ' || line[0] == '\t')
		switch {
		case text == "":
		case indented && key != "":
			values[key] = strings.TrimSpace(values[key] + " " + text)
		case strings.HasPrefix(text, "#"):
		case indented:
			unread = true
		default:
			if m := topKeyRE.FindStringSubmatch(line); m != nil {
				key = m[1]
				value := strings.TrimSpace(m[2])
				if value != "" && strings.ContainsRune("|>", rune(value[0])) {
					value = ""
				}
				values[key] = scalar(value)
			} else if key == "" || text != "-" && !strings.HasPrefix(text, "- ") {
				unread = true
			}
		}
	}
	return values, unread
}

func scalar(v string) string {
	if v == "" || v[0] == '#' || v == "~" || v == "null" {
		return ""
	}
	if q := v[0]; q == '"' || q == '\'' {
		if end := strings.IndexByte(v[1:], q); end >= 0 {
			return strings.TrimSpace(v[1 : 1+end])
		}
		return strings.TrimSpace(v[1:])
	}
	if i := strings.Index(v, " #"); i >= 0 {
		v = v[:i]
	}
	return strings.TrimSpace(v)
}

func readSkill(file string) skillFile {
	s := skillFile{path: file, folder: filepath.Base(filepath.Dir(file))}
	if base := filepath.Base(file); base != "SKILL.md" {
		s.other = strings.TrimSuffix(base, ".md")
		if filepath.Dir(file) == filepath.Join(claudeConfigDir(), "commands") {
			s.folder = s.other
		}
	}
	s.name = s.folder
	raw, err := os.ReadFile(file)
	if err != nil {
		s.problem, s.unread = cannotRead, true
		return s
	}
	head, ok := frontHead(string(raw))
	var values map[string]string
	if ok {
		values, s.unread = frontMatter(head)
	}
	if !s.unread && values["name"] != "" {
		s.name = values["name"]
	}
	mark := strings.ToLower(values["disable-model-invocation"])
	s.hidden = mark == "true"
	s.unclear = mark != "true" && mark != "false" && strings.Contains(head, "disable-model-invocation")
	if values["description"] == "" && !s.unread {
		s.problem = "it has no description"
	}
	return s
}

// piSkills gives what pi 1.11.0 loads from the path of a --skill option: an own
// SKILL.md ends the search, a lone Markdown file counts at the top only, and no
// folder whose name starts with a dot and no node_modules is entered.
func piSkills(p string) (found []skillFile, why string) {
	info, err := os.Stat(p)
	switch {
	case err != nil:
		return nil, cannotRead
	case !info.IsDir() && !strings.HasSuffix(p, ".md"):
		return nil, "it is not a Markdown file"
	case !info.IsDir():
		if s := readSkill(p); s.problem != "" {
			return nil, s.problem
		} else {
			return []skillFile{s}, ""
		}
	}
	seen := map[string]bool{}
	var walk func(dir string, top bool)
	walk = func(dir string, top bool) {
		real := realPath(dir)
		if seen[real] {
			return
		}
		seen[real] = true
		take := func(file string) {
			if s := readSkill(file); s.problem == "" {
				found = append(found, s)
			} else if why == "" {
				why = file + ": " + s.problem
			}
		}
		if own, ok := ownSkill(dir); ok {
			take(own)
			return
		}
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
				continue
			}
			full := filepath.Join(dir, e.Name())
			info, err := os.Stat(full)
			switch {
			case err != nil:
			case info.IsDir():
				walk(full, false)
			case top && info.Mode().IsRegular() && strings.HasSuffix(e.Name(), ".md"):
				take(full)
			}
		}
	}
	walk(p, true)
	if len(found) > 0 {
		return found, ""
	}
	if why == "" {
		why = "it has no skill that pi reaches"
	}
	return nil, why
}

// ownSkill gives the SKILL.md of a folder. pi compares the name as it is
// written, also on a disk that ignores case.
func ownSkill(dir string) (string, bool) {
	entries, _ := os.ReadDir(dir)
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == "SKILL.md" }) {
		return "", false
	}
	file := filepath.Join(dir, "SKILL.md")
	info, err := os.Stat(file)
	return file, err == nil && info.Mode().IsRegular()
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

var (
	errUnreadable = errors.New("cannot be read")
	errNotJSON    = errors.New("is not the JSON that was expected")
)

// jsonObject reads a settings file as an object with its keys as they are
// written. A file that is not there is an empty one.
func jsonObject(file string) (map[string]json.RawMessage, error) {
	raw, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, errUnreadable
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(raw, &doc) != nil {
		return nil, errNotJSON
	}
	return doc, nil
}

// field reads one key of an object into v. A key that is absent leaves v as it is.
func field(doc map[string]json.RawMessage, key string, v any) error {
	if raw, ok := doc[key]; ok && json.Unmarshal(raw, v) != nil {
		return errNotJSON
	}
	return nil
}

// claudeSettings holds what a settings file of Claude Code says about skills:
// skillOverrides, and whether a permission rule denies one.
type claudeSettings struct {
	overrides map[string]any
	denies    bool
}

func readClaudeSettings(file string) (claudeSettings, error) {
	var out claudeSettings
	doc, err := jsonObject(file)
	if err != nil {
		return out, err
	}
	var permissions map[string]json.RawMessage
	var deny []string
	if err := field(doc, "skillOverrides", &out.overrides); err != nil {
		return claudeSettings{}, err
	}
	if err := field(doc, "permissions", &permissions); err != nil {
		return claudeSettings{}, err
	}
	if err := field(permissions, "deny", &deny); err != nil {
		return claudeSettings{}, err
	}
	out.denies = slices.ContainsFunc(deny, func(r string) bool { return r == "Skill" || strings.HasPrefix(r, "Skill(") })
	return out, nil
}

// overrideOf says what a value of skillOverrides does. A value that is none of
// the four is not read.
func overrideOf(value any) (mark string, known bool) {
	switch value {
	case "off", "user-invocable-only":
		return value.(string), true
	case "on", "name-only":
		return "", true
	}
	return "", false
}

// previewSkills prints the skills of a row after its command.
func previewSkills(w io.Writer, p launchPlan) {
	if len(p.skills) == 0 {
		return
	}
	warn := func(format string, args ...any) { fmt.Fprintf(w, "  ! "+p.row.Name+": "+format+"\n", args...) }
	line := func(entry string, s skillFile) {
		fmt.Fprintf(w, "  skill %s: %s, %s\n", shown(entry), shown(s.name), shown(s.path))
	}
	marks := func(s skillFile) {
		if s.hidden {
			warn("%s is hidden from the agent: disable-model-invocation in %s", shown(s.name), shown(s.path))
		}
		switch {
		case s.problem == cannotRead:
			warn("not checked: %s cannot be read", shown(s.path))
		case s.unread:
			warn("not checked: %s has a front matter that is not read here", shown(s.path))
		case s.unclear:
			warn("not checked: %s has disable-model-invocation in a form that is not read here", shown(s.path))
		}
	}
	switch p.row.Kind {
	case "pi":
		previewPi(p, line, marks, warn)
	case "claude":
		previewClaude(w, p, line, marks, warn)
	}
}

func previewPi(p launchPlan, line func(string, skillFile), marks func(skillFile), warn func(string, ...any)) {
	// A row loads a skill that the operator turned off for pi, so this says it.
	pi, unchecked := readPiSettings(), false
	names, files := map[string]string{}, map[string]bool{}
	for _, e := range p.skills {
		found, why := piSkills(e.path)
		if len(found) == 0 {
			warn("pi would load no skill from %s: %s", shown(e.entry), shown(why))
			continue
		}
		for _, s := range found {
			real := realPath(s.path)
			if files[real] { // the same file through another entry is no collision
				line(e.entry, s)
				continue
			}
			if !s.unread { // a name that was not read is compared with none
				if first, taken := names[s.name]; taken {
					warn("pi would drop %s of %s: %s has the name %s first", shown(s.path), shown(e.entry), shown(first), shown(s.name))
					continue
				}
				names[s.name] = s.path
			}
			files[real] = true
			line(e.entry, s)
			marks(s)
			mark, err := piMark(pi, s)
			switch {
			case mark != "":
				if mark == "turned off" {
					mark = shown(s.name) + " is turned off for pi"
				}
				warn("%s in %s, and this row loads it", mark, shown(pi.file))
			case err != nil && !unchecked:
				unchecked = true // one line for the row
				warn("not checked: %s %v", shown(pi.file), err)
			}
		}
	}
}

func previewClaude(w io.Writer, p launchPlan, line func(string, skillFile), marks func(skillFile), warn func(string, ...any)) {
	base := claudeConfigDir()
	if os.Getenv("CLAUDE_CONFIG_DIR") == "" {
		fmt.Fprintf(w, "  skills searched in %s; the worker reads another folder if the Core server sets CLAUDE_CONFIG_DIR\n", shown(base))
	} else {
		fmt.Fprintf(w, "  skills searched in %s\n", shown(base))
	}
	userFile := filepath.Join(base, "settings.json")
	user, err := readClaudeSettings(userFile)
	if err != nil {
		warn("not checked: %s %v", shown(userFile), err)
	}
	for _, e := range p.skills {
		file := e.path
		if info, err := os.Stat(file); err == nil && info.IsDir() {
			file = filepath.Join(file, "SKILL.md")
		}
		s := readSkill(file)
		if s.other != "" || s.unread {
			s.name = e.entry // a command, or a name that was not read
		}
		line(e.entry, s)
		marks(s)
		// Discovery can have found it under another name than the one read here.
		for _, n := range uniq(e.entry, s.name, s.folder, s.other) {
			// The row's own value wins over that of the searched folder.
			value, from := p.overrides[n], shown(p.overridesFrom)
			if _, own := p.overrides[n]; !own {
				var set bool
				if value, set = user.overrides[n]; !set {
					continue
				}
				from = shown(userFile)
			}
			switch mark, known := overrideOf(value); {
			case !known:
				warn("not checked: %s gives %q a value that is not read here", from, n)
			case mark != "":
				warn("%s is hidden from the agent: %q is %s in %s", shown(s.name), n, mark, from)
			}
		}
	}
}

func uniq(names ...string) (out []string) {
	for _, n := range names {
		if n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

// shown writes the home of the caller as ~ and keeps a name or a path of
// somebody else on its line of the terminal.
func shown(s string) string {
	if home := os.Getenv("HOME"); home != "" {
		s = strings.ReplaceAll(s, strings.TrimSuffix(home, "/")+"/", "~/")
	}
	q := fmt.Sprintf("%q", s)
	if q[1:len(q)-1] == s {
		return s
	}
	return q
}
