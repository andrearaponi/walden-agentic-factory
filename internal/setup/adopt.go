package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
)

const adoptLimit = 2 * 1024 * 1024

var (
	adoptOwnDirs = []string{"hooks", "checks", "docs", "skills", "roles", "bin"}
	adoptRecords = map[string]bool{
		"RETRO.md":        true,
		"board/STATUS.md": true,
	}
	adoptNever = map[string]bool{
		"wt":    true,
		"state": true,
	}
	reEnvAssign        = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)=(.*)$`)
	reMadeAs           = regexp.MustCompile("(?m)^Factory folder: `([^`\\n]+)`")
	reTemplatePrefWord = regexp.MustCompile(`\{\{PREFIX\}\}([a-z][a-z0-9_-]*)`)
)

func hasPrivateKey(data []byte) bool {
	const begin = "-----BEGIN "
	const end = "PRIVATE KEY-----"
	idx := 0
	for {
		pos := bytes.Index(data[idx:], []byte(begin))
		if pos < 0 {
			return false
		}
		start := idx + pos + len(begin)
		j := start
		for j < len(data) && ((data[j] >= 'A' && data[j] <= 'Z') || data[j] == ' ') {
			if bytes.HasPrefix(data[j:], []byte(end)) {
				return true
			}
			j++
		}
		idx = start
	}
}

func readAdoptContent(filePath string) (data []byte, isBin bool, tooLarge bool, err error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, false, false, err
	}
	defer f.Close()
	buf, err := io.ReadAll(io.LimitReader(f, adoptLimit+1))
	if err != nil {
		return nil, false, false, err
	}
	if len(buf) > adoptLimit {
		return nil, false, true, errors.New("file exceeds size limit")
	}
	return buf, isBinary(buf), false, nil
}

// exactFile verifies that relSlash names an existing regular non-symlink file
// inside root with every path component matching exact case via os.ReadDir.
func exactFile(root, relSlash string) bool {
	if relSlash == "" || relSlash == "." || relSlash == ".." || strings.HasPrefix(relSlash, "/") {
		return false
	}
	parts := strings.Split(relSlash, "/")
	here := root
	var linfo fs.FileInfo
	for _, part := range parts {
		if part == "" || part == "." || part == ".." {
			return false
		}
		entries, err := os.ReadDir(here)
		if err != nil {
			return false
		}
		found := false
		for _, e := range entries {
			if e.Name() == part {
				found = true
				break
			}
		}
		if !found {
			return false
		}
		here = filepath.Join(here, part)
		var lerr error
		linfo, lerr = os.Lstat(here)
		if lerr != nil || linfo.Mode()&os.ModeSymlink != 0 {
			return false
		}
	}
	return linfo != nil && linfo.Mode().IsRegular()
}

// parseEnvMap parses KEY=VAL lines using POSIX shell-like first-token unquoting.
func parseEnvMap(data []byte) (map[string]string, map[string]bool) {
	values := make(map[string]string)
	present := make(map[string]bool)
	for _, rawLine := range bytes.Split(data, []byte("\n")) {
		line := strings.TrimSuffix(string(rawLine), "\r")
		m := reEnvAssign.FindStringSubmatch(line)
		if len(m) != 3 {
			continue
		}
		key := m[1]
		val := firstShellToken(m[2])
		values[key] = val
		present[key] = true
	}
	return values, present
}

func firstShellToken(s string) string {
	i := 0
	for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
		i++
	}
	if i >= len(s) || s[i] == '#' {
		return ""
	}
	var out strings.Builder
	inSingle := false
	inDouble := false
	for i < len(s) {
		c := s[i]
		switch {
		case inSingle:
			if c == '\'' {
				inSingle = false
			} else {
				out.WriteByte(c)
			}
			i++
		case inDouble:
			if c == '"' {
				inDouble = false
				i++
			} else if c == '\\' && i+1 < len(s) && (s[i+1] == '"' || s[i+1] == '\\' || s[i+1] == '$' || s[i+1] == '`') {
				out.WriteByte(s[i+1])
				i += 2
			} else {
				out.WriteByte(c)
				i++
			}
		default:
			if c == ' ' || c == '\t' || c == '#' {
				return out.String()
			}
			if c == '\'' {
				inSingle = true
				i++
			} else if c == '"' {
				inDouble = true
				i++
			} else if c == '\\' && i+1 < len(s) {
				out.WriteByte(s[i+1])
				i += 2
			} else {
				out.WriteByte(c)
				i++
			}
		}
	}
	if inSingle || inDouble {
		return ""
	}
	return out.String()
}

type adoptRound struct {
	skill      string
	source     string
	templates  string
	name       string
	prefix     string
	prefixFrom string
	folders    []string // sorted longest-first
	home       string
	agentNames []string // prefix+word, sorted longest-first
	skillNames map[string]bool
}

