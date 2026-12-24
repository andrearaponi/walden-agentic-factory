package closetest

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/andrearaponi/walden-agentic-factory/"

// The places that make an HTTP client or request, post a payload, or call or
// hand over the function of one export or of the export loop, and the callers
// of the four functions that start a team or the service: how many in each
// file. The methods of an export context send only inside an export, so what
// makes such a context counts too.
var places = map[string]int{
	// Outside internal/telemetry: the export command, which close runs as a
	// program, the daemon and the service.
	"internal/cli/telemetry.go":        1,
	"internal/cli/telemetry_daemon.go": 1,
	"internal/serve/run.go":            1,
	// The machinery that those three use.
	"internal/telemetry/transport.go":        2,
	"internal/telemetry/export.go":           9,
	"internal/telemetry/otlp.go":             1,
	"internal/telemetry/commits/commits.go":  1,
	"internal/telemetry/lifecycle/events.go": 2,
	"internal/telemetry/lifecycle/daemon.go": 1,
	// agents up and agents add, serve --detach and serve.
	"internal/cli/agents.go": 2,
	"internal/cli/serve.go":  2,
}

// watched are the functions whose callers are places, by package.
var watched = map[string][]string{
	"net/http":                              {"NewRequest", "NewRequestWithContext", "Get", "Post", "PostForm", "Head", "DefaultClient", "DefaultTransport"},
	module + "internal/telemetry":           {"Post", "PostRecords", "ExportPass", "ExportRoots"},
	module + "internal/telemetry/lifecycle": {"RunLoop"},
	module + "internal/agents":              {"Up", "Add"},
	module + "internal/serve":               {"StartDetached", "Run"},
}

// testSupport are packages that only tests use. They count as tests.
var testSupport = []string{"internal/telemetry/telemetrytest", "internal/closing/statetest"}

// sources reads every Go file of the repository that is not a test.
func sources(t *testing.T) map[string]string {
	t.Helper()
	root := filepath.Join("..", "..", "..")
	all := map[string]string{}
	err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if base := entry.Name(); name != root && (base == "testdata" || strings.HasPrefix(base, ".")) {
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, name)
		all[filepath.ToSlash(relative)] = string(content)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < len(places) {
		t.Fatalf("%d files of source", len(all))
	}
	return all
}

// found counts the places of the files and reports an import of test support
// by a file that is not test support.
func found(t *testing.T, files map[string]string) (map[string]int, []string) {
	t.Helper()
	counts, wrong := map[string]int{}, []string{}
	for name, content := range files {
		file, err := parser.ParseFile(token.NewFileSet(), name, content, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		home := path.Dir(name)
		imports := map[string]string{}
		for _, spec := range file.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			local := path.Base(imported)
			if spec.Name != nil {
				local = spec.Name.Name
			}
			imports[local] = imported
			if slices.Contains(testSupport, strings.TrimPrefix(imported, module)) && !slices.Contains(testSupport, home) {
				wrong = append(wrong, name+" imports "+imported)
			}
		}
		if slices.Contains(testSupport, home) {
			continue
		}
		if count := countPlaces(file, imports, watched[module+home]); count > 0 {
			counts[name] = count
		}
	}
	return counts, wrong
}

// countPlaces counts the places of one file. own are the watched functions of
// the package of the file, which it calls without a package name.
func countPlaces(file *ast.File, imports map[string]string, own []string) int {
	count := 0
	// makes reports whether making a value of the type is a place: an HTTP
	// client, or the context that a source sends through.
	makes := func(expr ast.Expr) bool {
		switch expr := expr.(type) {
		case *ast.Ident:
			// Without a package name, only in the package of the context.
			return expr.Name == "ExportContext" && slices.Contains(own, "ExportPass")
		case *ast.SelectorExpr:
			from, ok := expr.X.(*ast.Ident)
			if !ok {
				return false
			}
			switch imports[from.Name] {
			case "net/http":
				return expr.Sel.Name == "Client"
			case module + "internal/telemetry":
				return expr.Sel.Name == "ExportContext"
			}
		}
		return false
	}
	var visit func(node ast.Node) bool
	walk := func(node ast.Node) {
		if node != nil {
			ast.Inspect(node, visit)
		}
	}
	visit = func(node ast.Node) bool {
		switch node := node.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.SelectorExpr:
			if from, ok := node.X.(*ast.Ident); ok && slices.Contains(watched[imports[from.Name]], node.Sel.Name) {
				count++
			}
			walk(node.X)
			return false
		case *ast.CompositeLit:
			if makes(node.Type) {
				count++
			}
		case *ast.CallExpr:
			if name, ok := node.Fun.(*ast.Ident); ok && name.Name == "new" && len(node.Args) == 1 && makes(node.Args[0]) {
				count++
			}
		case *ast.FuncDecl:
			if node.Recv != nil {
				walk(node.Recv)
			}
			walk(node.Type)
			if node.Body != nil {
				walk(node.Body)
			}
			return false
		case *ast.Field:
			walk(node.Type)
			return false
		case *ast.KeyValueExpr:
			if _, ok := node.Key.(*ast.Ident); !ok {
				walk(node.Key)
			}
			walk(node.Value)
			return false
		case *ast.Ident:
			if slices.Contains(own, node.Name) {
				count++
			}
		}
		return true
	}
	walk(file)
	return count
}

