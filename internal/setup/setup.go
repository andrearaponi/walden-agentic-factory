// Package setup implements `factory init`: creating and refreshing round
// folders, managing product factory folders, three-way merging skill template
// updates, refusing retired-script references, and adopting files from rounds.
package setup

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/andrearaponi/walden-agentic-factory/internal/git"
	"github.com/andrearaponi/walden-agentic-factory/internal/view"
)

// Mode selects which operation `factory init` executes.
type Mode int

const (
	ModeRound Mode = iota
	ModeNewProduct
	ModeTake
	ModeUpdateProduct
)

// ErrUpdateIssues signals that --update-product printed its full summary on
// Stdout and must exit 1 (conflicts, pending conflicts, or older skill).
var ErrUpdateIssues = errors.New("product update needs action")

// Options configures a Run of `factory init`.
type Options struct {
	Mode           Mode
	Dir            string   // positional <factory-dir> (ModeRound)
	Name           string   // --name
	Prefix         string   // --prefix (without trailing hyphen)
	UpdateScripts  bool     // --update-scripts
	Product        string   // --product, --new-product, or --update-product
	AsItIs         bool     // --as-it-is
	WithOpenRounds bool     // --with-open-rounds
	From           string   // --from
	Take           []string // --take (in order given)
	TakeUpdate     bool     // --update
	Skill          string   // --skill (empty: derive from Executable)

	Stdout io.Writer
	Stderr io.Writer

	// Optional seams (nil/empty defaults to OS/production implementations).
	Executable  string                                                                  // empty: os.Executable()
	Now         func() time.Time                                                        // nil: time.Now
	Zone        *time.Location                                                          // nil: view.MachineZone()
	Home        string                                                                  // empty: os.Getenv("HOME")
	MergeFile   func(own, base, src, labelOwn, labelBase, labelSrc string) (int, error) // nil: git.MergeFile
	BeforeWrite func(destPath string) error                                             // nil in production; adoption rollback seam
}