func newAdoptRound(skillDir, sourceDir, homeOverride string) *adoptRound {
	r := &adoptRound{
		skill:      skillDir,
		source:     sourceDir,
		templates:  filepath.Join(skillDir, "assets", "factory"),
		skillNames: SkillScriptNames(skillDir),
	}

	envValues := map[string]string{}
	envPresent := map[string]bool{}
	if exactFile(sourceDir, "factory.env") {
		if data, isBin, tooLarge, err := readAdoptContent(filepath.Join(sourceDir, "factory.env")); err == nil && !isBin && !tooLarge {
			envValues, envPresent = parseEnvMap(data)
		}
	}
	r.name = envValues["ROUND"]

	type teamRow struct{ name, role string }
	var rows []teamRow
	if exactFile(sourceDir, "team.tsv") {
		if data, isBin, tooLarge, err := readAdoptContent(filepath.Join(sourceDir, "team.tsv")); err == nil && !isBin && !tooLarge {
			for _, rawLine := range bytes.Split(data, []byte("\n")) {
				line := strings.TrimSuffix(string(rawLine), "\r")
				row := line
				if strings.HasPrefix(row, "#off ") {
					row = row[5:]
				}
				if strings.TrimSpace(row) == "" || strings.HasPrefix(row, "#") {
					continue
				}
				cells := strings.Split(row, "\t")
				if len(cells) >= 2 {
					rows = append(rows, teamRow{
						name: strings.TrimSpace(cells[0]),
						role: strings.TrimSpace(cells[1]),
					})
				}
			}
		}
	}

	if envPresent["AGENT_PREFIX"] {
		r.prefix = envValues["AGENT_PREFIX"]
		r.prefixFrom = "factory.env"
	} else {
		counts := map[string]int{}
		var unique []string
		for _, row := range rows {
			if row.role != "" && strings.HasSuffix(row.name, row.role) {
				g := row.name[:len(row.name)-len(row.role)]
				if counts[g] == 0 {
					unique = append(unique, g)
				}
				counts[g]++
			}
		}
		if len(unique) > 0 {
			sort.Strings(unique)
			best := unique[0]
			for _, g := range unique[1:] {
				if counts[g] > counts[best] {
					best = g
				}
			}
			r.prefix = best
			r.prefixFrom = "the team"
		}
	}

	folderSet := map[string]bool{sourceDir: true}
	if realSrc, err := filepath.EvalSymlinks(sourceDir); err == nil && realSrc != "" {
		folderSet[realSrc] = true
	}
	if exactFile(sourceDir, "PLAN.md") {
		if planData, isBin, tooLarge, err := readAdoptContent(filepath.Join(sourceDir, "PLAN.md")); err == nil && !isBin && !tooLarge {
			if m := reMadeAs.FindSubmatch(planData); len(m) == 2 {
				p := string(m[1])
				if filepath.IsAbs(p) {
					trimmed := strings.TrimRight(p, "/")
					if trimmed != "" {
						folderSet[trimmed] = true
					}
				}
			}
		}
	}
	for f := range folderSet {
		r.folders = append(r.folders, f)
	}
	sort.Slice(r.folders, func(i, j int) bool {
		if len(r.folders[i]) != len(r.folders[j]) {
			return len(r.folders[i]) > len(r.folders[j])
		}
		return r.folders[i] < r.folders[j]
	})

	home := homeOverride
	if home == "" {
		home = os.Getenv("HOME")
	}
	r.home = strings.TrimRight(home, "/")

	wordSet := map[string]bool{"assistant": true}
	_ = filepath.WalkDir(r.templates, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if data, isBin, tooLarge, err := readAdoptContent(p); err == nil && !isBin && !tooLarge {
			for _, m := range reTemplatePrefWord.FindAllSubmatch(data, -1) {
				if len(m) == 2 && len(m[1]) > 0 {
					wordSet[string(m[1])] = true
				}
			}
		}
		return nil
	})
	for _, row := range rows {
		if r.prefix != "" && strings.HasPrefix(row.name, r.prefix) {
			suffix := row.name[len(r.prefix):]
			if suffix != "" {
				wordSet[suffix] = true
			}
		}
	}
	if r.prefix != "" {
		for w := range wordSet {
			if w != "" {
				r.agentNames = append(r.agentNames, r.prefix+w)
			}
		}
		sort.Slice(r.agentNames, func(i, j int) bool {
			if len(r.agentNames[i]) != len(r.agentNames[j]) {
				return len(r.agentNames[i]) > len(r.agentNames[j])
			}
			return r.agentNames[i] < r.agentNames[j]
		})
	}
	return r
}

func (r *adoptRound) template(relSlash string) ([]byte, bool) {
	p := filepath.Join(r.templates, filepath.FromSlash(relSlash))
	if !isRegularFile(p) {
		return nil, false
	}
	data, isBin, tooLarge, err := readAdoptContent(p)
	if err != nil || isBin || tooLarge {
		return nil, false
	}
	return data, true
}

func isWordByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '-'
}

func replaceFolderBytes(line []byte, folders []string) []byte {
	cur := line
	for _, folder := range folders {
		fb := []byte(folder)
		if len(fb) == 0 || !bytes.Contains(cur, fb) {
			continue
		}
		var out bytes.Buffer
		i := 0
		for i < len(cur) {
			pos := bytes.Index(cur[i:], fb)
			if pos < 0 {
				out.Write(cur[i:])
				break
			}
			start := i + pos
			end := start + len(fb)
			out.Write(cur[i:start])
			blocked := false
			if end < len(cur) {
				if isWordByte(cur[end]) {
					blocked = true
				} else if cur[end] == '.' && end+1 < len(cur) && isWordByte(cur[end+1]) {
					blocked = true
				}
			}
			if blocked {
				out.Write(fb)
			} else {
				out.WriteString("{{FACTORY}}")
			}
			i = end
		}
		cur = out.Bytes()
	}
	return cur
}