// differences names each file whose places are not those of the test.
func differences(counts map[string]int) []string {
	all := map[string]bool{}
	for name := range counts {
		all[name] = true
	}
	for name := range places {
		all[name] = true
	}
	var out []string
	for name := range all {
		if counts[name] != places[name] {
			out = append(out, fmt.Sprintf("%s: %d places, not %d", name, counts[name], places[name]))
		}
	}
	slices.Sort(out)
	return out
}

func TestLaunchSafetyR3AC13(t *testing.T) {
	files := sources(t)
	counts, wrong := found(t, files)
	for _, text := range append(differences(counts), wrong...) {
		t.Error(text)
	}

	// A copy with one more caller in a place is found, and names the file.
	added := map[string]string{
		"internal/cli/telemetry.go":              "var _ = telemetry.ExportPass",
		"internal/cli/telemetry_daemon.go":       "var _ = lifecycle.RunLoop",
		"internal/serve/run.go":                  "var _ = lifecycle.RunLoop",
		"internal/telemetry/transport.go":        "var _ = http.Client{}",
		"internal/telemetry/export.go":           "var _ = Post",
		"internal/telemetry/otlp.go":             "var _ = PostRecords",
		"internal/telemetry/commits/commits.go":  "var _ = telemetry.Post",
		"internal/telemetry/lifecycle/events.go": "var _ = telemetry.PostRecords",
		"internal/telemetry/lifecycle/daemon.go": "var _ = telemetry.ExportPass",
		"internal/cli/agents.go":                 "var _ = agents.Up",
		"internal/cli/serve.go":                  "var _ = serve.StartDetached",
		// Second callers in files that had none.
		"internal/cli/second_export.go": "package cli\n\nimport \"" + module + "internal/telemetry\"\n\nvar _ = telemetry.ExportPass",
		"internal/closing/second.go":    "package closing\n\nimport \"net/http\"\n\nvar _, _ = http.NewRequest(\"POST\", \"\", nil)",
		"internal/closing/pass.go":      "package closing\n\nimport \"" + module + "internal/telemetry\"\n\nvar _ = &telemetry.ExportContext{}",
		"internal/closing/start.go":     "package closing\n\nimport \"" + module + "internal/agents\"\n\nvar _ = agents.Add",
		"internal/serve/second.go":      "package serve\n\nvar _ = Run",
	}
	if len(added) <= len(places) {
		t.Fatal("not every place has a copy")
	}
	for name := range places {
		if added[name] == "" {
			t.Fatalf("no copy for %s", name)
		}
	}
	for name, caller := range added {
		copied := maps.Clone(files)
		copied[name] += "\n" + caller + "\n"
		counts, _ := found(t, copied)
		got := differences(counts)
		want := fmt.Sprintf("%s: %d places, not %d", name, places[name]+1, places[name])
		if !slices.Equal(got, []string{want}) {
			t.Errorf("%s with %q: %q", name, caller, got)
		}
	}

	// And so is test support that the product starts to import.
	copied := maps.Clone(files)
	copied["internal/cli/uses.go"] = "package cli\n\nimport _ \"" + module + "internal/telemetry/telemetrytest\"\n"
	if _, wrong := found(t, copied); len(wrong) != 1 || !strings.HasPrefix(wrong[0], "internal/cli/uses.go ") {
		t.Errorf("the import of test support by the product is not found: %q", wrong)
	}
}
