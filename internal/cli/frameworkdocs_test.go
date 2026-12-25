package cli

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/naufalraism/aemeath-cli/internal/apidiff"
)

var updateFrameworkDocs = flag.Bool("update-framework-docs", false,
	"rewrite the generated examples in $AEMEATH_FRAMEWORK_DIR/docs/cli from the commands")

// The CLI pages of the documentation live in the framework repository
// (docs/cli). They show what "aemeath new" writes and what each kind of
// "aemeath generate" prints and writes. Those examples are marked in the
// Markdown with a comment,
//
//	<!-- aemeath-cli: <key> -->
//	```lang
//	...
//	```
//
// and this test runs the commands and compares. It fails when a template
// changes and the docs do not, when the docs show a key the commands no
// longer produce, and when an example is not shown at all.
// -update-framework-docs rewrites the blocks. CI checks out the framework's
// main branch and runs it there.
func TestFrameworkDocsShowTheRealOutput(t *testing.T) {
	fw := os.Getenv("AEMEATH_FRAMEWORK_DIR")
	if fw == "" {
		t.Skip("set AEMEATH_FRAMEWORK_DIR to a checkout of github.com/naufalraism/aemeath to run this test")
	}
	want := cliDocExamples(t)

	pages, err := filepath.Glob(filepath.Join(fw, "docs", "cli", "*.md"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("no pages in %s/docs/cli: %v", fw, err)
	}
	shown := map[string]bool{}
	for _, page := range pages {
		src, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		for _, parts := range docExampleRe.FindAllSubmatch(src, -1) {
			key, body := string(parts[1]), string(parts[3])
			if shown[key] {
				t.Errorf("%s: %q is shown twice", filepath.Base(page), key)
			}
			shown[key] = true
			w, ok := want[key]
			switch {
			case !ok:
				t.Errorf("%s: %q is not something the commands produce", filepath.Base(page), key)
			case body != w && !*updateFrameworkDocs:
				t.Errorf("%s: %q differs from what the command produces (run with -update-framework-docs):\n--- docs\n%s--- command\n%s",
					filepath.Base(page), key, body, w)
			}
		}
		if *updateFrameworkDocs {
			updated := docExampleRe.ReplaceAllFunc(src, func(m []byte) []byte {
				parts := docExampleRe.FindSubmatch(m)
				w, ok := want[string(parts[1])]
				if !ok {
					return m
				}
				return []byte(fmt.Sprintf("<!-- aemeath-cli: %s -->\n```%s\n%s```", parts[1], parts[2], w))
			})
			if !bytes.Equal(updated, src) {
				if err := os.WriteFile(page, updated, 0o600); err != nil {
					t.Fatal(err)
				}
				t.Logf("rewrote %s", page)
			}
		}
	}
	for _, key := range sortedKeys(want) {
		if !shown[key] {
			t.Errorf("%q is not shown in docs/cli (add <!-- aemeath-cli: %s --> and a code block)", key, key)
		}
	}
}

// The version table of docs/cli/upgrade.md names the framework versions
// this CLI writes and accepts.
func TestFrameworkDocsNameTheFrameworkVersions(t *testing.T) {
	fw := os.Getenv("AEMEATH_FRAMEWORK_DIR")
	if fw == "" {
		t.Skip("set AEMEATH_FRAMEWORK_DIR to a checkout of github.com/naufalraism/aemeath to run this test")
	}
	src, err := os.ReadFile(filepath.Join(fw, "docs", "cli", "upgrade.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{
		"| Written by `aemeath new` | " + frameworkVersion + " |",
		"| Oldest accepted by `aemeath generate` | " + minFrameworkVersion + " |",
	} {
		if !strings.Contains(string(src), row) {
			t.Errorf("docs/cli/upgrade.md lacks the row %q", row)
		}
	}
}

var docExampleRe = regexp.MustCompile("(?m)^<!-- aemeath-cli: ([^>]+?) -->\n```([a-z]*)\n((?s:.*?))```$")

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// cliDocExamples runs the commands the docs show and returns every example
// by key: "tree <template>" for the files of a new project, "out <command>"
// for what a command prints and "file <command>: <path>" for a file it
// writes.
func cliDocExamples(t *testing.T) map[string]string {
	t.Helper()
	ex := map[string]string{}
	notesUsed := map[string]bool{}

	// A new project of every template. Without go mod tidy, so offline; the
	// fullstack template then lacks web/src/api, which "new" writes after
	// tidy (and "aemeath dev" rewrites), so the tree adds those files.
	for _, tmpl := range []string{"api", "db", "fullstack"} {
		root := newDocProject(t, tmpl)
		extra := map[string]bool{}
		if tmpl == "fullstack" {
			for _, f := range tsFiles {
				extra["web/src/api/"+f] = true
			}
		}
		ex["tree "+tmpl] = projectTree(t, root, extra, notesUsed)
	}

	file := func(root, cmd, path string) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("%s did not write %s: %v", cmd, path, err)
		}
		ex["file "+cmd+": "+path] = string(b)
	}

	for path := range treeNotes {
		if !notesUsed[path] {
			t.Errorf("treeNotes has a note for %s, which no template writes", path)
		}
	}

	// Every kind, in an api project, in the order of the page.
	api := newDocProject(t, "api")
	ex["out generate api Product"] = runInProject(t, api, "generate", "api", "Product")
	file(api, "generate api Product", "handlers/product.go")
	ex["out generate job SendWelcome"] = runInProject(t, api, "generate", "job", "SendWelcome")
	file(api, "generate job SendWelcome", "jobs/sendwelcome.go")
	ex["out generate model Product"] = runInProject(t, api, "generate", "model", "Product")
	file(api, "generate model Product", "models/product.go")
	ex["out generate middleware Audit"] = runInProject(t, api, "generate", "middleware", "Audit")
	file(api, "generate middleware Audit", "middleware/audit.go")
	ex["out generate docker"] = runInProject(t, api, "generate", "docker")
	file(api, "generate docker", "Dockerfile")
	file(api, "generate docker", "docker-compose.yml")

	auth := newDocProject(t, "api")
	ex["out generate api Product --auth"] = runInProject(t, auth, "generate", "api", "Product", "--auth")

	// --db in a db project, which already has the database plugin.
	db := newDocProject(t, "db")
	ex["out generate api Product --db"] = runInProject(t, db, "generate", "api", "Product", "--db")
	file(db, "generate api Product --db", "handlers/product.go")

	// test, for handlers written without their tests.
	tst := newDocProject(t, "api")
	runInProject(t, tst, "generate", "api", "Product", "--no-test")
	ex["out generate test Product"] = runInProject(t, tst, "generate", "test", "Product")

	// What "routes" prints for a small users API, and what "dev" prints
	// when a change removes login, adds a required field and an endpoint
	// (the same change as the README's example).
	var routes bytes.Buffer
	doc := `{"paths":{"/users":{"get":{"summary":"List users"},"post":{"summary":"Create a user"}},` +
		`"/users/{id}":{"get":{"summary":"Get a user","security":[{"bearerAuth":[]}]}}}}`
	if err := printRoutes(&routes, []byte(doc)); err != nil {
		t.Fatal(err)
	}
	ex["out routes"] = trimLines(routes.String())
	before := usersDoc(true, "name")
	after := strings.Replace(usersDoc(false, "name", "phone"), `"paths":{`, `"paths":{"/stats":{"get":{"responses":{"200":{"description":"OK"}}}},`, 1)
	changes, err := apidiff.Compare([]byte(before), []byte(after))
	if err != nil {
		t.Fatal(err)
	}
	ex["out dev summary"] = apidiff.Summary(changes, 15)
	return ex
}