func replaceAgentsBytes(line []byte, prefix string, agentNames []string) []byte {
	if prefix == "" || len(agentNames) == 0 {
		return line
	}
	var out bytes.Buffer
	for i := 0; i < len(line); {
		if i > 0 && isWordByte(line[i-1]) {
			out.WriteByte(line[i])
			i++
			continue
		}
		matched := false
		for _, name := range agentNames {
			nb := []byte(name)
			if !bytes.HasPrefix(line[i:], nb) {
				continue
			}
			end := i + len(nb)
			if end < len(line) && isWordByte(line[end]) {
				continue
			}
			out.WriteString("{{PREFIX}}")
			out.WriteString(name[len(prefix):])
			i = end
			matched = true
			break
		}
		if !matched {
			out.WriteByte(line[i])
			i++
		}
	}
	return out.Bytes()
}

func (r *adoptRound) unfilled(data, tpl []byte, markdown bool) ([]byte, int) {
	known := make(map[string][]byte)
	if len(tpl) > 0 {
		for _, raw := range bytes.Split(tpl, []byte("\n")) {
			if bytes.Contains(raw, []byte("{{")) {
				for _, folder := range r.folders {
					exp := bytes.ReplaceAll(raw, []byte("{{FACTORY}}"), []byte(folder))
					exp = bytes.ReplaceAll(exp, []byte("{{NAME}}"), []byte(r.name))
					exp = bytes.ReplaceAll(exp, []byte("{{PREFIX}}"), []byte(r.prefix))
					known[string(exp)] = raw
				}
			}
		}
	}
	lines := bytes.Split(data, []byte("\n"))
	out := make([][]byte, 0, len(lines))
	homes := 0
	homeBytes := []byte(r.home)
	for _, line := range lines {
		if orig, ok := known[string(line)]; ok {
			out = append(out, orig)
			continue
		}
		cur := replaceFolderBytes(line, r.folders)
		cur = replaceAgentsBytes(cur, r.prefix, r.agentNames)
		if len(homeBytes) > 0 && bytes.Contains(cur, homeBytes) {
			homes += bytes.Count(cur, homeBytes)
			if markdown {
				cur = bytes.ReplaceAll(cur, homeBytes, []byte("~"))
			}
		}
		out = append(out, cur)
	}
	return bytes.Join(out, []byte("\n")), homes
}

type mdSection struct {
	heading string // empty if preamble
	body    []byte
}

func splitMarkdownSections(data []byte) []mdSection {
	var parts []mdSection
	start := 0
	for i := 0; i < len(data); i++ {
		if i > 0 && data[i-1] == '\n' && bytes.HasPrefix(data[i:], []byte("## ")) {
			parts = append(parts, makeMDSection(data[start:i]))
			start = i
		}
	}
	parts = append(parts, makeMDSection(data[start:]))
	return parts
}

func makeMDSection(chunk []byte) mdSection {
	if bytes.HasPrefix(chunk, []byte("## ")) {
		nl := bytes.IndexByte(chunk, '\n')
		if nl >= 0 {
			heading := strings.TrimSpace(string(chunk[3:nl]))
			return mdSection{heading: heading, body: chunk}
		}
	}
	return mdSection{heading: "", body: chunk}
}

func planOfProduct(r *adoptRound, data []byte) ([]byte, int, []string) {
	tpl, _ := r.template("PLAN.md")
	out, homes := r.unfilled(data, tpl, true)
	fresh := make(map[string][]byte)
	for _, s := range splitMarkdownSections(tpl) {
		fresh[s.heading] = s.body
	}
	secs := splitMarkdownSections(out)
	var rebuilt [][]byte
	var extra []string
	for _, s := range secs {
		if (s.heading == "Goal" || s.heading == "Queue") && fresh[s.heading] != nil {
			rebuilt = append(rebuilt, fresh[s.heading])
		} else {
			rebuilt = append(rebuilt, s.body)
		}
		if s.heading != "" {
			if _, ok := fresh[s.heading]; !ok {
				extra = append(extra, s.heading)
			}
		}
	}
	if len(tpl) > 0 && len(rebuilt) > 0 && bytes.HasPrefix(rebuilt[0], []byte("# ")) {
		tplFirst := tpl
		if nl := bytes.IndexByte(tpl, '\n'); nl >= 0 {
			tplFirst = tpl[:nl]
		}
		if nl := bytes.IndexByte(rebuilt[0], '\n'); nl >= 0 {
			var buf bytes.Buffer
			buf.Write(tplFirst)
			buf.Write(rebuilt[0][nl:])
			rebuilt[0] = buf.Bytes()
		} else {
			rebuilt[0] = tplFirst
		}
	}
	return bytes.Join(rebuilt, nil), homes, extra
}

func envOfProduct(r *adoptRound, data []byte) ([]byte, int) {
	tpl, _ := r.template("factory.env")
	tplLines := bytes.Split(tpl, []byte("\n"))
	findTplLine := func(prefix []byte) ([]byte, bool) {
		for _, tl := range tplLines {
			if bytes.HasPrefix(tl, prefix) {
				return tl, true
			}
		}
		return nil, false
	}
	lines := bytes.Split(data, []byte("\n"))
	for i, line := range lines {
		for _, key := range [][]byte{[]byte("ROUND="), []byte("TAB_LABEL="), []byte("AGENT_PREFIX=")} {
			if bytes.HasPrefix(line, key) {
				if raw, ok := findTplLine(key); ok {
					lines[i] = raw
				} else if string(key) == "TAB_LABEL=" {
					// Core templates have no label. Still strip the round's
					// custom value when adopting an older product.
					lines[i] = []byte(`TAB_LABEL="{{NAME}}"`)
				}
				break
			}
		}
	}
	return r.unfilled(bytes.Join(lines, []byte("\n")), tpl, false)
}

