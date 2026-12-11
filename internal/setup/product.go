package setup

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
)

func seenPath(productDir string) string {
	return filepath.Join(productDir, ".skeleton", ".seen")
}

func seenRecord(rel string, data []byte) string {
	return gitBlobHash(data) + "  " + filepath.ToSlash(rel)
}

func isSeenBytes(productDir, rel string, data []byte) bool {
	raw, err := os.ReadFile(seenPath(productDir))
	if err != nil {
		return false
	}
	want := seenRecord(rel, data)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSuffix(line, "\r") == want {
			return true
		}
	}
	return false
}

func noteSeenBytes(productDir, rel string, data []byte) error {
	if isSeenBytes(productDir, rel, data) {
		return nil
	}
	p := seenPath(productDir)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	existing, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	var buf bytes.Buffer
	buf.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		buf.WriteByte('\n')
	}
	fmt.Fprintf(&buf, "%s\n", seenRecord(rel, data))
	return atomicWriteFile(p, buf.Bytes(), 0o644)
}

func noteBases(productDir string) error {
	skelDir := filepath.Join(productDir, ".skeleton")
	if _, err := os.Stat(skelDir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return filepath.WalkDir(skelDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		if path == seenPath(productDir) {
			return nil
		}
		rel, err := filepath.Rel(skelDir, path)
		if err != nil {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return noteSeenBytes(productDir, rel, data)
	})
}

func ensureLineInFile(path, header, line string) error {
	existing, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if header != "" {
			existing = []byte(header)
		}
	}
	for _, l := range strings.Split(string(existing), "\n") {
		if strings.TrimSuffix(l, "\r") == line {
			return nil
		}
	}
	var buf bytes.Buffer
	buf.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		buf.WriteByte('\n')
	}
	buf.WriteString(line)
	buf.WriteByte('\n')
	return atomicWriteFile(path, buf.Bytes(), 0o644)
}

func ensureProductPages(absProduct, skillDir string) error {
	if err := os.MkdirAll(filepath.Join(absProduct, "rounds"), 0o755); err != nil {
		return err
	}
	for _, rel := range []string{"README.md", "LESSONS.md"} {
		dst := filepath.Join(absProduct, rel)
		if _, err := os.Lstat(dst); err == nil {
			continue
		}
		src := filepath.Join(skillDir, "assets", "product", rel)
		data, err := os.ReadFile(src)
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", src, err)
		}
		if err := atomicWriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	gitignorePath := filepath.Join(absProduct, ".gitignore")
	header := "# Yours and your machine's: never committed.\n"
	if err := ensureLineInFile(gitignorePath, header, "local.env"); err != nil {
		return err
	}
	if err := ensureLineInFile(gitignorePath, header, ".open-rounds"); err != nil {
		return err
	}
	gitattributesPath := filepath.Join(absProduct, ".gitattributes")
	if err := ensureLineInFile(gitattributesPath, "", ".skeleton/.seen merge=union"); err != nil {
		return err
	}
	return noteBases(absProduct)
}

