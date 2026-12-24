package telemetrytest

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
)

// Program is the command of the repository, built once for a test binary.
type Program struct {
	// Path is the built file. A round links it in as bin/factory.
	Path string
	sum  [sha256.Size]byte
}

var program struct {
	sync.Once
	built *Program
	dir   string
	err   error
}

// others are the programs of BuildPackage, by their package.
var others struct {
	sync.Mutex
	built map[string]*Program
	dirs  []string
}

// BuildProgram builds the command of the repository, once for each test binary.
// The test binary removes it with RemoveProgram when its tests have run.
func BuildProgram(t testing.TB) *Program {
	t.Helper()
	program.Do(func() { program.built, program.dir, program.err = build("./cmd/factory") })
	if program.err != nil {
		t.Fatal(program.err)
	}
	return program.built
}

// BuildPackage builds another command of the repository, such as one under a
// testdata folder, once for each test binary. RemoveProgram removes it too.
// The package is a path from the root of the repository.
func BuildPackage(t testing.TB, pkg string) *Program {
	t.Helper()
	others.Lock()
	defer others.Unlock()
	if built := others.built[pkg]; built != nil {
		return built
	}
	built, dir, err := build(pkg)
	others.dirs = append(others.dirs, dir)
	if err != nil {
		t.Fatal(err)
	}
	if others.built == nil {
		others.built = map[string]*Program{}
	}
	others.built[pkg] = built
	return built
}

// RemoveProgram removes what BuildProgram and BuildPackage built.
func RemoveProgram() {
	others.Lock()
	defer others.Unlock()
	for _, dir := range append(others.dirs, program.dir) {
		if dir != "" {
			_ = os.RemoveAll(dir)
		}
	}
}

func build(pkg string) (*Program, string, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		if filepath.Dir(root) == root {
			return nil, "", errors.New("no go.mod above the folder of the test")
		}
		root = filepath.Dir(root)
	}
	dir, err := os.MkdirTemp("", "factory-program-")
	if err != nil {
		return nil, "", err
	}
	path := filepath.Join(dir, "factory")
	cmd := exec.Command("go", "build", "-o", path, pkg)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOFLAGS=-mod=readonly", "GOWORK=off", "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, dir, fmt.Errorf("go build %s: %v\n%s", pkg, err, out)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, dir, err
	}
	return &Program{Path: path, sum: sha256.Sum256(content)}, dir, nil
}

// Check reports why a file must not run as the program of a round: it is not
// there, it is the running test binary, or it is not the build just made. A
// test binary never runs as a service.
func (p *Program) Check(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("the program of the round: %w", err)
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	if own, err := os.Stat(self); err == nil && os.SameFile(info, own) {
		return fmt.Errorf("the program of the round %s is the running test binary", path)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("the program of the round: %w", err)
	}
	if sha256.Sum256(content) != p.sum {
		return fmt.Errorf("the program of the round %s is not the build just made", path)
	}
	return nil
}

// Install links the program as bin/factory of a factory folder, checks the
// file that is there, and returns its path.
func (p *Program) Install(t testing.TB, factoryDir string) string {
	t.Helper()
	bin := filepath.Join(factoryDir, "bin", "factory")
	if err := os.MkdirAll(filepath.Dir(bin), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(p.Path, bin); err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}
	if err := p.Check(bin); err != nil {
		t.Fatal(err)
	}
	return bin
}
