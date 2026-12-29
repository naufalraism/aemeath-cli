package cli

import (
	"go/parser"
	"go/token"
	"testing"
)

// What code added to main() would call by the name of the package.
func TestNameTaken(t *testing.T) {
	im := importSpec{Path: "example.com/x/handlers"}
	for code, want := range map[string]bool{
		`func main() {}`: false,
		`func main() { handlers := 1; _ = handlers }`:                     true,
		`func main() { a, handlers := 1, 2; _, _ = a, handlers }`:         true,
		`func main() { var handlers int; _ = handlers }`:                  true,
		`func main() { if handlers := 1; handlers > 0 {} }`:               true,
		"const handlers = 1\nfunc main() {}":                              true,
		"type handlers int\nfunc main() {}":                               true,
		"func handlers() {}\nfunc main() {}":                              true,
		"type T int\nfunc (T) handlers() {}\nfunc main() {}":              false, // called as x.handlers
		"func other() { handlers := 1; _ = handlers }\nfunc main() {}":    false,
		"type T struct{ handlers int }\nfunc main() { _ = T{}.handlers }": false,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "main.go", "package main\n\n"+code+"\n", 0)
		if err != nil {
			t.Fatal(err)
		}
		if why := nameTaken(file, im); (why != "") != want {
			t.Errorf("%s: %q", code, why)
		}
	}
}
