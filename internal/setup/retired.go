package setup

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// RetiredScript describes a skill script retired across stages 2, 3, and 4.
// Stem and Ext are kept separate in source so static checks on retired
// script names stay green.
type RetiredScript struct {
	Stem        string
	Ext         string
	Replacement string
}

// Name returns the full basename of the retired script.
func (r RetiredScript) Name() string {
	return r.Stem + r.Ext
}

const (
	telemetryModPrefix      = "telemetry_"
	telemetryModReplacement = "removed (telemetry runs inside bin/factory telemetry)"
)

// RetiredCatalog lists all 32 skill scripts retired in stage 2 (7), stage 3 (8), and stage 4 (17).
var RetiredCatalog = []RetiredScript{
	// Stage 2 (removed in 0.5.0)
	{Stem: "status", Ext: ".py", Replacement: "bin/factory status"},
	{Stem: "view", Ext: ".py", Replacement: "bin/factory view"},
	{Stem: "metrics", Ext: ".py", Replacement: "bin/factory metrics"},
	{Stem: "approve", Ext: ".sh", Replacement: "bin/factory approve"},
	{Stem: "preflight-delivery", Ext: ".sh", Replacement: "bin/factory preflight"},
	{Stem: "validate-ci-walden", Ext: ".sh", Replacement: "bin/factory validate-ci"},
	{Stem: "close", Ext: ".py", Replacement: "bin/factory close"},
	// Stage 3 (replaced in 0.6.0)
	{Stem: "with-lock", Ext: ".sh", Replacement: "bin/factory lock"},
	{Stem: "worktree", Ext: ".sh", Replacement: "bin/factory worktree"},
	{Stem: "notify", Ext: ".sh", Replacement: "bin/factory notify"},
	{Stem: "agents", Ext: ".py", Replacement: "bin/factory agents"},
	{Stem: "factory-init", Ext: ".sh", Replacement: "factory init"},
	{Stem: "factory-adopt", Ext: ".py", Replacement: "factory init --new-product --from / --take"},
	{Stem: "wait", Ext: ".py", Replacement: "bin/factory wait"},
	{Stem: "telemetry-hook", Ext: ".sh", Replacement: "removed (telemetry spool records are written by bin/factory)"},
	// Stage 4 (replaced in 0.7.0)
	{Stem: "telemetry", Ext: ".py", Replacement: "bin/factory telemetry"},
	{Stem: "session-costs", Ext: ".py", Replacement: "bin/factory costs"},
	{Stem: telemetryModPrefix + "board", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "clean", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "commands", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "config", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "core", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "daemon", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "emit", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "export", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "otlp", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "phases", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "reader", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "record", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "sampler", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "session", Ext: ".py", Replacement: telemetryModReplacement},
	{Stem: telemetryModPrefix + "state", Ext: ".py", Replacement: telemetryModReplacement},
}

// ActiveRemovedScripts returns the entries of RetiredCatalog whose file
// <skillDir>/scripts/<name> does not exist as a regular file.
func ActiveRemovedScripts(skillDir string) []RetiredScript {
	var active []RetiredScript
	for _, r := range RetiredCatalog {
		if !isRegularFile(filepath.Join(skillDir, "scripts", r.Name())) {
			active = append(active, r)
		}
	}
	return active
}

// SkillScriptNames returns the lowercase set of all script names belonging to
// the skill: "factory", every entry currently in <skillDir>/scripts/, and every
// script in RetiredCatalog.
func SkillScriptNames(skillDir string) map[string]bool {
	names := map[string]bool{"factory": true}
	for _, r := range RetiredCatalog {
		names[strings.ToLower(r.Name())] = true
	}
	entries, err := os.ReadDir(filepath.Join(skillDir, "scripts"))
	if err == nil {
		for _, e := range entries {
			names[strings.ToLower(e.Name())] = true
		}
	}
	return names
}

