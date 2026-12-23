package agents

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// KindInfo describes an agent CLI known to `factory agents`.
type KindInfo struct {
	Label       string   `json:"label"`
	RoleOption  string   `json:"role_option"`
	FileOptions []string `json:"file_options"`
}

var (
	placeholderRE     = regexp.MustCompile(`<[^<>\s][^<>]*>`)
	frontMatterRE     = regexp.MustCompile(`(?s)^---\r?\n(.*?)\r?\n---`)
	frontMatterNameRE = regexp.MustCompile(`(?m)^name:[ \t]*["']?([^"'\r\n]+)`)
)

// KnownKinds returns the known agent CLI definitions.
func KnownKinds() map[string]KindInfo {
	return map[string]KindInfo{
		"claude": {
			Label:       "Claude Code",
			RoleOption:  "--append-system-prompt-file",
			FileOptions: []string{"--settings"},
		},
		"pi": {
			Label:       "pi",
			RoleOption:  "--append-system-prompt",
			FileOptions: []string{},
		},
	}
}

// Kinds prints the known agent CLIs in sorted key order to stdout, either as
// indented JSON (when asJSON is true) or as a plain table.
func Kinds(stdout io.Writer, asJSON bool) error {
	kinds := KnownKinds()
	if asJSON {
		data, err := json.MarshalIndent(kinds, "", "  ")
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(stdout, "%s\n", data)
		return err
	}
	keys := make([]string, 0, len(kinds))
	for k := range kinds {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if _, err := fmt.Fprintf(stdout, "%-10s %-14s %-30s %s\n", "KIND", "LABEL", "ROLE OPTION", "FILE OPTIONS"); err != nil {
		return err
	}
	for _, k := range keys {
		info := kinds[k]
		files := "-"
		if len(info.FileOptions) > 0 {
			files = strings.Join(info.FileOptions, ", ")
		}
		if _, err := fmt.Fprintf(stdout, "%-10s %-14s %-30s %s\n", k, info.Label, info.RoleOption, files); err != nil {
			return err
		}
	}
	return nil
}

func expandHome(p string) string {
	home := os.Getenv("HOME")
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func checkKind(row Row, rawTokens []string, fill func(string) string) error {
	known, ok := KnownKinds()[row.Kind]
	if !ok {
		return nil
	}
	checkRole := func(opt, val string) error {
		if strings.Contains(val, "{role_file}") && opt != known.RoleOption {
			return fmt.Errorf(
				"team.tsv: %s runs on %s, which reads a role file after `%s`: write `%s {role_file}`. As its arguments are, the agent would start without its role.",
				row.Name, known.Label, known.RoleOption, known.RoleOption,
			)
		}
		return nil
	}
	checkFile := func(val string) error {
		path := fill(val)
		if strings.HasPrefix(strings.TrimLeft(path, " \t\r\n"), "{") {
			return nil
		}
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf(
				"team.tsv: the arguments of %s name %s, and that file does not exist. Each agent needs its own: write it before you start the agent.",
				row.Name, path,
			)
		}
		return nil
	}

	prevOpt := ""
	for i := 0; i < len(rawTokens); i++ {
		tok := rawTokens[i]
		if strings.HasPrefix(tok, "--") {
			if opt, val, hasEq := strings.Cut(tok, "="); hasEq {
				prevOpt = ""
				if err := checkRole(opt, val); err != nil {
					return err
				}
				if slices.Contains(known.FileOptions, opt) {
					if err := checkFile(val); err != nil {
						return err
					}
				}
				continue
			}
			if slices.Contains(known.FileOptions, tok) {
				prevOpt = ""
				if i+1 >= len(rawTokens) {
					return fmt.Errorf("team.tsv: the arguments of %s give %s with no value", row.Name, tok)
				}
				i++
				val := rawTokens[i]
				if err := checkRole(tok, val); err != nil {
					return err
				}
				if err := checkFile(val); err != nil {
					return err
				}
				continue
			}
			prevOpt = tok
			continue
		}
		opt := prevOpt
		prevOpt = ""
		if err := checkRole(opt, tok); err != nil {
			return err
		}
	}
	return nil
}

func wantedSkills(row Row) ([]string, bool) {
	if row.Skills == nil {
		return nil, false
	}
	text := strings.TrimSpace(*row.Skills)
	if text == "" || strings.EqualFold(text, "all") {
		return nil, false
	}
	if strings.EqualFold(text, "none") {
		return []string{}, true
	}
	var out []string
	for _, part := range strings.Split(text, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out, true
}

func claudeConfigDir() string {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	if dir == "" {
		dir = "~/.claude"
	}
	return expandHome(dir)
}

func resolvePiSkill(skill string) (string, bool) {
	if strings.HasPrefix(skill, "/") || strings.HasPrefix(skill, "~") {
		p := expandHome(skill)
		if _, err := os.Stat(p); err == nil {
			return p, true
		}
		return "", false
	}
	homes := []string{
		expandHome("~/.agents/skills"),
		expandHome("~/.pi/agent/skills"),
		filepath.Join(claudeConfigDir(), "skills"),
	}
	for _, home := range homes {
		dir := filepath.Join(home, skill)
		info, err := os.Stat(filepath.Join(dir, "SKILL.md"))
		if err == nil && info.Mode().IsRegular() {
			return dir, true
		}
	}
	return "", false
}

func discoverClaudeSkills() map[string]string {
	base := claudeConfigDir()
	out := make(map[string]string)

	skillsPaths, _ := filepath.Glob(filepath.Join(base, "skills", "*", "SKILL.md"))
	sort.Strings(skillsPaths)
	syncedPaths, _ := filepath.Glob(filepath.Join(base, "skills", "synced", "*", "*", "SKILL.md"))
	sort.Strings(syncedPaths)

	for _, path := range append(skillsPaths, syncedPaths...) {
		dir := filepath.Dir(path)
		name := filepath.Base(dir)
		if f, err := os.Open(path); err == nil {
			buf := make([]byte, 2000)
			n, _ := io.ReadFull(f, buf)
			_ = f.Close()
			head := string(buf[:n])
			if fm := frontMatterRE.FindStringSubmatch(head); len(fm) > 1 {
				if nm := frontMatterNameRE.FindStringSubmatch(fm[1]); len(nm) > 1 {
					if candidate := strings.TrimSpace(nm[1]); candidate != "" {
						name = candidate
					}
				}
			}
		}
		if _, exists := out[name]; !exists {
			out[name] = dir
		}
	}

	cmdPaths, _ := filepath.Glob(filepath.Join(base, "commands", "*.md"))
	sort.Strings(cmdPaths)
	for _, path := range cmdPaths {
		name := strings.TrimSuffix(filepath.Base(path), ".md")
		if _, exists := out[name]; !exists {
			out[name] = path
		}
	}
	return out
}

// Preflight renders settings once. Publication must use those exact bytes.
type settingsFile struct {
	path string
	data []byte
}

func (s settingsFile) write() error {
	if s.path == "" {
		return nil
	}
	return atomicWriteFile(s.path, s.data, 0o644)
}

func applySkills(factoryDir string, row Row, tokens []string, plan *launchPlan) ([]string, error) {
	wanted, filtered := wantedSkills(row)
	if !filtered {
		return tokens, nil
	}
	switch row.Kind {
	case "pi":
		out := append([]string(nil), tokens...)
		if !slices.Contains(out, "--no-skills") && !slices.Contains(out, "-ns") {
			out = append(out, "--no-skills")
		}
		for _, skill := range wanted {
			path, ok := resolvePiSkill(skill)
			if !ok {
				return nil, fmt.Errorf(
					"team.tsv: the skill %s of %s is not where pi looks for skills (~/.agents/skills, ~/.pi/agent/skills, and the skills of Claude Code): install it, or give its path.",
					skill, row.Name,
				)
			}
			plan.skills = append(plan.skills, skillEntry{skill, path})
			if !slices.Contains(out, path) {
				out = append(out, "--skill", path)
			}
		}
		return out, nil

	case "claude":
		installed := discoverClaudeSkills()
		var missing []string
		for _, skill := range wanted {
			if _, ok := installed[skill]; !ok {
				missing = append(missing, skill)
			}
		}
		if len(missing) > 0 {
			return nil, fmt.Errorf(
				"team.tsv: the skill %s of %s is not installed for Claude Code (~/.claude/skills): the agent would start without it.",
				strings.Join(missing, ", "), row.Name,
			)
		}
		for _, skill := range wanted {
			plan.skills = append(plan.skills, skillEntry{skill, installed[skill]})
		}
		settings := map[string]any{}
		var out []string
		for i := 0; i < len(tokens); i++ {
			tok := tokens[i]
			var val string
			hasVal := false
			if tok == "--settings" && i+1 < len(tokens) {
				val = tokens[i+1]
				hasVal = true
				i++
			} else if after, ok := strings.CutPrefix(tok, "--settings="); ok {
				val = after
				hasVal = true
			} else {
				out = append(out, tok)
			}
			if !hasVal {
				continue
			}
			var rawJSON []byte
			if strings.HasPrefix(strings.TrimLeft(val, " \t\r\n"), "{") {
				rawJSON = []byte(val)
				plan.overridesFrom = "the settings in the arguments of the row"
			} else {
				var readErr error
				rawJSON, readErr = os.ReadFile(val)
				if readErr != nil {
					return nil, fmt.Errorf("team.tsv: the settings of %s cannot be read as JSON (%s): %v", row.Name, val, readErr)
				}
				plan.overridesFrom = val
			}
			var decoded any
			if unmarshalErr := json.Unmarshal(rawJSON, &decoded); unmarshalErr != nil {
				return nil, fmt.Errorf("team.tsv: the settings of %s cannot be read as JSON (%s): %v", row.Name, val, unmarshalErr)
			}
			obj, ok := decoded.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("team.tsv: the settings of %s cannot be read as JSON (%s): expected a JSON object", row.Name, val)
			}
			settings = obj
		}

		wantSet := make(map[string]bool, len(wanted))
		for _, s := range wanted {
			wantSet[s] = true
		}
		installedNames := make([]string, 0, len(installed))
		for name := range installed {
			installedNames = append(installedNames, name)
		}
		sort.Strings(installedNames)
		hidden := make(map[string]any)
		for _, name := range installedNames {
			if !wantSet[name] {
				hidden[name] = "off"
			}
		}
		if rawOv, exists := settings["skillOverrides"]; exists && rawOv != nil {
			ov, ok := rawOv.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("team.tsv: the settings of %s cannot be read as JSON (skillOverrides): expected a JSON object", row.Name)
			}
			plan.overrides = ov
			for k, v := range ov {
				hidden[k] = v
			}
		}
		settings["skillOverrides"] = hidden

		outPath := filepath.Join(factoryDir, "state", "settings", row.Name+".json")
		data, err := json.MarshalIndent(settings, "", "  ")
		if err != nil {
			return nil, err
		}
		plan.settings = settingsFile{path: outPath, data: append(data, '\n')}
		return append(out, "--settings", outPath), nil

	default:
		return nil, fmt.Errorf(
			"team.tsv: %s runs on %s, and this command does not know how to limit the skills of that CLI: write `all` in its skills column, and give the options of the CLI in its arguments.",
			row.Name, row.Kind,
		)
	}
}

