package assistantbrowser

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var testSeamFields = []string{"network", "testCertificatePin"}

var testSeamLiteralTypes = []string{"Config", "LaunchSpec"}

var allowedTestSeamWrites = map[string]int{
	"action_run.go (*actionRun).execute actionOutput{network:}":      1,
	"manager.go (Config).launchSpec LaunchSpec{testCertificatePin:}": 1,
	"observations.go (*observations).addNetworkError o.network =":    2,
	"observations.go (*observations).takeNetworkErrors o.network =":  1,
	"proxy.go startProxy Proxy{network:}":                            1,
}

func testSeamWrites(name string, file *ast.File) []string {
	var sites []string
	for _, decl := range file.Decls {
		owner := "package"
		if fn, ok := decl.(*ast.FuncDecl); ok {
			owner = fn.Name.Name
			if fn.Recv != nil && len(fn.Recv.List) == 1 {
				owner = "(" + types.ExprString(fn.Recv.List[0].Type) + ")." + owner
			}
		}
		ast.Inspect(decl, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.AssignStmt:
				for _, lhs := range node.Lhs {
					if field, ok := testSeamSelector(lhs); ok {
						sites = append(sites, name+" "+owner+" "+types.ExprString(lhs.(*ast.SelectorExpr).X)+"."+field+" =")
					}
				}
			case *ast.UnaryExpr:
				if field, ok := testSeamSelector(node.X); node.Op == token.AND && ok {
					sites = append(sites, name+" "+owner+" &"+types.ExprString(node.X.(*ast.SelectorExpr).X)+"."+field)
				}
			case *ast.CompositeLit:
				sites = append(sites, testSeamLiteralWrites(name, owner, node)...)
			}
			return true
		})
	}
	return sites
}

func testSeamSelector(expr ast.Expr) (string, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok || !slices.Contains(testSeamFields, selector.Sel.Name) {
		return "", false
	}
	return selector.Sel.Name, true
}

func testSeamLiteralWrites(name, owner string, lit *ast.CompositeLit) []string {
	typeName := "{}"
	if lit.Type != nil {
		typeName = types.ExprString(lit.Type)
	}
	var sites []string
	for _, element := range lit.Elts {
		pair, ok := element.(*ast.KeyValueExpr)
		if !ok {
			if slices.Contains(testSeamLiteralTypes, typeName) {
				sites = append(sites, name+" "+owner+" "+typeName+"{unkeyed}")
			}
			return sites
		}
		key, ok := pair.Key.(*ast.Ident)
		if ok && slices.Contains(testSeamFields, key.Name) {
			sites = append(sites, name+" "+owner+" "+typeName+"{"+key.Name+":}")
		}
	}
	return sites
}

func unexpectedTestSeamWrites(sites []string, allowed map[string]int) []string {
	counts := map[string]int{}
	for _, site := range sites {
		counts[site]++
	}
	var unexpected []string
	for _, site := range slices.Sorted(maps.Keys(counts)) {
		if counts[site] > allowed[site] {
			unexpected = append(unexpected, site)
		}
	}
	return unexpected
}

func parseTestSeamSource(t *testing.T, name, source string) []string {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, source, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	return testSeamWrites(name, file)
}

func TestTestSeamWritesFindsEveryWriteForm(t *testing.T) {
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"setter", "package x\nfunc SetNetwork(c *Config, n proxyNetwork) { c.network = n }\n", []string{"x.go SetNetwork c.network ="}},
		{"pin setter", "package x\nfunc (c *Config) Pin(p string) { c.testCertificatePin = p }\n", []string{"x.go (*Config).Pin c.testCertificatePin ="}},
		{"tuple", "package x\nfunc f(c *Config) { c.network, c.testCertificatePin = proxyNetwork{}, \"\" }\n", []string{"x.go f c.network =", "x.go f c.testCertificatePin ="}},
		{"keyed literal", "package x\nfunc f() Config { return Config{network: proxyNetwork{}} }\n", []string{"x.go f Config{network:}"}},
		{"launch spec pin", "package x\nfunc f() LaunchSpec { return LaunchSpec{testCertificatePin: \"p\"} }\n", []string{"x.go f LaunchSpec{testCertificatePin:}"}},
		{"unkeyed literal", "package x\nfunc f() Config { return Config{a, b} }\n", []string{"x.go f Config{unkeyed}"}},
		{"address", "package x\nfunc f(c *Config) { g(&c.network) }\n", []string{"x.go f &c.network"}},
		{"package var", "package x\nvar v = Config{testCertificatePin: \"p\"}\n", []string{"x.go package Config{testCertificatePin:}"}},
		{"read only", "package x\nfunc f(c Config) string { return c.testCertificatePin }\n", nil},
		{"other field", "package x\nfunc f(c *Config) { c.ChromiumPath = \"p\" }\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parseTestSeamSource(t, "x.go", tc.source)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("testSeamWrites = %q, want %q", got, tc.want)
			}
			if unexpected := unexpectedTestSeamWrites(got, allowedTestSeamWrites); !slices.Equal(unexpected, got) {
				t.Fatalf("unexpectedTestSeamWrites = %q, want %q", unexpected, got)
			}
		})
	}
}

func TestUnexpectedTestSeamWritesCountsEachSite(t *testing.T) {
	site := "x.go f c.network ="
	if got := unexpectedTestSeamWrites([]string{site}, map[string]int{site: 1}); len(got) != 0 {
		t.Fatalf("an allowed site was reported: %q", got)
	}
	if got := unexpectedTestSeamWrites([]string{site, site}, map[string]int{site: 1}); !slices.Equal(got, []string{site}) {
		t.Fatalf("a second write at an allowed site was not reported: %q", got)
	}
}

func TestOnlyTheTaggedSeamWritesTheTestNetworkOrPin(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var sites []string
	var parsed int
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") || name == "realchromium_seam.go" {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(".", name), nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		parsed++
		sites = append(sites, testSeamWrites(name, file)...)
	}
	if parsed == 0 {
		t.Fatal("no package file was parsed")
	}
	for _, site := range unexpectedTestSeamWrites(sites, allowedTestSeamWrites) {
		t.Errorf("unexpected write of a test-only field: %s", site)
	}
}