// Run executes `factory init` according to opts.
func Run(opts Options) error {
	if opts.Stdout == nil {
		opts.Stdout = io.Discard
	}
	if opts.Stderr == nil {
		opts.Stderr = io.Discard
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Zone == nil {
		opts.Zone = view.MachineZone()
	}
	if opts.MergeFile == nil {
		opts.MergeFile = git.MergeFile
	}
	if opts.Executable == "" {
		exe, err := os.Executable()
		if err != nil {
			return fmt.Errorf("cannot locate running executable: %w", err)
		}
		opts.Executable = exe
	}
	skillDir, err := ResolveSkill(opts.Skill, opts.Executable)
	if err != nil {
		return err
	}
	switch opts.Mode {
	case ModeRound:
		return runRound(opts, skillDir)
	case ModeNewProduct:
		return runNewProduct(opts, skillDir)
	case ModeTake:
		return runTake(opts, skillDir)
	case ModeUpdateProduct:
		return runUpdateProduct(opts, skillDir)
	default:
		return fmt.Errorf("unknown init mode %d", opts.Mode)
	}
}

// ResolveSkill locates the skill folder holding assets/factory.
// When skillFlag is non-empty, only that folder is checked. Otherwise it checks
// the parent of executable's directory, falling back to the symlink-resolved
// executable's parent's parent.
func ResolveSkill(skillFlag, executable string) (string, error) {
	if skillFlag != "" {
		abs, err := filepath.Abs(skillFlag)
		if err != nil {
			return "", fmt.Errorf("cannot resolve skill folder %q: %w", skillFlag, err)
		}
		if hasTemplatesDir(abs) {
			return abs, nil
		}
		return "", fmt.Errorf("%s has no assets/factory directory: pass --skill <dir> pointing to the skill folder", abs)
	}
	if executable == "" {
		var err error
		executable, err = os.Executable()
		if err != nil {
			return "", fmt.Errorf("cannot locate skill folder (pass --skill <dir>): %w", err)
		}
	}
	absExe, err := filepath.Abs(executable)
	if err != nil {
		absExe = executable
	}
	cand1 := filepath.Dir(filepath.Dir(absExe))
	if hasTemplatesDir(cand1) {
		return cand1, nil
	}
	checked := []string{cand1}
	if realExe, err := filepath.EvalSymlinks(absExe); err == nil {
		cand2 := filepath.Dir(filepath.Dir(realExe))
		if cand2 != cand1 {
			if hasTemplatesDir(cand2) {
				return cand2, nil
			}
			checked = append(checked, cand2)
		}
	}
	return "", fmt.Errorf("skill folder not found (checked %s for assets/factory): pass --skill <dir>", strings.Join(checked, ", "))
}

func hasTemplatesDir(skillDir string) bool {
	info, err := os.Stat(filepath.Join(skillDir, "assets", "factory"))
	return err == nil && info.IsDir()
}

// ValidPrefix reports whether prefix is empty or matches ASCII [a-z][a-z0-9-]*,
// does not end with '-', and has length <= 12.
func ValidPrefix(prefix string) bool {
	if prefix == "" {
		return true
	}
	if len(prefix) > 12 {
		return false
	}
	if prefix[0] < 'a' || prefix[0] > 'z' {
		return false
	}
	if prefix[len(prefix)-1] == '-' {
		return false
	}
	for i := 0; i < len(prefix); i++ {
		c := prefix[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if !isLower && !isDigit && c != '-' {
			return false
		}
	}
	return true
}

// ValidRoundName reports whether name contains no newline or tab character.
func ValidRoundName(name string) bool {
	return !strings.ContainsAny(name, "\n\t")
}

// isBinary reports whether data contains any NUL byte.
func isBinary(data []byte) bool {
	return bytes.IndexByte(data, 0) >= 0
}

// hasConflictMarker reports whether non-binary data contains a line matching
// `^(<<<<<<<|>>>>>>>)( |$)` or `^=======$`.
func hasConflictMarker(data []byte) bool {
	if isBinary(data) {
		return false
	}
	for _, line := range bytes.Split(data, []byte("\n")) {
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		if bytes.Equal(line, []byte("=======")) {
			return true
		}
		if (bytes.HasPrefix(line, []byte("<<<<<<<")) || bytes.HasPrefix(line, []byte(">>>>>>>"))) &&
			(len(line) == 7 || line[7] == ' ') {
			return true
		}
	}
	return false
}

// gitBlobHash computes the 40-char lowercase hex SHA-1 git blob object ID of data.
func gitBlobHash(data []byte) string {
	h := sha1.New()
	fmt.Fprintf(h, "blob %d\x00", len(data))
	_, _ = h.Write(data)
	return hex.EncodeToString(h.Sum(nil))
}

// atomicWriteFile writes data to dst via a same-directory temp file and rename.
func atomicWriteFile(dst string, data []byte, mode fs.FileMode) error {
	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".factory-init.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// copyExecutable copies the resolved regular executable at srcExe atomically
// into dst with mode 0o755.
func copyExecutable(srcExe, dst string) error {
	realSrc, err := filepath.EvalSymlinks(srcExe)
	if err != nil {
		return fmt.Errorf("cannot resolve executable %s: %w", srcExe, err)
	}
	info, err := os.Stat(realSrc)
	if err != nil {
		return fmt.Errorf("cannot stat executable %s: %w", realSrc, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("executable %s is not a regular file", realSrc)
	}
	in, err := os.Open(realSrc)
	if err != nil {
		return fmt.Errorf("cannot open executable %s: %w", realSrc, err)
	}
	defer in.Close()

	dir := filepath.Dir(dst)
	tmp, err := os.CreateTemp(dir, ".factory-init.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// resolveRealOrAncestor resolves symlinks on the deepest existing ancestor of
// path and rejoins the remaining non-existent path components.
func resolveRealOrAncestor(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	cur := abs
	var tail []string
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			if len(tail) == 0 {
				return real
			}
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, real)
			for i := len(tail) - 1; i >= 0; i-- {
				parts = append(parts, tail[i])
			}
			return filepath.Join(parts...)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
	}
}

// isSameOrInside reports whether child resolves to parent or inside parent.
func isSameOrInside(child, parent string) bool {
	rc := resolveRealOrAncestor(child)
	rp := resolveRealOrAncestor(parent)
	if rc == rp {
		return true
	}
	sep := string(filepath.Separator)
	if strings.HasSuffix(rp, sep) {
		return strings.HasPrefix(rc, rp)
	}
	return strings.HasPrefix(rc, rp+sep)
}

// validateProductFactory verifies that <absProduct>/factory is an existing
// non-symlink directory and contains no symlinks at any depth.
func validateProductFactory(absProduct string) error {
	factoryDir := filepath.Join(absProduct, "factory")
	info, err := os.Lstat(factoryDir)
	if err != nil {
		return fmt.Errorf("%s is not the factory of a product: it has no factory/. --new-product makes one", absProduct)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s/factory is a link, or has a link in it: the files of a product are files, so that what is checked is what a round gets", absProduct)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not the factory of a product: it has no factory/. --new-product makes one", absProduct)
	}
	var foundLink bool
	err = filepath.WalkDir(factoryDir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.Type()&os.ModeSymlink != 0 {
			foundLink = true
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("%s/factory could not be read: %w", absProduct, err)
	}
	if foundLink {
		return fmt.Errorf("%s/factory is a link, or has a link in it: the files of a product are files, so that what is checked is what a round gets", absProduct)
	}
	return nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
