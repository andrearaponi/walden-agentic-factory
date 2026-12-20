// Package exectest exercises the foreground process adapters with real children.
package exectest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// CheckOwner rejects a cosmetic import with the original wait loop still in place.
func CheckOwner(t *testing.T, adapter string) {
	file, err := parser.ParseFile(token.NewFileSet(), "telemetry.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var calls int
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		ast.Inspect(fn, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "Kill", "Pipe", "SetReadDeadline", "LimitReader", "Wait":
				t.Errorf("%s retains %s", fn.Name, sel.Sel)
			case "Run":
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "boundedexec" && fn.Name.Name == adapter {
					calls++
				}
			}
			return true
		})
	}
	if calls != 1 {
		t.Errorf("%s calls boundedexec.Run %d times", adapter, calls)
	}
}
