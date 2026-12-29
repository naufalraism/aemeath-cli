package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// In a fullstack project the browser reaches Go through Vite, which forwards
// /api only. The README told to generate routes outside it: Vite answered them
// with a page, and the client said "Invalid JSON response".
func TestGenerateInAProjectWithAFrontend(t *testing.T) {
	config, err := templateFS.ReadFile("templates/web/vite.config.ts")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
	write(t, dir, "main.go", "package main\n\nfunc main() {}\n")
	if err := os.MkdirAll(filepath.Join(dir, "web"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "web/vite.config.ts", string(config))
	warned := func(name, prefix string, noWire bool) bool {
		t.Helper()
		var out strings.Builder
		if err := generateResource(&out, resourceOpts{Root: dir, Name: name, Prefix: prefix, NoWire: noWire, Force: true}); err != nil {
			t.Fatal(err)
		}
		return strings.Contains(out.String(), "cannot reach "+prefix+"/products")
	}
	if !warned("Product", "", false) || !warned("Product", "", true) || !warned("Product", "/v1", false) {
		t.Error("nothing said that the React app cannot reach the routes")
	}
	if warned("Product", "/api", false) || warned("Product", "/api/v1", true) {
		t.Error("a warning for routes that Vite forwards")
	}
	write(t, dir, "web/vite.config.ts", strings.Replace(string(config), `"/api": forward`, `"/products": forward`, 1))
	if warned("Product", "", false) {
		t.Error("a warning although vite.config.ts forwards the path")
	}

	// The built app has its scripts in /assets.
	if err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Asset"}); err == nil || !strings.Contains(err.Error(), "--prefix /api") || fileExists(filepath.Join(dir, "handlers", "asset.go")) {
		t.Errorf("routes at /assets: %v", err)
	}
	if err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Asset", Prefix: "/api"}); err != nil {
		t.Error(err)
	}
	if err := os.RemoveAll(filepath.Join(dir, "web")); err != nil {
		t.Fatal(err)
	}
	if err := generateResource(io.Discard, resourceOpts{Root: dir, Name: "Asset", Force: true}); err != nil || warned("Product", "", false) {
		t.Errorf("without a frontend: %v", err)
	}

	for _, web := range []bool{true, false} {
		readme, err := render("readme.md.tmpl", projectData{Web: web, DB: true, Database: dbSQLite})
		if err != nil {
			t.Fatal(err)
		}
		for line := range strings.Lines(string(readme)) {
			if strings.Contains(line, "generate api") && strings.Contains(line, "--prefix /api") != web {
				t.Errorf("web %v: %s", web, line)
			}
		}
	}
}