func runNewProduct(opts Options, skillDir string) error {
	absProduct, err := filepath.Abs(opts.Product)
	if err != nil {
		return fmt.Errorf("cannot resolve product folder %q: %w", opts.Product, err)
	}
	existed := false
	if info, lerr := os.Lstat(absProduct); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s is a link: the factory of a product is a folder", absProduct)
		}
		if !info.IsDir() {
			return fmt.Errorf("%s is not a folder", absProduct)
		}
		existed = true
	}
	if _, lerr := os.Lstat(filepath.Join(absProduct, "factory")); lerr == nil {
		return fmt.Errorf("%s already has a factory/: it is the factory of a product", absProduct)
	}

	cleanupNew := func() {
		if !existed {
			_ = os.RemoveAll(absProduct)
		}
	}

	if opts.From != "" {
		absFrom, err := filepath.Abs(opts.From)
		if err != nil {
			return fmt.Errorf("cannot resolve --from %q: %w", opts.From, err)
		}
		fromInfo, statErr := os.Stat(absFrom)
		if statErr != nil || !fromInfo.IsDir() {
			return fmt.Errorf("%s is not a folder: --from takes the factory folder of a round", absFrom)
		}
		if isSameOrInside(absProduct, absFrom) {
			return fmt.Errorf("%s is inside the folder of the round: the factory of a product lasts, and that folder does not", absProduct)
		}
		report, err := runAdopt(opts, skillDir, absFrom, absProduct, true)
		if err != nil {
			cleanupNew()
			return err
		}
		for _, sub := range []string{"factory", ".skeleton", "rounds"} {
			if err := os.MkdirAll(filepath.Join(absProduct, sub), 0o755); err != nil {
				cleanupNew()
				return err
			}
		}
		if err := ensureProductPages(absProduct, skillDir); err != nil {
			cleanupNew()
			return err
		}
		fmt.Fprintf(opts.Stdout, "factory-init: %s is the factory of a product, made out of %s\n", absProduct, absFrom)
		if report != "" {
			fmt.Fprintln(opts.Stdout, report)
		}
		fmt.Fprintf(opts.Stdout, "  README.md says what goes where\n")
		fmt.Fprintf(opts.Stdout, "Next:\n")
		fmt.Fprintf(opts.Stdout, "  1. read factory/PLAN.md and what else was taken: what was of one round, or of one machine, is yours to take out;\n")
		fmt.Fprintf(opts.Stdout, "  2. make the folder a repository of its own, so that its changes have a history and its people share it;\n")
		fmt.Fprintf(opts.Stdout, "  3. start a round: factory init <work-folder> --product %s --name \"<round>\" --prefix <prefix>\n", absProduct)
		return nil
	}

	templatesDir := filepath.Join(skillDir, "assets", "factory")
	for _, sub := range []string{"factory", ".skeleton", "rounds"} {
		if err := os.MkdirAll(filepath.Join(absProduct, sub), 0o755); err != nil {
			cleanupNew()
			return err
		}
	}
	for _, rel := range []string{"PLAN.md", "team.tsv"} {
		src := filepath.Join(templatesDir, rel)
		data, err := os.ReadFile(src)
		if err != nil {
			cleanupNew()
			return fmt.Errorf("cannot read template %s: %w", src, err)
		}
		if err := atomicWriteFile(filepath.Join(absProduct, "factory", rel), data, 0o644); err != nil {
			cleanupNew()
			return err
		}
		if err := atomicWriteFile(filepath.Join(absProduct, ".skeleton", rel), data, 0o644); err != nil {
			cleanupNew()
			return err
		}
	}
	if err := ensureProductPages(absProduct, skillDir); err != nil {
		cleanupNew()
		return err
	}

	fmt.Fprintf(opts.Stdout, "factory-init: %s is the factory of a product\n", absProduct)
	fmt.Fprintf(opts.Stdout, "  factory/PLAN.md and factory/team.tsv are the templates of the skill: fill what lasts\n")
	fmt.Fprintf(opts.Stdout, "  from round to round, and leave the goal and the queue to each round\n")
	fmt.Fprintf(opts.Stdout, "  README.md says what goes where\n")
	fmt.Fprintf(opts.Stdout, "Next:\n")
	fmt.Fprintf(opts.Stdout, "  1. make it a repository of its own, so that its changes have a history and its people share it;\n")
	fmt.Fprintf(opts.Stdout, "  2. start a round: factory init <work-folder> --product %s --name \"<round>\" --prefix <prefix>\n", absProduct)
	return nil
}

func runTake(opts Options, skillDir string) error {
	absProduct, err := filepath.Abs(opts.Product)
	if err != nil {
		return fmt.Errorf("cannot resolve product folder %q: %w", opts.Product, err)
	}
	if err := validateProductFactory(absProduct); err != nil {
		return err
	}
	absFrom, err := filepath.Abs(opts.From)
	if err != nil {
		return fmt.Errorf("cannot resolve --from %q: %w", opts.From, err)
	}
	fromInfo, statErr := os.Stat(absFrom)
	if statErr != nil || !fromInfo.IsDir() {
		return fmt.Errorf("%s is not a folder: --from takes the factory folder of a round", absFrom)
	}
	report, err := runAdopt(opts, skillDir, absFrom, absProduct, false)
	if err != nil {
		return err
	}
	fmt.Fprintf(opts.Stdout, "factory-init: %s\n", absProduct)
	if report != "" {
		fmt.Fprintln(opts.Stdout, report)
	}
	fmt.Fprintln(opts.Stdout, "Read what was taken, and commit it with the operator's OK.")
	return nil
}