// trimLines drops the spaces tabwriter leaves at the end of lines, which
// Markdown editors remove.
func trimLines(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " ")
	}
	return strings.Join(lines, "\n")
}

// newDocProject runs "aemeath new my-app -t <template> --no-tidy" in a
// temporary directory and returns the project's directory.
func newDocProject(t *testing.T, template string) string {
	t.Helper()
	dir := t.TempDir()
	runInProject(t, dir, "new", "my-app", "-t", template, "--no-tidy")
	return filepath.Join(dir, "my-app")
}

// runInProject runs one command as a user does, from dir, and returns what
// it printed.
func runInProject(t *testing.T, dir string, args ...string) string {
	t.Helper()
	t.Chdir(dir)
	root := newRootCmd()
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs(args)
	if err := root.Execute(); err != nil {
		t.Fatalf("aemeath %s: %v\n%s", strings.Join(args, " "), err, out.String())
	}
	// The docs show the paths as on Linux and macOS; Windows prints
	// handlers\product.go.
	return filepath.ToSlash(out.String())
}

// treeNotes are the comments the docs put beside the files of a new
// project. A note for a file no template writes fails the test.
var treeNotes = map[string]string{
	"main.go":                `app setup; generate adds lines at "// aemeath:plugins" and "// aemeath:handlers"`,
	"main_test.go":           "checks GET / and that unknown paths are 404",
	".env.example":           "copy to .env for development",
	"handlers/task.go":       "list, create, get, update, delete",
	"handlers/task_test.go":  "CRUD, invalid input and paging",
	"models/task.go":         "the GORM model",
	"web/src/api/client.ts":  "generated from the Go routes; do not edit",
	"web/src/api/schemas.ts": "Zod schemas, generated",
	"web/src/api/hooks.ts":   "React Query hooks, generated",
	"web/src/App.tsx":        "the task list, using the hooks",
	"web/vite.config.ts":     "proxies /api to the Go server in development",
	"web/package.json":       "React, Vite, TypeScript, Zod, React Query",
	"README.md":              "how to run it and what to generate next",
}

