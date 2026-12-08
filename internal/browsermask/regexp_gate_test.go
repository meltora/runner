package browsermask

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
)

func TestNoRegexpIsBuiltFromAValue(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fixed := 0
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if pkg, ok := selector.X.(*ast.Ident); ok && pkg.Name == "regexp" {
				if selector.Sel.Name != "MustCompile" {
					t.Errorf("%s uses regexp.%s", name, selector.Sel.Name)
				}
			}
			return true
		})
		for _, decl := range file.Decls {
			ast.Inspect(decl, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if pkg, ok := selector.X.(*ast.Ident); !ok || pkg.Name != "regexp" {
					return true
				}
				generic, isVar := decl.(*ast.GenDecl)
				if !isVar || generic.Tok != token.VAR || len(call.Args) != 1 {
					t.Errorf("%s compiles a regexp outside a package variable", name)
					return true
				}
				if literal, ok := call.Args[0].(*ast.BasicLit); !ok || literal.Kind != token.STRING {
					t.Errorf("%s compiles a regexp from a non-literal", name)
				}
				fixed++
				return true
			})
		}
	}
	if fixed != 1 {
		t.Fatalf("found %d fixed regexps, want only the access token pattern", fixed)
	}
}
