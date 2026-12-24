package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Who hid a skill: its author, in the file, or the operator, for one CLI, in a
// settings file. The operator marks the path or the name by which that CLI found
// the skill, so another path, name or copy of it is looked for too. Nothing but
// the name that is off and its mark is ever printed from a settings file, and
// what is not read is "not checked".

var (
	errPattern   = errors.New("has a pattern that is not read here")
	errPackage   = errors.New("has a filter for a package that is not read here")
	errInPackage = errors.New("has a filter for a package with this skill, that is not read here")
	errValue     = errors.New("gives a skill a value that is not read here")
	errNoName    = errors.New("turns off skills, and a front matter that would name one is not read here")
)

// SkillMarks prints what the author and the operator said about showing the
// skills at these paths, for each CLI.
func SkillMarks(w io.Writer, paths []string) error {
	var all []skillFile
	for _, p := range paths {
		abs, err := filepath.Abs(expandHome(p))
		if err != nil {
			return err
		}
		var found []skillFile
		if own, ok := ownSkill(abs); ok {
			found = []skillFile{readSkill(own)}
		} else if info, err := os.Stat(abs); err == nil && info.Mode().IsRegular() && strings.HasSuffix(abs, ".md") {
			found = []skillFile{readSkill(abs)}
		} else {
			found, _ = piSkills(abs)
		}
		if len(found) == 0 {
			return fmt.Errorf("no skill in %s", shown(p))
		}
		all = append(all, found...)
	}

	pi := readPiSettings()
	userFile := filepath.Join(claudeConfigDir(), "settings.json")
	user, userErr := readClaudeSettings(userFile)
	for _, s := range all {
		fmt.Fprintf(w, "%s: %s\n", shown(s.name), shown(s.path))

		switch {
		case s.hidden:
			fmt.Fprintln(w, "  author: hidden by disable-model-invocation in the file")
		case s.problem == cannotRead:
			fmt.Fprintln(w, "  author: not checked, the file cannot be read")
		case s.unread:
			fmt.Fprintln(w, "  author: not checked, the file has a front matter that is not read here")
		case s.unclear:
			fmt.Fprintln(w, "  author: not checked, the file has disable-model-invocation in a form that is not read here")
		default:
			fmt.Fprintln(w, "  author: no mark")
		}

		mark, err := piMark(pi, s)
		switch {
		case mark != "":
			fmt.Fprintf(w, "  pi: %s in %s\n", mark, shown(pi.file))
		case err != nil:
			fmt.Fprintf(w, "  pi: not checked, %s %v\n", shown(pi.file), err)
		default:
			fmt.Fprintf(w, "  pi: no mark in %s\n", shown(pi.file))
		}

		mark, err = "", userErr
		if userErr == nil {
			mark, err = claudeMark(user, s)
		}
		switch {
		case mark != "":
			fmt.Fprintf(w, "  claude: %s in %s\n", mark, shown(userFile))
		case err != nil:
			fmt.Fprintf(w, "  claude: not checked, %s %v\n", shown(userFile), err)
		case user.denies:
			fmt.Fprintf(w, "  claude: not checked, %s has a permission rule that denies skills\n", shown(userFile))
		default:
			fmt.Fprintf(w, "  claude: no mark in %s\n", shown(userFile))
		}
	}
	return nil
}

func piAgentDir() string {
	if dir := os.Getenv("PI_CODING_AGENT_DIR"); dir != "" {
		return expandHome(dir)
	}
	return expandHome("~/.pi/agent")
}

// piSettings holds what the settings of pi say about skills, and nothing else of the file.
type piSettings struct {
	file     string
	entries  []string
	places   []piPlace
	filtered []piPackage // the packages with a filter
	err      error
}

// piPlace is one path by which pi finds a skill, with the folder that an exclusion of it is relative to.
type piPlace struct{ path, base string }

// piPackage is where a filtered package can have skills. With all, nothing says where, and no skill is checked.
type piPackage struct {
	roots []string
	all   bool
}