func teamOfProduct(r *adoptRound, data []byte) ([]byte, int) {
	tpl, _ := r.template("team.tsv")
	out, homes := r.unfilled(data, tpl, false)
	lines := bytes.Split(out, []byte("\n"))
	for i, line := range lines {
		var off []byte
		row := line
		if bytes.HasPrefix(row, []byte("#off ")) {
			off = []byte("#off ")
			row = row[5:]
		}
		if len(bytes.TrimSpace(row)) > 0 && !bytes.HasPrefix(row, []byte("#")) && bytes.Contains(row, []byte("\t")) && !bytes.HasPrefix(row, []byte("{{PREFIX}}")) {
			if r.prefix == "" {
				var buf bytes.Buffer
				buf.Write(off)
				buf.WriteString("{{PREFIX}}")
				buf.Write(row)
				lines[i] = buf.Bytes()
			}
		}
	}
	return bytes.Join(lines, []byte("\n")), homes
}

type adoptedFile struct {
	data   []byte
	canRun bool
}

type adoptionPlan struct {
	round         *adoptRound
	product       string
	update        bool
	beforeWrite   func(string) error
	files         map[string]adoptedFile
	updated       map[string]bool
	homes         map[string]int
	rewritten     map[string]bool
	extraSections []string
}

func newAdoptionPlan(r *adoptRound, product string, update bool, beforeWrite func(string) error) *adoptionPlan {
	return &adoptionPlan{
		round:       r,
		product:     product,
		update:      update,
		beforeWrite: beforeWrite,
		files:       make(map[string]adoptedFile),
		updated:     make(map[string]bool),
		homes:       make(map[string]int),
		rewritten:   make(map[string]bool),
	}
}

func normalizeTakePath(raw string) (string, bool) {
	if raw == "" || filepath.IsAbs(raw) || strings.HasPrefix(raw, "/") {
		return raw, false
	}
	slashRaw := filepath.ToSlash(raw)
	for _, part := range strings.Split(slashRaw, "/") {
		if part == ".." {
			return raw, false
		}
	}
	cleaned := path.Clean(slashRaw)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return raw, false
	}
	return cleaned, true
}

func (a *adoptionPlan) refusal(relSlash string, rawValid bool, seenExplicit map[string]bool) string {
	if !rawValid || !exactFile(a.round.source, relSlash) {
		return "it is not a file of the folder of the round, by the name that the folder has for it and through no link"
	}
	first, _, _ := strings.Cut(relSlash, "/")
	if adoptNever[first] {
		return "wt/ has the repositories of the round, and state/ what its scripts remember: neither is of the product"
	}
	if adoptRecords[relSlash] {
		return "it is the record of one round: bin/factory close keeps it in rounds/ of the product"
	}
	if isSkillScriptIn(relSlash, a.round.skillNames) {
		return "it is a script of the skill, which a product does not replace"
	}
	if _, exists := a.files[relSlash]; exists || (seenExplicit != nil && seenExplicit[relSlash]) {
		return fmt.Sprintf("the product already has factory/%s: bring the change there by hand", relSlash)
	}
	target := filepath.Join(a.product, "factory", filepath.FromSlash(relSlash))
	if linfo, err := os.Lstat(target); err == nil {
		if linfo.Mode()&os.ModeSymlink != 0 {
			return fmt.Sprintf("factory/%s is a link: the files of a product are files", relSlash)
		}
		if linfo.IsDir() {
			return fmt.Sprintf("factory/%s is a folder", relSlash)
		}
		if !a.update {
			return fmt.Sprintf("the product already has factory/%s: bring the change there by hand, or pass --update", relSlash)
		}
	}
	if !isSameOrInside(resolveRealOrAncestor(target), resolveRealOrAncestor(a.product)) {
		return fmt.Sprintf("a link in the product leads out of it, where factory/%s would be written", relSlash)
	}
	srcPath := filepath.Join(a.round.source, filepath.FromSlash(relSlash))
	data, _, tooLarge, err := readAdoptContent(srcPath)
	if err != nil {
		if tooLarge {
			return fmt.Sprintf("it is larger than %d MB", adoptLimit/(1024*1024))
		}
		return "it cannot be read"
	}
	if hasPrivateKey(data) {
		return "it holds a private key, which never goes in the factory of a product"
	}
	return ""
}

func (a *adoptionPlan) take(relSlash string) bool {
	srcPath := filepath.Join(a.round.source, filepath.FromSlash(relSlash))
	data, isBin, tooLarge, err := readAdoptContent(srcPath)
	if err != nil || tooLarge {
		return false
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return false
	}
	canRun := info.Mode()&0o111 != 0
	if isBin {
		if a.update && isRegularFile(filepath.Join(a.product, "factory", filepath.FromSlash(relSlash))) {
			a.updated[relSlash] = true
		}
		a.files[relSlash] = adoptedFile{data: data, canRun: canRun}
		return true
	}

	tpl, hasTpl := a.round.template(relSlash)
	var out []byte
	var homes int
	switch relSlash {
	case "PLAN.md":
		out, homes, a.extraSections = planOfProduct(a.round, data)
		a.rewritten[relSlash] = true
	case "factory.env":
		out, homes = envOfProduct(a.round, data)
	case "team.tsv":
		out, homes = teamOfProduct(a.round, data)
	default:
		markdown := strings.HasSuffix(relSlash, ".md")
		out, homes = a.round.unfilled(data, tpl, markdown)
		if markdown {
			a.rewritten[relSlash] = true
		}
	}
	if hasTpl && bytes.Equal(out, tpl) && relSlash != "PLAN.md" && relSlash != "team.tsv" {
		return false
	}
	if a.update && isRegularFile(filepath.Join(a.product, "factory", filepath.FromSlash(relSlash))) {
		a.updated[relSlash] = true
	}
	a.files[relSlash] = adoptedFile{data: out, canRun: canRun}
	if homes > 0 {
		a.homes[relSlash] = homes
	}
	return true
}