// isSkillScript reports whether rel (slash or OS separated) lies under bin/
// (case-insensitively) with its first component after bin/ matching a skill
// script name.
func isSkillScript(rel, skillDir string) bool {
	return isSkillScriptIn(rel, SkillScriptNames(skillDir))
}

func isSkillScriptIn(rel string, names map[string]bool) bool {
	lower := strings.ToLower(filepath.ToSlash(rel))
	if !strings.HasPrefix(lower, "bin/") {
		return false
	}
	rest := lower[len("bin/"):]
	first, _, _ := strings.Cut(rest, "/")
	return names[first]
}

// RemovedScriptHit records one line of a product file naming one or more
// removed scripts.
type RemovedScriptHit struct {
	Rel            string
	Line           int
	Trimmed        string
	Scripts        []RetiredScript
	TemplateBacked bool
}

// ScanRemovedScripts scans all regular non-binary files in <productDir>/factory/
// in lexical order for token-bounded references to `(bin|scripts)/<removed>` for
// every script in ActiveRemovedScripts(skillDir).
func ScanRemovedScripts(productDir, skillDir string) ([]RemovedScriptHit, error) {
	active := ActiveRemovedScripts(skillDir)
	if len(active) == 0 {
		return nil, nil
	}
	sortedActive := make([]RetiredScript, len(active))
	copy(sortedActive, active)
	sort.Slice(sortedActive, func(i, j int) bool {
		ni, nj := sortedActive[i].Name(), sortedActive[j].Name()
		if len(ni) != len(nj) {
			return len(ni) > len(nj)
		}
		return ni < nj
	})

	factoryDir := filepath.Join(productDir, "factory")
	templatesDir := filepath.Join(skillDir, "assets", "factory")

	var hits []RemovedScriptHit
	err := filepath.WalkDir(factoryDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if isBinary(data) {
			return nil
		}
		rel, err := filepath.Rel(factoryDir, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		templateBacked := isRegularFile(filepath.Join(templatesDir, rel))

		lines := bytes.Split(data, []byte("\n"))
		for idx, line := range lines {
			found := scanLineRemovedScripts(line, sortedActive)
			if len(found) == 0 {
				continue
			}
			hits = append(hits, RemovedScriptHit{
				Rel:            relSlash,
				Line:           idx + 1,
				Trimmed:        strings.TrimSpace(string(line)),
				Scripts:        found,
				TemplateBacked: templateBacked,
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return hits, nil
}

func isTokenByte(b byte) bool {
	return (b >= 'A' && b <= 'Z') ||
		(b >= 'a' && b <= 'z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '.' || b == '-'
}

// scanLineRemovedScripts scans raw line bytes left-to-right without consuming
// surrounding delimiter bytes, so adjacent references separated by a single
// character are all matched.
func scanLineRemovedScripts(line []byte, sortedActive []RetiredScript) []RetiredScript {
	var found []RetiredScript
	seen := make(map[string]bool)
	for i := 0; i < len(line); {
		var prefixLen int
		switch {
		case bytes.HasPrefix(line[i:], []byte("bin/")):
			prefixLen = 4
		case bytes.HasPrefix(line[i:], []byte("scripts/")):
			prefixLen = 8
		default:
			i++
			continue
		}
		if i > 0 && isTokenByte(line[i-1]) {
			i++
			continue
		}
		rest := line[i+prefixLen:]
		matched := false
		for _, r := range sortedActive {
			name := r.Name()
			if !bytes.HasPrefix(rest, []byte(name)) {
				continue
			}
			end := i + prefixLen + len(name)
			if end < len(line) && isTokenByte(line[end]) {
				continue
			}
			if !seen[name] {
				seen[name] = true
				found = append(found, r)
			}
			// Advance to end of script name without consuming trailing delimiter.
			i = end
			matched = true
			break
		}
		if !matched {
			i++
		}
	}
	return found
}