func readPiSettings() piSettings {
	dir := piAgentDir()
	s := piSettings{file: filepath.Join(dir, "settings.json")}
	var packages []json.RawMessage
	doc, err := jsonObject(s.file)
	if err == nil {
		err = field(doc, "skills", &s.entries)
	}
	if err == nil {
		err = field(doc, "packages", &packages)
	}
	for _, raw := range packages {
		var source string
		if err != nil || json.Unmarshal(raw, &source) == nil {
			continue // a package with no filter excludes nothing
		}
		var object map[string]json.RawMessage
		var autoload *bool
		if json.Unmarshal(raw, &object) != nil {
			err = errNotJSON
			continue
		}
		if err = field(object, "source", &source); err == nil {
			err = field(object, "autoload", &autoload)
		}
		_, list := object["skills"]
		if err == nil && (list || autoload != nil && !*autoload) {
			s.filtered = append(s.filtered, readPackage(dir, strings.TrimSpace(source)))
		}
	}
	if err != nil {
		return piSettings{file: s.file, err: err}
	}

	// In the order of pi: what the list names, then its own folder, then
	// ~/.agents/skills. The first that finds a path keeps it.
	seen := map[string]bool{}
	add := func(base string, files []string) {
		for _, f := range files {
			if !seen[f] {
				seen[f] = true
				s.places = append(s.places, piPlace{f, base})
			}
		}
	}
	for _, e := range s.entries {
		if e == "" || strings.ContainsAny(e[:1], "!+-") || strings.ContainsAny(e, "*?") {
			continue
		}
		if e = expandHome(strings.TrimSpace(e)); !filepath.IsAbs(e) {
			e = filepath.Join(dir, e)
		}
		add(dir, piFinds(filepath.Clean(e), false))
	}
	add(dir, piFinds(filepath.Join(dir, "skills"), false))
	add(expandHome("~/.agents"), piFinds(expandHome("~/.agents/skills"), true))
	return s
}

// packageFolder is where pi keeps a package. For git it is the folder of all of them.
func packageFolder(dir, source string) string {
	if name, ok := strings.CutPrefix(source, "npm:"); ok {
		if i := strings.LastIndex(name, "@"); i > 0 {
			name = name[:i]
		}
		return filepath.Join(dir, "npm", "node_modules", name)
	}
	for _, p := range []string{"git:", "git@", "github:", "http:", "https:", "ssh:"} {
		if strings.HasPrefix(source, p) {
			return filepath.Join(dir, "git")
		}
	}
	if source = expandHome(source); filepath.IsAbs(source) {
		return filepath.Clean(source)
	}
	return filepath.Join(dir, source)
}

// readPackage gives the folders where a package can have skills: its own, and
// those that pi.skills of its package.json lists. With no list pi takes the
// folder skills/.
func readPackage(dir, source string) piPackage {
	folder := packageFolder(dir, source)
	if folder == filepath.Join(dir, "git") {
		return piPackage{all: true}
	}
	if _, err := os.Stat(folder); err != nil {
		return piPackage{all: true}
	}
	p := piPackage{roots: []string{folder}}
	doc, err := jsonObject(filepath.Join(folder, "package.json"))
	var manifest map[string]json.RawMessage
	var listed []string
	if err == nil {
		err = field(doc, "pi", &manifest)
	}
	if err == nil {
		err = field(manifest, "skills", &listed)
	}
	if err != nil {
		return piPackage{all: true}
	}
	if len(listed) == 0 {
		// Walked on its own: a SKILL.md or a lone file at the top of the package
		// would hide what is there.
		p.roots = append(p.roots, filepath.Join(folder, "skills"))
	}
	for _, e := range listed {
		if e == "" || strings.ContainsAny(e[:1], "!+-") || strings.ContainsAny(e, "*?[]{}()") {
			return piPackage{all: true}
		}
		if !filepath.IsAbs(e) {
			e = filepath.Join(folder, e)
		}
		p.roots = append(p.roots, e)
	}
	return p
}

