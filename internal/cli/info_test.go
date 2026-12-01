package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// info reads the projects "new" writes: template, database, framework and
// the TypeScript files.
func TestInfoDescribesTheProject(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want []string
	}{
		{[]string{"-t", "api"}, []string{"Project        my-app", "  framework    " + frameworkVersion, "  template     api, guessed"}},
		{[]string{"-t", "db", "--database", "postgres"}, []string{"  template     db (postgres)"}},
		{[]string{"-t", "fullstack"}, []string{"  template     fullstack (sqlite)", "  TypeScript   web/src/api (client.ts, hooks.ts)", "Node / npm"}},
	} {
		dir := t.TempDir()
		runInProject(t, dir, append([]string{"new", "my-app", "--no-tidy"}, tc.args...)...)
		root := filepath.Join(dir, "my-app")
		if tc.args[1] == "fullstack" {
			// What "new" writes after go mod tidy, without schemas.ts (--no-zod).
			api := filepath.Join(root, "web", "src", "api")
			_ = os.MkdirAll(api, 0o755)
			_ = os.WriteFile(filepath.Join(api, "client.ts"), nil, 0o644)
			_ = os.WriteFile(filepath.Join(api, "hooks.ts"), nil, 0o644)
		}
		var out bytes.Buffer
		if err := collectInfo(context.Background(), root).print(&out); err != nil {
			t.Fatal(err)
		}
		for _, w := range append(tc.want, "Aemeath CLI", "  tested with  framework "+frameworkVersion+" (accepts "+minFrameworkVersion+" and later)", "Go             go1.") {
			if !strings.Contains(out.String(), w) {
				t.Errorf("%v: info lacks %q:\n%s", tc.args, w, out.String())
			}
		}
	}
}

func TestInfoOutsideAProjectAndVersion(t *testing.T) {
	var out bytes.Buffer
	if err := collectInfo(context.Background(), t.TempDir()).print(&out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "Project        none (no go.mod in this folder)") {
		t.Errorf("outside a project:\n%s", out.String())
	}
	for _, args := range [][]string{{"version"}, {"--version"}, {"-v"}} {
		root := newRootCmd()
		var b bytes.Buffer
		root.SetOut(&b)
		root.SetArgs(args)
		if err := root.Execute(); err != nil || b.String() != "aemeath version "+resolveVersion()+"\n" {
			t.Errorf("%v: %q, %v", args, b.String(), err)
		}
	}
}
