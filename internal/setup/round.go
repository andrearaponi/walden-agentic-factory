package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/closing"
	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/round"
)

var roundBaseDirs = []string{
	"board",
	"roles",
	"hooks",
	"bin",
	"state",
	"wt",
	"tools",
	"tmp",
}

var (
	reSkillVersion = regexp.MustCompile(`(?m)^  version: *"([0-9][0-9.]*(?:-rc\.[0-9]+)?)" *$`)
	reClosedAt     = regexp.MustCompile(`(?m)^closed: (.*)$`)
)

func runRound(opts Options, skillDir string) error {
	absDir, err := filepath.Abs(opts.Dir)
	if err != nil {
		return fmt.Errorf("cannot resolve factory folder %q: %w", opts.Dir, err)
	}
	if opts.UpdateScripts {
		if err := round.CheckLegacy(absDir); err != nil {
			return err
		}
	}
	name := opts.Name
	if name == "" {
		name = filepath.Base(absDir)
	}
	prefixVal := ""
	if opts.Prefix != "" {
		prefixVal = opts.Prefix + "-"
	}

	absProduct := ""
	if opts.Product != "" {
		absProduct, err = filepath.Abs(opts.Product)
		if err != nil {
			return fmt.Errorf("cannot resolve product folder %q: %w", opts.Product, err)
		}
		if err := preflightProductRound(opts, absDir, name, absProduct, skillDir); err != nil {
			return err
		}
	}

	for _, sub := range roundBaseDirs {
		if err := os.MkdirAll(filepath.Join(absDir, sub), 0o755); err != nil {
			return fmt.Errorf("cannot create %s: %w", filepath.Join(absDir, sub), err)
		}
	}

	templatesDir := filepath.Join(skillDir, "assets", "factory")
	created, kept, taken, added := 0, 0, 0, 0

	// A yes is an operator's answer for one round, so init writes none,
	// wherever the plan of the round comes from.
	unanswerPlan := func(rel string, data []byte) []byte {
		if rel != "PLAN.md" {
			return data
		}
		template, _ := os.ReadFile(filepath.Join(templatesDir, "PLAN.md"))
		out, left := withoutYes(data, fill(template, absDir, name, prefixVal))
		if left {
			fmt.Fprintln(opts.Stderr, "factory-init: PLAN.md: a yes for telemetry was left out: the operator answers for each round, under ## Goal")
		}
		return out
	}

	err = filepath.WalkDir(templatesDir, func(src string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		info, statErr := os.Stat(src)
		if statErr != nil || !info.Mode().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(templatesDir, src)
		if err != nil {
			return err
		}
		dst := filepath.Join(absDir, rel)
		if _, err := os.Lstat(dst); err == nil {
			kept++
			return nil
		}
		chosen := src
		if absProduct != "" {
			prodSrc := filepath.Join(absProduct, "factory", rel)
			if isRegularFile(prodSrc) {
				chosen = prodSrc
				taken++
			}
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := putFile(chosen, dst, absDir, name, prefixVal, func(data []byte) []byte {
			return unanswerPlan(rel, data)
		}); err != nil {
			return err
		}
		created++
		return nil
	})
	if err != nil {
		return err
	}

	if absProduct != "" {
		prodFactory := filepath.Join(absProduct, "factory")
		err = filepath.WalkDir(prodFactory, func(src string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			info, statErr := os.Stat(src)
			if statErr != nil || !info.Mode().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(prodFactory, src)
			if err != nil {
				return err
			}
			if isRegularFile(filepath.Join(templatesDir, rel)) {
				return nil
			}
			dst := filepath.Join(absDir, rel)
			if _, err := os.Lstat(dst); err == nil {
				kept++
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return err
			}
			if err := putFile(src, dst, absDir, name, prefixVal, func(data []byte) []byte {
				return unanswerPlan(rel, data)
			}); err != nil {
				return err
			}
			added++
			return nil
		})
		if err != nil {
			return err
		}

		if err := writeRoundOriginAndOpenRounds(opts, absDir, name, absProduct, skillDir); err != nil {
			return err
		}
	}

	scriptsCopied, err := populateBin(opts, absDir, skillDir)
	if err != nil {
		return err
	}

	fmt.Fprintf(opts.Stdout, "factory-init: %s\n", absDir)
	if inside, err := git.TopLevel(absDir); err == nil && inside != "" {
		fmt.Fprintf(opts.Stdout, "  note: this folder is inside the repository %s: a factory folder works outside every repository\n", inside)
	}
	fmt.Fprintf(opts.Stdout, "  templates: %d created, %d already there\n", created, kept)
	if absProduct != "" {
		fmt.Fprintf(opts.Stdout, "  product:   %s: %d of its files in place of the skill's, %d of its own\n", absProduct, taken, added)
	}
	fmt.Fprintf(opts.Stdout, "  scripts:   %d copied to bin/\n", scriptsCopied)
	fmt.Fprintf(opts.Stdout, "  agents:    %sorchestrator, %sspec, %simplementer, … (see team.tsv)\n", prefixVal, prefixVal, prefixVal)
	fmt.Fprintf(opts.Stdout, "Next:\n")
	fmt.Fprintf(opts.Stdout, "  1. fill PLAN.md, team.tsv and factory.env from the interview;\n")
	fmt.Fprintf(opts.Stdout, "  2. bin/factory worktree main <repo> <checkout>   for every repository of the round;\n")
	fmt.Fprintln(opts.Stdout, "  3. Check hc --version, hc --skill and the agent CLIs' OSC 7501 support.")
	fmt.Fprintln(opts.Stdout, "  4. Preview with bin/factory agents up --dry-run. A shell preview does not check names. A live check can wake Core.")
	fmt.Fprintln(opts.Stdout, "  5. After the operator's OK, run bin/factory agents up and bin/factory agents list.")
	fmt.Fprintln(opts.Stdout, "  6. When the team is ready: bin/factory agents send orchestrator --text 'Read PLAN.md and start.'")
	return nil
}

func preflightProductRound(opts Options, absDir, name, absProduct, skillDir string) error {
	if err := validateProductFactory(absProduct); err != nil {
		return err
	}
	if isSameOrInside(absDir, absProduct) {
		return fmt.Errorf("%s is inside the factory of the product: a round works in a folder of its own, outside every repository", absDir)
	}

	prodFactory := filepath.Join(absProduct, "factory")
	templatesDir := filepath.Join(skillDir, "assets", "factory")
	skillNames := SkillScriptNames(skillDir)

	var shadows, unresolved, older, stale []string
	err := filepath.WalkDir(prodFactory, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(prodFactory, path)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if isSkillScriptIn(relSlash, skillNames) {
			shadows = append(shadows, "factory/"+relSlash)
		}
		srcPath := filepath.Join(templatesDir, rel)
		if !isRegularFile(srcPath) {
			return nil
		}
		ownBytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if hasConflictMarker(ownBytes) {
			unresolved = append(unresolved, "factory/"+relSlash)
		}
		basePath := filepath.Join(absProduct, ".skeleton", rel)
		if isRegularFile(basePath) {
			baseBytes, err := os.ReadFile(basePath)
			if err != nil {
				return err
			}
			srcBytes, err := os.ReadFile(srcPath)
			if err != nil {
				return err
			}
			if !bytes.Equal(baseBytes, srcBytes) {
				if isSeenBytes(absProduct, relSlash, srcBytes) {
					older = append(older, "factory/"+relSlash)
				} else {
					stale = append(stale, "factory/"+relSlash)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	if len(shadows) > 0 {
		return fmt.Errorf("the product has %s: a script of the skill is not replaced by a product. Give it a name of its own, or propose the change to the skill",
			strings.Join(shadows, " "))
	}
	if len(unresolved) > 0 {
		return fmt.Errorf("these files of the product still have the markers of a conflict: %s. Decide, remove the markers and commit, then start the round",
			strings.Join(unresolved, " "))
	}

	hits, err := ScanRemovedScripts(absProduct, skillDir)
	if err != nil {
		return err
	}
	if len(hits) > 0 {
		return errors.New(formatRemovedScriptError(hits, absProduct))
	}

	if !opts.AsItIs {
		if len(older) > 0 {
			return fmt.Errorf("the skill that runs is older than this product, which was brought up to a newer template for: %s. Install the newer skill, or start this round with --as-it-is",
				strings.Join(older, " "))
		}
		if len(stale) > 0 {
			return fmt.Errorf("the skill changed these templates since the product took them: %s. Run factory init --update-product %s and read what it brings in, or start this round with --as-it-is",
				strings.Join(stale, " "), absProduct)
		}
	}

	closedPath := filepath.Join(absDir, "state", "closed")
	if _, err := os.Lstat(closedPath); err == nil {
		closedAt := ""
		if raw, rerr := os.ReadFile(closedPath); rerr == nil {
			if m := reClosedAt.FindSubmatch(raw); len(m) == 2 {
				closedAt = strings.TrimSpace(string(m[1]))
			}
		}
		return fmt.Errorf("%s is the folder of a round that was closed (%s): a new round takes a folder of its own. To go on with that round instead, remove %s/state/closed and run this again",
			absDir, closedAt, absDir)
	}

	if !opts.WithOpenRounds {
		openPath := filepath.Join(absProduct, ".open-rounds")
		if raw, rerr := os.ReadFile(openPath); rerr == nil {
			hereReal := resolveRealOrAncestor(absDir)
			var openList, goneList []string
			for _, line := range strings.Split(string(raw), "\n") {
				line = strings.TrimSuffix(line, "\r")
				if line == "" {
					continue
				}
				fields := strings.Split(line, "\t")
				folder := fields[0]
				if folder == "" {
					continue
				}
				roundLabel := ""
				if len(fields) >= 2 {
					roundLabel = fields[1]
				}
				info, statErr := os.Stat(folder)
				if statErr != nil || !info.IsDir() {
					goneList = append(goneList, fmt.Sprintf("%q in %s;", roundLabel, folder))
					continue
				}
				if _, cerr := os.Lstat(filepath.Join(folder, "state", "closed")); cerr == nil {
					continue
				}
				if realFolder, rerr := filepath.EvalSymlinks(folder); rerr == nil && realFolder == hereReal {
					continue
				}
				openList = append(openList, fmt.Sprintf("%q in %s;", roundLabel, folder))
			}
			if len(goneList) > 0 {
				fmt.Fprintf(opts.Stderr, "factory-init: note: the product has these rounds as open, and their folders are not there: %s a folder that was moved is still a round to close\n",
					strings.Join(goneList, " "))
			}
			if len(openList) > 0 {
				return fmt.Errorf("a round of this product is not closed: %s run its bin/factory close, which keeps what stays of it, or start this one with --with-open-rounds",
					strings.Join(openList, " "))
			}
		}
	}

	originPath := filepath.Join(absDir, "state", "origin")
	if _, err := os.Lstat(originPath); err != nil {
		slug := closing.SlugOf(name)
		if slug == "" {
			return fmt.Errorf("the name of the round, %q, has no letter from a to z or digit to start the name of a folder with: what stays of the round is kept in the product under its name", name)
		}
		roundArchive := filepath.Join(absProduct, "rounds", slug)
		if entries, rerr := os.ReadDir(roundArchive); rerr == nil && len(entries) > 0 {
			return fmt.Errorf("the product already keeps a round with the name %q, in rounds/%s: give this round a name of its own with --name", name, slug)
		}
	}
	return nil
}

func formatRemovedScriptError(hits []RemovedScriptHit, absProduct string) string {
	var b strings.Builder
	b.WriteString("these files of the product name skill scripts that have been removed:\n")
	var replacements []RetiredScript
	seen := make(map[string]bool)
	anyTemplateBacked := false
	for _, h := range hits {
		fmt.Fprintf(&b, "  factory/%s:%d: %s\n", h.Rel, h.Line, h.Trimmed)
		if h.TemplateBacked {
			anyTemplateBacked = true
		}
		for _, s := range h.Scripts {
			if !seen[s.Name()] {
				seen[s.Name()] = true
				replacements = append(replacements, s)
			}
		}
	}
	b.WriteString("replacements:\n")
	for _, r := range replacements {
		fmt.Fprintf(&b, "  %s -> %s\n", r.Name(), r.Replacement)
	}
	if anyTemplateBacked {
		fmt.Fprintf(&b, "for template-backed files, run factory init --update-product %s, update product-own files, and commit", absProduct)
	} else {
		b.WriteString("update those product files and commit, then start the round")
	}
	return b.String()
}

func writeRoundOriginAndOpenRounds(opts Options, absDir, name, absProduct, skillDir string) error {
	ts := opts.Now().In(opts.Zone).Format("2006-01-02 15:04")

	originPath := filepath.Join(absDir, "state", "origin")
	if _, err := os.Lstat(originPath); err != nil {
		version := skillVersionFromMD(filepath.Join(skillDir, "SKILL.md"))
		commit := productCommitInfo(absProduct)
		content := fmt.Sprintf("skill: %s\nproduct: %s\nproduct-commit: %s\nmade: %s\n",
			version, absProduct, commit, ts)
		if err := atomicWriteFile(originPath, []byte(content), 0o644); err != nil {
			return fmt.Errorf("cannot write %s: %w", originPath, err)
		}
	}

	realDir, err := filepath.EvalSymlinks(absDir)
	if err != nil {
		realDir = absDir
	}
	openPath := filepath.Join(absProduct, ".open-rounds")
	existing, err := os.ReadFile(openPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot read %s: %w", openPath, err)
	}
	already := false
	for _, line := range strings.Split(string(existing), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" {
			continue
		}
		first, _, _ := strings.Cut(line, "\t")
		if first == realDir {
			already = true
			break
		}
	}
	if !already {
		var buf bytes.Buffer
		buf.Write(existing)
		if len(existing) > 0 && existing[len(existing)-1] != '\n' {
			buf.WriteByte('\n')
		}
		fmt.Fprintf(&buf, "%s\t%s\t%s\n", realDir, name, ts)
		if err := atomicWriteFile(openPath, buf.Bytes(), 0o644); err != nil {
			return fmt.Errorf("cannot write %s: %w", openPath, err)
		}
	}
	return nil
}

func skillVersionFromMD(skillMD string) string {
	data, err := os.ReadFile(skillMD)
	if err != nil {
		return "unknown"
	}
	if m := reSkillVersion.FindSubmatch(data); len(m) == 2 {
		return string(m[1])
	}
	return "unknown"
}

func productCommitInfo(absProduct string) string {
	top, err := git.TopLevel(absProduct)
	if err != nil || top == "" {
		return "not a repository"
	}
	commit, err := git.ShortHead(absProduct)
	if err != nil || commit == "" {
		commit = "no commit yet"
	}
	realTop, err := filepath.EvalSymlinks(top)
	if err != nil {
		realTop = top
	}
	realProd, err := filepath.EvalSymlinks(absProduct)
	if err != nil {
		realProd = absProduct
	}
	if realTop != realProd {
		commit += fmt.Sprintf(" of %s, the repository that it is in", top)
	}
	if dirty, derr := git.StatusPorcelainPaths(absProduct, "."); derr == nil && len(dirty) > 0 {
		commit += ", with changes that are not committed"
	}
	return commit
}

// fill replaces the placeholders of a template file.
func fill(data []byte, factoryPath, roundName, prefixVal string) []byte {
	if isBinary(data) {
		return data
	}
	data = bytes.ReplaceAll(data, []byte("{{FACTORY}}"), []byte(factoryPath))
	data = bytes.ReplaceAll(data, []byte("{{NAME}}"), []byte(roundName))
	return bytes.ReplaceAll(data, []byte("{{PREFIX}}"), []byte(prefixVal))
}

// withoutYes puts a line without an answer in place of every line of a plan
// that reads as a yes, and keeps its line end. The new line is the Telemetry
// line of the template while that one is untouched, and off otherwise.
func withoutYes(plan, template []byte) ([]byte, bool) {
	unanswered := round.TelemetryLabel + " off"
	for _, line := range strings.Split(string(template), "\n") {
		line = strings.TrimSuffix(line, "\r")
		value, ok := strings.CutPrefix(line, round.TelemetryLabel)
		if !ok {
			continue
		}
		_, _, yes := round.ReadsAsYes(line)
		if strings.HasPrefix(strings.TrimSpace(value), "<") && !yes && !strings.Contains(value, "://") {
			unanswered = line
		}
		break
	}

	lines := strings.Split(string(plan), "\n")
	left := false
	for i, line := range lines {
		text, crlf := strings.CutSuffix(line, "\r")
		if _, _, yes := round.ReadsAsYes(text); !yes {
			continue
		}
		lines[i], left = unanswered, true
		if crlf {
			lines[i] += "\r"
		}
	}
	if !left {
		return plan, false
	}
	return []byte(strings.Join(lines, "\n")), true
}

func putFile(src, dst, factoryPath, roundName, prefixVal string, edit func([]byte) []byte) error {
	info, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("%s could not be read from %s: %w", dst, src, err)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("%s could not be read from %s: %w", dst, src, err)
	}
	data = edit(fill(data, factoryPath, roundName, prefixVal))
	mode := fs.FileMode(0o644)
	if info.Mode()&0o111 != 0 {
		mode = 0o755
	}
	if err := atomicWriteFile(dst, data, mode); err != nil {
		return fmt.Errorf("%s could not be written from %s: nothing of it was left, and this can be run again: %w", dst, src, err)
	}
	return nil
}

func populateBin(opts Options, absDir, skillDir string) (int, error) {
	binDir := filepath.Join(absDir, "bin")
	scriptsDir := filepath.Join(skillDir, "scripts")
	copied := 0

	entries, err := os.ReadDir(scriptsDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("cannot read %s: %w", scriptsDir, err)
	}
	for _, e := range entries {
		base := e.Name()
		if strings.HasPrefix(base, "factory-") || base == "factory" {
			continue
		}
		src := filepath.Join(scriptsDir, base)
		info, statErr := os.Stat(src)
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		dst := filepath.Join(binDir, base)
		if !opts.UpdateScripts {
			if _, lerr := os.Lstat(dst); lerr == nil {
				continue
			}
		}
		data, err := os.ReadFile(src)
		if err != nil {
			return copied, fmt.Errorf("%s could not be copied from %s: this can be run again: %w", dst, src, err)
		}
		if err := atomicWriteFile(dst, data, 0o755); err != nil {
			return copied, fmt.Errorf("%s could not be copied from %s: this can be run again: %w", dst, src, err)
		}
		copied++
	}

	binFactory := filepath.Join(binDir, "factory")
	needFactory := opts.UpdateScripts
	if !needFactory {
		if _, lerr := os.Lstat(binFactory); lerr != nil {
			needFactory = true
		}
	}
	if needFactory {
		if err := copyExecutable(opts.Executable, binFactory); err != nil {
			return copied, fmt.Errorf("%s could not be copied from %s: this can be run again: %w", binFactory, opts.Executable, err)
		}
		copied++
	}
	return copied, nil
}