func rowArguments(absFactory string, row Row, plan *launchPlan) (extra []string, roleFile string, hasRole bool, err error) {
	roleFile = filepath.Join(absFactory, "roles", row.Role+".md")
	info, statErr := os.Stat(roleFile)
	if statErr != nil || info.IsDir() {
		return nil, "", false, fmt.Errorf("no role file %s for the agent %s", roleFile, row.Name)
	}
	if placeholderRE.MatchString(row.Args) {
		return nil, "", false, fmt.Errorf("team.tsv: fill the placeholder in the arguments of %s: %s", row.Name, row.Args)
	}
	rawTokens, parseErr := ParseShellWords(row.Args)
	if parseErr != nil {
		return nil, "", false, fmt.Errorf("team.tsv: bad quoting in the arguments of %s: %v", row.Name, parseErr)
	}
	fill := func(text string) string {
		r := strings.NewReplacer("{role_file}", roleFile, "{name}", row.Name, "{factory}", absFactory)
		return r.Replace(text)
	}
	if err := checkKind(row, rawTokens, fill); err != nil {
		return nil, "", false, err
	}
	tokens := make([]string, len(rawTokens))
	for i, tok := range rawTokens {
		tokens[i] = fill(tok)
	}
	extra, err = applySkills(absFactory, row, tokens, plan)
	if err != nil {
		return nil, "", false, err
	}
	return extra, roleFile, strings.Contains(row.Args, "{role_file}"), nil
}