// projectTree draws the files under root like "tree": directories first,
// then files, each sorted by name without a leading dot. extra adds files
// the project has after steps the test skips; notesUsed collects the notes
// it printed.
func projectTree(t *testing.T, root string, extra, notesUsed map[string]bool) string {
	t.Helper()
	files := map[string]bool{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = true
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for f := range extra {
		files[f] = true
	}
	type node struct {
		children map[string]*node
		file     bool
	}
	top := &node{children: map[string]*node{}}
	for f := range files {
		n := top
		parts := strings.Split(f, "/")
		for i, part := range parts {
			c := n.children[part]
			if c == nil {
				c = &node{children: map[string]*node{}, file: i == len(parts)-1}
				n.children[part] = c
			}
			n = c
		}
	}
	type line struct{ text, note string }
	var lines []line
	var walk func(n *node, prefix, path string)
	walk = func(n *node, prefix, path string) {
		names := make([]string, 0, len(n.children))
		for name := range n.children {
			names = append(names, name)
		}
		slices.SortFunc(names, func(a, b string) int {
			da, db := !n.children[a].file, !n.children[b].file
			if da != db {
				if da {
					return -1
				}
				return 1
			}
			return strings.Compare(strings.ToLower(strings.TrimPrefix(a, ".")), strings.ToLower(strings.TrimPrefix(b, ".")))
		})
		for i, name := range names {
			c := n.children[name]
			branch, next := "├── ", "│   "
			if i == len(names)-1 {
				branch, next = "└── ", "    "
			}
			if c.file {
				if _, ok := treeNotes[path+name]; ok {
					notesUsed[path+name] = true
				}
				lines = append(lines, line{prefix + branch + name, treeNotes[path+name]})
				continue
			}
			lines = append(lines, line{prefix + branch + name + "/", ""})
			walk(c, prefix+next, path+name+"/")
		}
	}
	lines = append(lines, line{"my-app/", ""})
	walk(top, "", "")
	width := 0
	for _, l := range lines {
		if l.note != "" {
			width = max(width, len([]rune(l.text)))
		}
	}
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l.text)
		if l.note != "" {
			b.WriteString(strings.Repeat(" ", width-len([]rune(l.text))+2))
			b.WriteString("# ")
			b.WriteString(l.note)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
