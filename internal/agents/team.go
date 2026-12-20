// Package agents implements `factory agents` — managing the factory team's
// Core terminals, team.tsv, skill filtering, and agent.lifecycle telemetry.
package agents

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const offPrefix = "#off "

var (
	nameRE      = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
	safeShellRE = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)
)

// Row is one parsed agent entry in team.tsv.
type Row struct {
	Name   string
	Role   string
	Kind   string
	Skills *string // nil = legacy 4-column row (behaves as "all", omitted on write)
	Args   string
	Off    bool
	Line   int // 0-based index in Team.Lines
}

// Team holds the raw lines and parsed rows of team.tsv.
type Team struct {
	Lines []string // raw file lines split on '\n' to preserve comments and blank lines
	Rows  []Row
}

// ValidName reports whether name matches ^[a-z][a-z0-9_-]{0,31}$.
func ValidName(name string) bool {
	return nameRE.MatchString(name)
}

func validateFactory(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("no factory folder specified")
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("cannot resolve factory folder %s: %w", dir, err)
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("no factory folder %s", absDir)
	}
	teamPath := filepath.Join(absDir, "team.tsv")
	tinfo, err := os.Stat(teamPath)
	if err != nil || !tinfo.Mode().IsRegular() {
		return "", fmt.Errorf("no team.tsv in %s", absDir)
	}
	return absDir, nil
}

// LoadTeam validates factoryDir and parses <factoryDir>/team.tsv.
func LoadTeam(factoryDir string) (*Team, error) {
	absDir, err := validateFactory(factoryDir)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(filepath.Join(absDir, "team.tsv"))
	if err != nil {
		return nil, fmt.Errorf("cannot read team.tsv in %s: %w", absDir, err)
	}
	lines := strings.Split(string(data), "\n")
	var rows []Row
	for index, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		off := strings.HasPrefix(line, offPrefix)
		if off {
			line = line[len(offPrefix):]
		} else if strings.HasPrefix(line, "#") || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			if off {
				continue
			}
			return nil, fmt.Errorf("team.tsv line %d: expected name<TAB>role<TAB>kind<TAB>arguments", index+1)
		}
		// A legacy 4-column row puts CLI options directly in the fourth column.
		rest := parts[3:]
		var skills *string
		if len(rest) > 0 && !strings.HasPrefix(strings.TrimLeft(rest[0], " \t"), "-") {
			s := strings.TrimSpace(rest[0])
			if s == "" {
				s = "all"
			}
			skills = &s
			rest = rest[1:]
		}
		rows = append(rows, Row{
			Name:   strings.TrimSpace(parts[0]),
			Role:   strings.TrimSpace(parts[1]),
			Kind:   strings.TrimSpace(parts[2]),
			Skills: skills,
			Args:   strings.TrimSpace(strings.Join(rest, "\t")),
			Off:    off,
			Line:   index,
		})
	}
	counts := make(map[string]int, len(rows))
	for _, r := range rows {
		counts[r.Name]++
	}
	for _, r := range rows {
		if !ValidName(r.Name) {
			return nil, fmt.Errorf("team.tsv: bad agent name '%s' (use [a-z][a-z0-9_-]*, 32 characters at most)", r.Name)
		}
		if counts[r.Name] > 1 {
			return nil, fmt.Errorf("team.tsv: the agent name '%s' appears twice", r.Name)
		}
	}
	return &Team{Lines: lines, Rows: rows}, nil
}