type replacedBackup struct {
	path string
	data []byte
	mode fs.FileMode
}

func (a *adoptionPlan) write() error {
	if len(a.files) == 0 {
		return nil
	}
	var written []string
	var replaced []replacedBackup
	var madeDirs []string

	putTx := func(dst string, data []byte, canRun, allowReplace bool) error {
		if a.beforeWrite != nil {
			if err := a.beforeWrite(dst); err != nil {
				return err
			}
		}
		folder := filepath.Dir(dst)
		cur := folder
		for {
			if info, err := os.Stat(cur); err == nil && info.IsDir() {
				break
			}
			madeDirs = append(madeDirs, cur)
			parent := filepath.Dir(cur)
			if parent == cur {
				break
			}
			cur = parent
		}
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if canRun {
			mode = 0o755
		}
		if allowReplace {
			if linfo, err := os.Lstat(dst); err == nil {
				if linfo.Mode()&os.ModeSymlink != 0 || linfo.IsDir() {
					return fmt.Errorf("%s cannot be replaced", dst)
				}
				oldData, err := os.ReadFile(dst)
				if err != nil {
					return err
				}
				oldMode := linfo.Mode().Perm()
				tmp := filepath.Join(folder, fmt.Sprintf(".adopt.%d.%d.tmp", os.Getpid(), len(replaced)))
				f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
				if err != nil {
					return err
				}
				if _, werr := f.Write(data); werr != nil {
					_ = f.Close()
					_ = os.Remove(tmp)
					return werr
				}
				if cerr := f.Chmod(mode); cerr != nil {
					_ = f.Close()
					_ = os.Remove(tmp)
					return cerr
				}
				if cerr := f.Close(); cerr != nil {
					_ = os.Remove(tmp)
					return cerr
				}
				if rerr := os.Rename(tmp, dst); rerr != nil {
					_ = os.Remove(tmp)
					return rerr
				}
				replaced = append(replaced, replacedBackup{path: dst, data: oldData, mode: oldMode})
				return nil
			}
		}
		f, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, mode)
		if err != nil {
			return err
		}
		written = append(written, dst)
		if _, werr := f.Write(data); werr != nil {
			_ = f.Close()
			return werr
		}
		if cerr := f.Chmod(mode); cerr != nil {
			_ = f.Close()
			return cerr
		}
		return f.Close()
	}

	rollback := func(origErr error) error {
		for i := len(written) - 1; i >= 0; i-- {
			_ = os.Remove(written[i])
		}
		for i := len(replaced) - 1; i >= 0; i-- {
			b := replaced[i]
			_ = os.WriteFile(b.path, b.data, b.mode)
			_ = os.Chmod(b.path, b.mode)
		}
		seenDir := map[string]bool{}
		var uniqueDirs []string
		for _, d := range madeDirs {
			if !seenDir[d] {
				seenDir[d] = true
				uniqueDirs = append(uniqueDirs, d)
			}
		}
		sort.Slice(uniqueDirs, func(i, j int) bool {
			if len(uniqueDirs[i]) != len(uniqueDirs[j]) {
				return len(uniqueDirs[i]) > len(uniqueDirs[j])
			}
			return uniqueDirs[i] > uniqueDirs[j]
		})
		for _, d := range uniqueDirs {
			_ = os.Remove(d)
		}
		return fmt.Errorf("the product could not be written (%v): what was written was taken back", origErr)
	}

	rels := make([]string, 0, len(a.files))
	for rel := range a.files {
		rels = append(rels, rel)
	}
	sort.Strings(rels)

	type skelEntry struct {
		rel  string
		data []byte
	}
	var skelEntries []skelEntry

	for _, rel := range rels {
		af := a.files[rel]
		dst := filepath.Join(a.product, "factory", filepath.FromSlash(rel))
		if err := putTx(dst, af.data, af.canRun, a.update); err != nil {
			return rollback(err)
		}
		tplPath := filepath.Join(a.round.templates, filepath.FromSlash(rel))
		if isRegularFile(tplPath) {
			tplBytes, _, tooLarge, err := readAdoptContent(tplPath)
			if err != nil || tooLarge {
				return rollback(fmt.Errorf("the template of %s cannot be read", rel))
			}
			basePath := filepath.Join(a.product, ".skeleton", filepath.FromSlash(rel))
			if err := putTx(basePath, tplBytes, false, true); err != nil {
				return rollback(err)
			}
			skelEntries = append(skelEntries, skelEntry{rel: rel, data: tplBytes})
		}
	}

	if len(skelEntries) > 0 {
		sp := seenPath(a.product)
		existing, err := os.ReadFile(sp)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return rollback(err)
		}
		present := map[string]bool{}
		for _, line := range strings.Split(string(existing), "\n") {
			present[strings.TrimSuffix(line, "\r")] = true
		}
		var buf bytes.Buffer
		buf.Write(existing)
		changed := false
		for _, se := range skelEntries {
			rec := seenRecord(se.rel, se.data)
			if !present[rec] {
				if buf.Len() > 0 && buf.Bytes()[buf.Len()-1] != '\n' {
					buf.WriteByte('\n')
				}
				buf.WriteString(rec)
				buf.WriteByte('\n')
				present[rec] = true
				changed = true
			}
		}
		if changed || errors.Is(err, os.ErrNotExist) {
			if err := putTx(sp, buf.Bytes(), false, true); err != nil {
				return rollback(err)
			}
		}
	}
	return nil
}

