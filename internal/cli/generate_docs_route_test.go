package cli

import (
	"io"
	"path/filepath"
	"strings"
	"testing"
)

// The routes of a resource "Doc" are at /docs, where main.go has the API docs:
// the server panicked at startup.
func TestGenerateDocNeedsAPrefix(t *testing.T) {
	dir := t.TempDir()
	main := "package main\n\nimport \"github.com/naufalraism/aemeath\"\n\nfunc main() {\n\tapp := aemeath.New()\n\t// aemeath:handlers\n\tapp.EnableDocs(aemeath.Info{})\n\tapp.Listen(\":3000\")\n}\n"
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
	write(t, dir, "main.go", main)
	err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Doc"})
	if err == nil || !strings.Contains(err.Error(), "--prefix /api") || fileExists(filepath.Join(dir, "handlers", "doc.go")) {
		t.Errorf("%v", err)
	}
	if err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Doc", Prefix: "/api"}); err != nil {
		t.Errorf("with a prefix: %v", err)
	}
	write(t, dir, "main.go", strings.Replace(main, "app.EnableDocs", "// app.EnableDocs", 1))
	if err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Doc", Force: true}); err != nil {
		t.Errorf("without the API docs: %v", err)
	}
}