// addRow prepares an edit without changing the parsed team or its source.
func (team *Team) addRow(name, like, prefix string) (Row, []string, error) {
	byName := make(map[string]Row, len(team.Rows))
	for _, r := range team.Rows {
		byName[r.Name] = r
	}
	name = fullName(name, byName, prefix)

	lines := append([]string(nil), team.Lines...)
	var row Row
	if existing, ok := byName[name]; ok {
		row = existing
		if row.Off {
			row.Off = false
			lines[row.Line] = RowText(row)
		}
	} else {
		if like == "" {
			return Row{}, nil, fmt.Errorf("no agent %s in team.tsv: add a row for it, or copy one with --like OTHER", name)
		}
		like = fullName(like, byName, prefix)
		src, ok := byName[like]
		if !ok {
			return Row{}, nil, fmt.Errorf("no agent %s in team.tsv to copy", like)
		}
		if !ValidName(name) {
			return Row{}, nil, fmt.Errorf("bad agent name '%s' (use [a-z][a-z0-9_-]*, 32 characters at most)", name)
		}
		var skillsCopy *string
		if src.Skills != nil {
			s := *src.Skills
			skillsCopy = &s
		}
		row = Row{
			Name:   name,
			Role:   src.Role,
			Kind:   src.Kind,
			Skills: skillsCopy,
			Args:   src.Args,
			Off:    false,
		}
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		lines = append(lines, RowText(row), "")
	}

	return row, lines, nil
}

// RowText formats row as a TAB-separated team.tsv line (4 columns when Skills is
// nil, 5 columns otherwise).
func RowText(row Row) string {
	if row.Skills == nil {
		return strings.Join([]string{row.Name, row.Role, row.Kind, row.Args}, "\t")
	}
	return strings.Join([]string{row.Name, row.Role, row.Kind, *row.Skills, row.Args}, "\t")
}

// WriteTeam atomically writes lines joined by '\n' to <factoryDir>/team.tsv.
func WriteTeam(factoryDir string, lines []string) error {
	absDir, err := filepath.Abs(factoryDir)
	if err != nil {
		return fmt.Errorf("cannot resolve factory folder %s: %w", factoryDir, err)
	}
	return atomicWriteFile(filepath.Join(absDir, "team.tsv"), []byte(strings.Join(lines, "\n")), 0o644)
}

func atomicWriteFile(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ParseShellWords splits s into tokens using POSIX shell-word quoting rules
// (single quotes, double quotes with \", \\, \$, \`, and \<newline>, and
// backslash escapes outside quotes). Unclosed quotes or trailing backslashes
// return an error.
func ParseShellWords(s string) ([]string, error) {
	const (
		stateNormal = iota
		stateSingle
		stateDouble
	)
	state := stateNormal
	var tokens []string
	var cur strings.Builder
	inToken := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		switch state {
		case stateNormal:
			switch c {
			case ' ', '\t', '\n', '\r':
				if inToken {
					tokens = append(tokens, cur.String())
					cur.Reset()
					inToken = false
				}
			case '\'':
				state = stateSingle
				inToken = true
			case '"':
				state = stateDouble
				inToken = true
			case '\\':
				if i+1 >= len(s) {
					return nil, errors.New("unterminated backslash escape")
				}
				i++
				if s[i] == '\n' {
					continue
				}
				cur.WriteByte(s[i])
				inToken = true
			default:
				cur.WriteByte(c)
				inToken = true
			}
		case stateSingle:
			if c == '\'' {
				state = stateNormal
			} else {
				cur.WriteByte(c)
			}
		case stateDouble:
			if c == '"' {
				state = stateNormal
			} else if c == '\\' {
				if i+1 >= len(s) {
					return nil, errors.New("unclosed double quote")
				}
				next := s[i+1]
				switch next {
				case '"', '\\', '$', '`':
					cur.WriteByte(next)
					i++
				case '\n':
					i++
				default:
					cur.WriteByte('\\')
				}
			} else {
				cur.WriteByte(c)
			}
		}
	}
	if state == stateSingle {
		return nil, errors.New("unclosed single quote")
	}
	if state == stateDouble {
		return nil, errors.New("unclosed double quote")
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, nil
}

// ShellQuote quotes s for a POSIX shell following Python's shlex.quote rule:
// empty strings become ”, strings matching ^[A-Za-z0-9_@%+=:,./-]+$ stay
// unquoted, and all other strings are single-quoted with embedded ' escaped as '\”.
func ShellQuote(s string) string {
	if s == "" {
		return "''"
	}
	if safeShellRE.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