func listedFiles(files []string) string {
	if len(files) <= 8 {
		return strings.Join(files, ", ")
	}
	var alone []string
	folders := map[string][]string{}
	for _, rel := range files {
		if !strings.Contains(rel, "/") {
			alone = append(alone, rel)
			continue
		}
		parts := strings.Split(rel, "/")
		key := parts[0]
		if len(parts) > 2 {
			key = parts[0] + "/" + parts[1]
		}
		folders[key] = append(folders[key], rel)
	}
	out := append([]string{}, alone...)
	keys := make([]string, 0, len(folders))
	for k := range folders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		inside := folders[k]
		if len(inside) == 1 {
			out = append(out, inside[0])
		} else {
			out = append(out, fmt.Sprintf("%s/ (%d files)", k, len(inside)))
		}
	}
	return strings.Join(out, ", ")
}

func discoverOwnFiles(r *adoptRound) (files []string, links []string) {
	for _, folder := range adoptOwnDirs {
		top := filepath.Join(r.source, folder)
		linfo, err := os.Lstat(top)
		if err != nil {
			continue
		}
		if linfo.Mode()&os.ModeSymlink != 0 {
			links = append(links, folder+"/")
			continue
		}
		if !linfo.IsDir() {
			continue
		}
		var walk func(cur string)
		walk = func(cur string) {
			entries, err := os.ReadDir(cur)
			if err != nil {
				return
			}
			var subdirs []string
			for _, e := range entries {
				name := e.Name()
				full := filepath.Join(cur, name)
				rel, err := filepath.Rel(r.source, full)
				if err != nil {
					continue
				}
				relSlash := filepath.ToSlash(rel)
				ei, lerr := os.Lstat(full)
				if lerr != nil {
					continue
				}
				if ei.Mode()&os.ModeSymlink != 0 {
					// If target is a dir or just check suffix matching factory-adopt.py:
					if ti, serr := os.Stat(full); serr == nil && ti.IsDir() {
						links = append(links, relSlash+"/")
					} else {
						links = append(links, relSlash)
					}
					continue
				}
				if ei.IsDir() {
					if name == "__pycache__" || strings.HasPrefix(name, ".") {
						continue
					}
					subdirs = append(subdirs, full)
					continue
				}
				if strings.HasPrefix(name, ".") {
					continue
				}
				if !ei.Mode().IsRegular() {
					continue
				}
				if isRegularFile(filepath.Join(r.templates, rel)) || isSkillScriptIn(relSlash, r.skillNames) {
					continue
				}
				if folder == "bin" && path.Dir(relSlash) != "bin" {
					continue
				}
				files = append(files, relSlash)
			}
			for _, sub := range subdirs {
				walk(sub)
			}
		}
		walk(top)
	}
	return files, links
}

var (
	reNamedFactory = regexp.MustCompile(`\{\{FACTORY\}\}/([A-Za-z0-9._/-]+)`)
	reNamedRel     = regexp.MustCompile(`(?:^|[^A-Za-z0-9._/{}~-])((?:board|docs|hooks|checks|skills|roles|tools|tmp|bin)/[A-Za-z0-9._/-]+)`)
	reNamedHome    = regexp.MustCompile(`(?:^|[^A-Za-z0-9._/{}-])(~/[A-Za-z0-9._/-]+)`)
)

func namedByPlan(r *adoptRound, plan []byte) (inside []string, outside []string) {
	seenIn := map[string]bool{}
	addIn := func(raw string) {
		trimmed := strings.TrimRight(raw, ".,:;")
		rel := path.Clean(trimmed)
		if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.HasPrefix(rel, "/") {
			return
		}
		if !seenIn[rel] && exactFile(r.source, rel) {
			seenIn[rel] = true
			inside = append(inside, rel)
		}
	}
	for _, m := range reNamedFactory.FindAllSubmatch(plan, -1) {
		addIn(string(m[1]))
	}
	for _, m := range reNamedRel.FindAllSubmatch(plan, -1) {
		addIn(string(m[1]))
	}
	seenOut := map[string]bool{}
	if r.home != "" {
		for _, m := range reNamedHome.FindAllSubmatch(plan, -1) {
			trimmed := strings.TrimRight(string(m[1]), ".,:;")
			if seenOut[trimmed] {
				continue
			}
			expanded := filepath.Join(r.home, filepath.FromSlash(trimmed[2:]))
			if isRegularFile(expanded) {
				seenOut[trimmed] = true
				outside = append(outside, trimmed)
			}
		}
	}
	return inside, outside
}

type diffStat struct {
	rel     string
	added   int
	removed int
}