// piFinds gives the files that pi lists below a folder. In ~/.agents/skills a
// lone Markdown file counts below the top, elsewhere at the top.
func piFinds(p string, agents bool) (files []string) {
	if info, err := os.Stat(p); err != nil {
		return nil
	} else if !info.IsDir() {
		return []string{p}
	}
	above := map[string]bool{}
	var walk func(dir string, top bool)
	walk = func(dir string, top bool) {
		real := realPath(dir)
		if above[real] {
			return
		}
		above[real] = true
		defer delete(above, real)
		if own, ok := ownSkill(dir); ok {
			files = append(files, own)
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			// What cannot be listed is not read: the SKILL.md of the folder
			// stands for it, to be read or to be "not checked".
			files = append(files, filepath.Join(dir, "SKILL.md"))
			return
		}
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules" {
				continue
			}
			full := filepath.Join(dir, e.Name())
			// An entry that may not be inspected is not read. Its type in the
			// listing says enough to keep it, to be "not checked".
			kind := e.Type()
			info, err := os.Stat(full)
			if err == nil {
				kind = info.Mode().Type()
			} else if !errors.Is(err, fs.ErrPermission) {
				continue
			}
			link := kind&fs.ModeSymlink != 0 // one that could not be followed
			lone := top != agents && strings.HasSuffix(e.Name(), ".md")
			own := err != nil && e.Name() == "SKILL.md" // ownSkill could not take it
			switch {
			case (lone || own) && (kind.IsRegular() || link):
				files = append(files, full)
			case kind.IsDir() || link:
				walk(full, false)
			}
		}
	}
	walk(p, true)
	return files
}

// plainGlob matches literal characters, * and ?, one path segment at a time, as pi does.
func plainGlob(pattern, name string) bool {
	ps, ns := strings.Split(pattern, "/"), strings.Split(name, "/")
	if len(ps) != len(ns) {
		return false
	}
	for i, p := range ps {
		if strings.HasPrefix(ns[i], ".") && !strings.HasPrefix(p, ".") {
			return false
		}
		if ok, err := path.Match(p, ns[i]); err != nil || !ok {
			return false
		}
	}
	return true
}

// readable says that a path or a pattern has no more than * and ? in it, and no
// segment that pi would resolve.
func readable(p string) bool {
	if strings.Contains(p, "**") || strings.Contains(p, "://") || strings.HasPrefix(p, "file:") ||
		strings.ContainsAny(p, "[]{}()\\") || strings.HasPrefix(p, "!") || strings.HasPrefix(p, "#") {
		return false
	}
	named := false
	for i, seg := range strings.Split(p, "/") {
		if seg == "." || seg == "" && i > 0 || seg == ".." && named {
			return false
		}
		named = named || seg != ".."
	}
	return true
}

// turnsOff applies the exclusions of pi 1.11.0 to one path that it finds:
// !pattern, then +path, then -path.
func (s piSettings) turnsOff(at piPlace) (off bool, err error) {
	rel := func(p string) string {
		if r, err := filepath.Rel(at.base, p); err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}
	exact := []string{rel(at.path), at.path}
	globs := append([]string{filepath.Base(at.path)}, exact...)
	if filepath.Base(at.path) == "SKILL.md" {
		parent := filepath.Dir(at.path)
		exact = append(exact, rel(parent), parent)
		globs = append(globs, rel(parent), parent, filepath.Base(parent))
	}
	plus, minus := false, false
	for _, e := range s.entries {
		if e == "" {
			continue
		}
		switch e[0] {
		case '+', '-':
			p := strings.TrimPrefix(e[1:], "./")
			if slices.Contains(exact, expandHome(p)) {
				plus, minus = plus || e[0] == '+', minus || e[0] == '-'
			} else if !readable(p) {
				err = errPattern
			}
		case '!':
			if !readable(e[1:]) {
				err = errPattern
				continue
			}
			off = off || slices.ContainsFunc(globs, func(n string) bool { return plainGlob(expandHome(e[1:]), n) })
		default:
			if strings.ContainsAny(e, "*?") || strings.HasPrefix(strings.TrimSpace(e), "file:") {
				err = errPattern
			}
		}
	}
	switch {
	case minus:
		return true, nil
	case plus:
		return false, nil
	case off:
		return true, nil
	}
	return false, err
}

// excludesBelow says that an exclusion names a path below the folder of at,
// when that folder is in a listing and could not be inspected: the skills that
// it holds are not known.
func (s piSettings) excludesBelow(at piPlace) bool {
	dir := filepath.Dir(at.path)
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrPermission) {
		return false
	}
	rel, err := filepath.Rel(at.base, dir)
	if err != nil {
		rel = dir
	}
	return slices.ContainsFunc(s.entries, func(e string) bool {
		if e == "" || e[0] != '-' && e[0] != '!' {
			return false
		}
		p := expandHome(strings.TrimPrefix(e[1:], "./"))
		return strings.HasPrefix(p, filepath.ToSlash(rel)+"/") || strings.HasPrefix(p, dir+"/")
	})
}

