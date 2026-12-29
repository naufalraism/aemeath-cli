package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"
	"testing"
)

// What --wire leaves in main.go has every import it uses and none it does
// not: one of either, and the project does not compile.
func TestTheWiredMainImportsWhatItUses(t *testing.T) {
	for _, database := range []string{"sqlite", "postgres", "mysql", ""} {
		dir := t.TempDir()
		write(t, dir, "go.mod", "module example.com/x\n\ngo 1.27\n")
		write(t, dir, "main.go", "package main\n\nimport \"github.com/naufalraism/aemeath\"\n\nfunc main() {\n\tapp := aemeath.New()\n\t// "+markerPlugins+"\n\t// "+markerHandlers+"\n\t_ = app\n}\n")
		var out strings.Builder
		if err := generateResource(&out, resourceOpts{Root: dir, Name: "Note", DB: database != "", Database: database}); err != nil {
			t.Fatal(err)
		}
		src := read(t, dir, "main.go")
		f, err := parser.ParseFile(token.NewFileSet(), "main.go", src, 0)
		if err != nil {
			t.Fatalf("%s: %v\n%s", database, err, src)
		}
		imported := map[string]bool{}
		for _, i := range f.Imports {
			p, _ := strconv.Unquote(i.Path.Value)
			name := path.Base(p)
			if i.Name != nil {
				name = i.Name.Name
			}
			imported[name] = false
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok && x.Obj == nil {
					if _, known := imported[x.Name]; !known {
						t.Errorf("%s: %s is not imported\n%s", database, x.Name, src)
					}
					imported[x.Name] = true
				}
			}
			return true
		})
		for name, used := range imported {
			if !used {
				t.Errorf("%s: %s is imported and not used\n%s", database, name, src)
			}
		}
		if database != "" && !strings.Contains(src, database+".Open(") {
			t.Errorf("%s is not opened:\n%s", database, src)
		}
	}
}

func TestOrderOfVersions(t *testing.T) {
	order := []string{"v0.9.9", "v0.10.0-rc.1", "v0.10.0", "v0.10.1-0.20260101000000-abcdefabcdef", "v0.10.1", "v1.0.0"}
	for i, a := range order {
		for j, b := range order {
			if got, want := versionLess(a, b), i < j; got != want {
				t.Errorf("versionLess(%s, %s) = %v", a, b, got)
			}
		}
	}
	if versionLess("v1.2.3+local", "v1.2.3") || versionLess("v1.2.3", "v1.2.3+local") {
		t.Error("the build part counts")
	}
	if !versionLess("v1.2.3+a", "v1.2.4+b") {
		t.Error("the patch before the build part does not count")
	}
}

func TestInfoAtTheEdges(t *testing.T) {
	show := func(i projectInfo) string {
		var b strings.Builder
		if err := i.print(&b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	plain := show(projectInfo{HasProject: true, Module: "x", Framework: "v0.37.0", Go: "go1.27.5"})
	for _, no := range []string{"replaced", "TypeScript", "Node", "not found", "not required"} {
		if strings.Contains(plain, no) {
			t.Errorf("%q in\n%s", no, plain)
		}
	}
	full := show(projectInfo{HasProject: true, Module: "x", Replaced: true, TSDir: "web", TSFiles: []string{"client.ts", "schemas.ts"}, NodeExpected: true, NPM: "11.0.0"})
	for _, yes := range []string{"not required in go.mod (replaced by a local checkout)", "web (client.ts, schemas.ts)", "node not found / 11.0.0", "not found in PATH"} {
		if !strings.Contains(full, yes) {
			t.Errorf("no %q in\n%s", yes, full)
		}
	}
	if none := show(projectInfo{Go: "go1.27.5", Module: "x"}); !strings.Contains(none, "none (no go.mod") || strings.Contains(none, "framework  ") {
		t.Errorf("without a project:\n%s", none)
	}
}