func differingTemplates(r *adoptRound, skip map[string]bool) []diffStat {
	var out []diffStat
	_ = filepath.WalkDir(r.templates, func(tplPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(r.templates, tplPath)
		if err != nil {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		if skip[relSlash] || adoptRecords[relSlash] {
			return nil
		}
		minePath := filepath.Join(r.source, rel)
		if !exactFile(r.source, relSlash) {
			return nil
		}
		tplData, ok := r.template(relSlash)
		if !ok {
			return nil
		}
		mineData, isBin, tooLarge, err := readAdoptContent(minePath)
		if err != nil || isBin || tooLarge {
			return nil
		}
		restored, _ := r.unfilled(mineData, tplData, strings.HasSuffix(relSlash, ".md"))
		if bytes.Equal(restored, tplData) {
			return nil
		}
		added, removed := lineDiffCounts(tplData, restored)
		out = append(out, diffStat{rel: relSlash, added: added, removed: removed})
		return nil
	})
	return out
}

// lineDiffCounts computes added and removed line counts via exact LCS length.
func lineDiffCounts(oldData, newData []byte) (added, removed int) {
	oldLines := bytes.Split(oldData, []byte("\n"))
	newLines := bytes.Split(newData, []byte("\n"))
	// Trim common prefix and suffix to keep DP tiny on large files.
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && bytes.Equal(oldLines[prefix], newLines[prefix]) {
		prefix++
	}
	oldEnd := len(oldLines)
	newEnd := len(newLines)
	for oldEnd > prefix && newEnd > prefix && bytes.Equal(oldLines[oldEnd-1], newLines[newEnd-1]) {
		oldEnd--
		newEnd--
	}
	a := oldLines[prefix:oldEnd]
	b := newLines[prefix:newEnd]
	m, n := len(a), len(b)
	if m == 0 {
		return n, 0
	}
	if n == 0 {
		return 0, m
	}
	prev := make([]int, n+1)
	curr := make([]int, n+1)
	for i := 1; i <= m; i++ {
		for j := 1; j <= n; j++ {
			if bytes.Equal(a[i-1], b[j-1]) {
				curr[j] = prev[j-1] + 1
			} else if prev[j] >= curr[j-1] {
				curr[j] = prev[j]
			} else {
				curr[j] = curr[j-1]
			}
		}
		prev, curr = curr, prev
		for j := range curr {
			curr[j] = 0
		}
	}
	lcs := prev[n]
	return n - lcs, m - lcs
}

func changedSkillScripts(r *adoptRound) []string {
	binDir := filepath.Join(r.source, "bin")
	if binfo, err := os.Lstat(binDir); err != nil || binfo.Mode()&os.ModeSymlink != 0 || !binfo.IsDir() {
		return nil
	}
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if name == "factory" || strings.HasPrefix(name, "factory-") {
			continue
		}
		if !exactFile(r.source, "bin/"+name) {
			continue
		}
		mine := filepath.Join(binDir, name)
		theirs := filepath.Join(r.skill, "scripts", name)
		if !isRegularFile(theirs) {
			continue
		}
		mineBytes, _, mineLarge, mineErr := readAdoptContent(mine)
		theirBytes, _, theirLarge, theirErr := readAdoptContent(theirs)
		if mineErr != nil || mineLarge || theirErr != nil || theirLarge {
			continue
		}
		if !bytes.Equal(mineBytes, theirBytes) {
			out = append(out, "bin/"+name)
		}
	}
	return out
}

func countLinesNamingToken(data []byte, token string) int {
	if token == "" {
		return 0
	}
	tb := []byte(token)
	count := 0
	for _, line := range bytes.Split(data, []byte("\n")) {
		idx := 0
		for idx < len(line) {
			pos := bytes.Index(line[idx:], tb)
			if pos < 0 {
				break
			}
			start := idx + pos
			end := start + len(tb)
			leftOK := start == 0 || !isWordByte(line[start-1])
			rightOK := end == len(line) || !isWordByte(line[end])
			if leftOK && rightOK {
				count++
				break
			}
			idx = start + 1
		}
	}
	return count
}