func runUpdateProduct(opts Options, skillDir string) error {
	absProduct, err := filepath.Abs(opts.Product)
	if err != nil {
		return fmt.Errorf("cannot resolve product folder %q: %w", opts.Product, err)
	}
	if err := validateProductFactory(absProduct); err != nil {
		return err
	}
	if _, err := exec.LookPath("git"); err != nil {
		return errors.New("no git in PATH: the merge is git's")
	}
	if !git.InRepo(absProduct) {
		return fmt.Errorf("%s is not in a git repository. The update changes its files in place: git is what shows the change, and takes it back. Run git init there and commit, then run this again", absProduct)
	}
	dirty, err := git.StatusPorcelainPaths(absProduct, "factory", ".skeleton")
	if err != nil {
		return fmt.Errorf("could not inspect git status of %s: %w", absProduct, err)
	}
	if len(dirty) > 0 {
		return fmt.Errorf("factory/ or .skeleton/ of %s has changes that are not committed: commit them or take them back first, so that the update is one change to read", absProduct)
	}

	prodFactory := filepath.Join(absProduct, "factory")
	templatesDir := filepath.Join(skillDir, "assets", "factory")
	var merged, conflicts, recorded, pending, older []string
	current := 0

	err = filepath.WalkDir(prodFactory, func(ownPath string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || !d.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(prodFactory, ownPath)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		srcPath := filepath.Join(templatesDir, rel)
		if !isRegularFile(srcPath) {
			return nil
		}
		ownBytes, err := os.ReadFile(ownPath)
		if err != nil {
			return err
		}
		if hasConflictMarker(ownBytes) {
			pending = append(pending, "factory/"+relSlash)
			return nil
		}
		srcBytes, err := os.ReadFile(srcPath)
		if err != nil {
			return err
		}
		basePath := filepath.Join(absProduct, ".skeleton", rel)
		if !isRegularFile(basePath) {
			if err := os.MkdirAll(filepath.Dir(basePath), 0o755); err != nil {
				return err
			}
			if err := atomicWriteFile(basePath, srcBytes, 0o644); err != nil {
				return err
			}
			if err := noteSeenBytes(absProduct, relSlash, srcBytes); err != nil {
				return err
			}
			recorded = append(recorded, "factory/"+relSlash)
			return nil
		}
		baseBytes, err := os.ReadFile(basePath)
		if err != nil {
			return err
		}
		if err := noteSeenBytes(absProduct, relSlash, baseBytes); err != nil {
			return err
		}
		if bytes.Equal(baseBytes, srcBytes) {
			current++
			return nil
		}
		if isSeenBytes(absProduct, relSlash, srcBytes) {
			older = append(older, "factory/"+relSlash)
			return nil
		}
		count, merr := opts.MergeFile(ownPath, basePath, srcPath,
			"this product", "the skill, when the product took it", "the skill, now")
		if merr != nil || count < 0 || count >= 128 {
			return fmt.Errorf("factory/%s could not be merged: git merge-file failed", relSlash)
		}
		if err := atomicWriteFile(basePath, srcBytes, 0o644); err != nil {
			return err
		}
		if err := noteSeenBytes(absProduct, relSlash, srcBytes); err != nil {
			return err
		}
		if count > 0 {
			conflicts = append(conflicts, "factory/"+relSlash)
		} else {
			merged = append(merged, "factory/"+relSlash)
		}
		return nil
	})
	if err != nil {
		return err
	}

	fmt.Fprintf(opts.Stdout, "factory-init: %s\n", absProduct)
	fmt.Fprintf(opts.Stdout, "  up to date with the skill: %d file(s)\n", current)
	if len(recorded) > 0 {
		fmt.Fprintf(opts.Stdout, "  seen for the first time, taken as made from the template of now: %s\n", strings.Join(recorded, " "))
	}
	if len(merged) > 0 {
		fmt.Fprintf(opts.Stdout, "  the skill's changes are in: %s. Read what changed, and commit\n", strings.Join(merged, " "))
	}
	if len(conflicts) > 0 {
		fmt.Fprintf(opts.Stdout, "  CONFLICT in: %s. The skill and the product changed the same lines: decide between the markers, remove them, and commit. A round is refused until then\n", strings.Join(conflicts, " "))
	}
	if len(pending) > 0 {
		fmt.Fprintf(opts.Stdout, "  STILL IN CONFLICT: %s. The markers of an earlier update are there: decide between them, remove them, and commit. Nothing was merged into these files\n", strings.Join(pending, " "))
	}
	if len(older) > 0 {
		fmt.Fprintf(opts.Stdout, "  OLDER SKILL for: %s. The product was brought up to a newer template than the one of the skill that runs: nothing was merged into these files. Install the newer skill\n", strings.Join(older, " "))
	}
	if len(conflicts) > 0 || len(pending) > 0 || len(older) > 0 {
		return ErrUpdateIssues
	}
	return nil
}