// piMark says what the settings of pi exclude: the skill on any path by which
// pi finds it, or another copy with its declared name.
func piMark(s piSettings, skill skillFile) (mark string, err error) {
	if s.err != nil {
		return "", s.err
	}
	places := s.places
	if !slices.ContainsFunc(places, func(p piPlace) bool { return p.path == skill.path }) {
		// pi finds it nowhere: each of the two bases is tried alone.
		places = append([]piPlace{{skill.path, piAgentDir()}, {skill.path, expandHome("~/.agents")}}, places...)
	}
	var unread error
	for _, at := range places {
		same, named := realPath(at.path) == realPath(skill.path), true
		if !same {
			other := readSkill(at.path)
			named = !other.unread && !skill.unread
			if named && other.name != skill.name {
				continue
			}
			same = named
		}
		off, err := s.turnsOff(at)
		switch {
		case !same:
			if off || err != nil || s.excludesBelow(at) {
				unread = errNoName
			}
			continue
		case off && at.path == skill.path:
			return "turned off", nil
		case off && mark == "":
			mark = shown(at.path) + " has this name and is turned off"
		}
		if err != nil {
			unread = err
		}
	}
	if mark != "" {
		return mark, nil
	}
	for _, p := range s.filtered {
		if p.all || skill.unread {
			return "", errPackage
		}
		for _, root := range p.roots {
			if strings.HasPrefix(realPath(skill.path), realPath(root)+"/") ||
				slices.ContainsFunc(piFinds(root, false), func(f string) bool { return sameSkill(skill, f) }) {
				return "", errInPackage
			}
		}
	}
	return "", unread
}

// sameSkill: one file through a link, or another file with the same declared
// name. A file whose front matter is not read counts as one that may have it.
func sameSkill(skill skillFile, file string) bool {
	if realPath(skill.path) == realPath(file) {
		return true
	}
	other := readSkill(file)
	return other.unread || other.name == skill.name
}

// claudeMark looks up the names of the skill in skillOverrides, and those of
// each skill and command of the searched folder that is the same one.
func claudeMark(user claudeSettings, skill skillFile) (mark string, err error) {
	hides := func(name string) (string, bool) {
		value, set := user.overrides[name]
		if !set {
			return "", true
		}
		return overrideOf(value)
	}
	for _, n := range uniq(skill.name, skill.folder, skill.other) {
		switch value, known := hides(n); {
		case !known:
			err = errValue
		case value != "":
			return fmt.Sprintf("%q is %s", n, value), nil
		}
	}
	if skill.unread {
		// Its declared name is not known, so any name that is off can be it.
		for n := range user.overrides {
			if value, known := hides(n); !known || value != "" {
				err = errNoName
			}
		}
	}
	base := claudeConfigDir()
	var files []string
	for _, pattern := range []string{"skills/*/SKILL.md", "skills/synced/*/*/SKILL.md", "commands/*.md"} {
		found, _ := filepath.Glob(filepath.Join(base, filepath.FromSlash(pattern)))
		files = append(files, found...)
	}
	// Glob passes over a folder that it cannot list.
	for _, pattern := range []string{"skills/*", "skills/synced/*/*"} {
		folders, _ := filepath.Glob(filepath.Join(base, filepath.FromSlash(pattern)))
		for _, dir := range folders {
			if _, err := os.ReadDir(dir); errors.Is(err, fs.ErrPermission) {
				files = append(files, filepath.Join(dir, "SKILL.md"))
			}
		}
	}
	for _, f := range files {
		other := readSkill(f)
		linked := realPath(skill.path) == realPath(f)
		same := linked || !other.unread && !skill.unread && other.name == skill.name
		if !same && !other.unread && !skill.unread {
			continue
		}
		for _, n := range uniq(other.name, other.folder, other.other) {
			switch value, known := hides(n); {
			case !known:
				err = errValue
			case value != "" && same:
				return fmt.Sprintf("%s is the same skill or has its name, and %q is %s", shown(f), n, value), nil
			case value != "":
				err = errNoName
			}
		}
	}
	return "", err
}