func runAdopt(opts Options, skillDir, absFrom, absProduct string, isNew bool) (string, error) {
	for _, core := range []string{"PLAN.md", "team.tsv"} {
		if !exactFile(absFrom, core) {
			return "", fmt.Errorf("%s is not the factory folder of a round: it has no %s", absFrom, core)
		}
		_, isBin, tooLarge, err := readAdoptContent(filepath.Join(absFrom, core))
		if err != nil || isBin || tooLarge {
			return "", fmt.Errorf("%s of %s is not a text that can be read: nothing was taken", core, absFrom)
		}
	}

	r := newAdoptRound(skillDir, absFrom, opts.Home)
	plan := newAdoptionPlan(r, absProduct, opts.TakeUpdate, opts.BeforeWrite)

	// Pre-validate all explicit --take paths before anything is written.
	type takeReq struct {
		rel   string
		valid bool
	}
	wanted := make([]takeReq, 0, len(opts.Take))
	seenExplicit := make(map[string]bool)
	var refused []string
	for _, raw := range opts.Take {
		rel, ok := normalizeTakePath(raw)
		if why := plan.refusal(rel, ok, seenExplicit); why != "" {
			refused = append(refused, fmt.Sprintf("%s is not taken: %s", rel, why))
		} else {
			seenExplicit[rel] = true
			wanted = append(wanted, takeReq{rel: rel, valid: ok})
		}
	}
	if len(refused) > 0 {
		return "", errors.New(strings.Join(refused, "; "))
	}

	var report []string
	var asked, byItself, named, left, links []string
	wantedSet := map[string]bool{}
	for _, w := range wanted {
		wantedSet[w.rel] = true
	}

	if isNew {
		for _, rel := range []string{"PLAN.md", "team.tsv", "factory.env"} {
			if exactFile(absFrom, rel) && plan.take(rel) {
				byItself = append(byItself, rel)
			}
		}
		var own []string
		own, links = discoverOwnFiles(r)
		for _, rel := range own {
			if wantedSet[rel] {
				continue
			}
			if why := plan.refusal(rel, true, nil); why != "" {
				shortWhy := strings.SplitN(strings.SplitN(why, ":", 2)[0], ",", 2)[0]
				left = append(left, fmt.Sprintf("%s (%s)", rel, shortWhy))
			} else if plan.take(rel) {
				byItself = append(byItself, rel)
			}
		}
	}

	for _, w := range wanted {
		if plan.take(w.rel) {
			asked = append(asked, w.rel)
		} else {
			report = append(report, fmt.Sprintf("  %s is as the template of the skill has it: there is nothing to take", w.rel))
		}
	}

	var outside []string
	if isNew {
		if planFile, ok := plan.files["PLAN.md"]; ok {
			var inside []string
			inside, outside = namedByPlan(r, planFile.data)
			for _, rel := range inside {
				if _, taken := plan.files[rel]; taken {
					continue
				}
				if isSkillScriptIn(rel, r.skillNames) || isRegularFile(filepath.Join(r.templates, filepath.FromSlash(rel))) {
					continue
				}
				named = append(named, rel)
			}
		}
	}

	if err := plan.write(); err != nil {
		return "", err
	}

	if len(byItself) > 0 {
		report = append([]string{"  taken into factory/: " + listedFiles(byItself)}, report...)
	}
	var addedAsked, changedAsked []string
	for _, rel := range asked {
		if plan.updated[rel] {
			changedAsked = append(changedAsked, rel)
		} else {
			addedAsked = append(addedAsked, rel)
		}
	}
	if len(addedAsked) > 0 {
		report = append(report, "  taken into factory/, as asked: "+strings.Join(addedAsked, ", "))
	}
	if len(changedAsked) > 0 {
		report = append(report, "  updated in factory/, as asked: "+strings.Join(changedAsked, ", "))
	}
	if len(named) > 0 {
		report = append(report, "  the plan names these files of the round, and they were not taken: "+listedFiles(named))
		report = append(report, "    a document that lasts is taken with --take; what was of one round, or is of one machine, stays there")
	}
	if len(left) > 0 {
		report = append(report, "  not taken: "+strings.Join(left, "; "))
	}
	if len(links) > 0 {
		report = append(report, "  not read, because a link leads there: "+listedFiles(links))
	}
	if planFile, ok := plan.files["PLAN.md"]; ok {
		report = append(report, "  factory/PLAN.md has the goal and the queue of the template again: each round fills its own. A rule that")
		report = append(report, fmt.Sprintf("    the round wrote under those two headings is not taken: it is in %s/PLAN.md", absFrom))
		if still := countLinesNamingToken(planFile.data, r.name); still > 0 {
			report = append(report, fmt.Sprintf("  %d line(s) of the plan still name the round, %q: they were written for it", still, r.name))
		}
		if len(plan.extraSections) > 0 {
			report = append(report, "  sections of the plan that the template does not have: "+strings.Join(plan.extraSections, "; "))
			report = append(report, "    keep what lasts from round to round, and take out what was of one round")
		}
	}
	if isNew && r.prefixFrom != "factory.env" {
		if r.prefixFrom != "" {
			report = append(report, fmt.Sprintf("  factory.env of the round does not say the prefix of its agents: the team says that it is %q", r.prefix))
		} else {
			report = append(report, "  factory.env of the round does not say the prefix of its agents: their names were left as the round had them, with the placeholder of the prefix before each in the team")
		}
	}
	if len(plan.homes) > 0 {
		homeKeys := make([]string, 0, len(plan.homes))
		for k := range plan.homes {
			homeKeys = append(homeKeys, k)
		}
		sort.Strings(homeKeys)
		parts := make([]string, 0, len(homeKeys))
		for _, rel := range homeKeys {
			suffix := ""
			if plan.rewritten[rel] {
				suffix = ", now ~"
			}
			parts = append(parts, fmt.Sprintf("%s (%d%s)", rel, plan.homes[rel], suffix))
		}
		report = append(report, "  the home of whoever ran the round is named in: "+strings.Join(parts, ", "))
		report = append(report, "    write there what is true on every machine: what is of one machine goes in local.env, which is not committed")
	}
	if len(outside) > 0 {
		report = append(report, "  the plan names files of this machine outside the folder of the round: "+strings.Join(outside, ", "))
		report = append(report, "    nobody else has them. What a round needs to read from them goes in factory/docs/; a secret, and what is of")
		report = append(report, "    one machine, stays where it is")
	}
	if isNew {
		skip := map[string]bool{"PLAN.md": true, "team.tsv": true, "factory.env": true}
		for rel := range plan.files {
			skip[rel] = true
		}
		differ := differingTemplates(r, skip)
		if len(differ) > 0 {
			diffParts := make([]string, 0, len(differ))
			for _, d := range differ {
				diffParts = append(diffParts, fmt.Sprintf("%s (+%d -%d)", d.rel, d.added, d.removed))
			}
			report = append(report, "  the round has these otherwise than the templates of the skill, and they were not taken:")
			report = append(report, "    "+strings.Join(diffParts, ", "))
			report = append(report, "    a difference is a change of the product, or the skill's own change since the round was made:")
			report = append(report, fmt.Sprintf("    nothing in the folder says which. To take one: factory init --take <path> --from %s --product %s", absFrom, absProduct))
		}
		scripts := changedSkillScripts(r)
		if len(scripts) > 0 {
			report = append(report, "  the round has these scripts otherwise than the skill has them now: "+listedFiles(scripts))
			report = append(report, "    a product does not replace a script of the skill: a change that the round made there is a proposal to the skill")
		}
		report = append(report, "  not read: board/, tmp/, tools/, state/ and wt/")
	}
	return strings.Join(report, "\n"), nil
}
