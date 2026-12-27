package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	"github.com/spf13/cobra"
)

// TestGeneratedProjectsBuild creates a project from every template and
// database, runs the generators in it, and compiles, vets and tests the
// result against a real checkout of the framework. The other tests only look
// at the text of the generated files; this one is the only proof that the
// text is a program.
//
// It needs the framework's source, so it only runs when AEMEATH_FRAMEWORK_DIR
// is the full path of a checkout:
//
//	AEMEATH_FRAMEWORK_DIR=/full/path/to/aemeath go test ./internal/cli -run TestGeneratedProjectsBuild -v
//
// AEMEATH_TEST_POSTGRES_URL and AEMEATH_TEST_MYSQL_URL, when set, are passed
// as TEST_DATABASE_URL to the generated tests of PostgreSQL and MySQL
// projects, so those run against the real database instead of SQLite.
//
// AEMEATH_TEST_GOMOD may name a file whose lines are appended to each
// project's go.mod (replace directives for a machine without network access;
// 'go mod tidy' is then allowed to leave gaps, which the build still reports).
var (
	testDatabaseEnv = map[string]string{dbPostgres: "AEMEATH_TEST_POSTGRES_URL", dbMySQL: "AEMEATH_TEST_MYSQL_URL"}
	testDatabaseMu  = map[string]*sync.Mutex{dbPostgres: {}, dbMySQL: {}}
)

func TestGeneratedProjectsBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: this test builds Go programs")
	}
	framework := os.Getenv("AEMEATH_FRAMEWORK_DIR")
	if framework == "" {
		t.Skip("set AEMEATH_FRAMEWORK_DIR to a checkout of github.com/naufalraism/aemeath to run this test")
	}
	framework, err := filepath.Abs(framework)
	if err != nil {
		t.Fatal(err)
	}
	if !fileExists(filepath.Join(framework, "go.mod")) {
		t.Fatalf("AEMEATH_FRAMEWORK_DIR=%s has no go.mod", framework)
	}
	var extra []byte
	if p := os.Getenv("AEMEATH_TEST_GOMOD"); p != "" {
		if extra, err = os.ReadFile(p); err != nil {
			t.Fatal(err)
		}
	}

	cases := []struct {
		name, template, database string
		addDB                    string // database of an extra "generate api --db" resource
	}{
		{name: "api", template: "api"},
		{name: "api + generate --db sqlite", template: "api", addDB: dbSQLite},
		{name: "api + generate --db postgres", template: "api", addDB: "postgres"},
		{name: "api + generate --db mysql", template: "api", addDB: "mysql"},
		{name: "db sqlite", template: "db", database: dbSQLite},
		{name: "db postgres", template: "db", database: "postgres"},
		{name: "db mysql", template: "db", database: "mysql"},
		{name: "fullstack sqlite", template: "fullstack", database: dbSQLite},
		{name: "fullstack postgres", template: "fullstack", database: "postgres"},
		{name: "fullstack mysql", template: "fullstack", database: "mysql"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := filepath.Join(t.TempDir(), "demo")
			var out bytes.Buffer
			cmd := &cobra.Command{}
			cmd.SetOut(&out)
			cmd.SetErr(&out)
			if err := runNew(cmd, root, "example.com/demo", framework, tc.template, tc.database, true); err != nil {
				t.Fatalf("new: %v\n%s", err, out.String())
			}
			if len(extra) > 0 {
				f, err := os.OpenFile(filepath.Join(root, "go.mod"), os.O_APPEND|os.O_WRONLY, 0o600)
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.Write(append([]byte("\n"), extra...))
				if cerr := f.Close(); err != nil || cerr != nil {
					t.Fatal(err, cerr)
				}
			}
			kind := tc.database
			if kind == "" {
				kind = tc.addDB
			}
			check := func(stage string) {
				t.Helper()
				tidy := []string{"mod", "tidy"}
				if len(extra) > 0 {
					tidy = append(tidy, "-e")
				}
				for _, args := range [][]string{tidy, {"build", "./..."}, {"vet", "./..."}, {"test", "./..."}} {
					c := exec.Command("go", args...)
					c.Dir = root
					c.Env = os.Environ()
					if args[0] == "test" {
						// The generated tests use SQLite unless TEST_DATABASE_URL names a
						// database of the project's kind; projects of the same kind share
						// it, so their tests take turns.
						if dsn := os.Getenv(testDatabaseEnv[kind]); dsn != "" {
							c.Env = append(c.Env, "TEST_DATABASE_URL="+dsn)
							testDatabaseMu[kind].Lock()
							defer testDatabaseMu[kind].Unlock()
							t.Logf("%s: go test with TEST_DATABASE_URL from %s", stage, testDatabaseEnv[kind])
						}
					}
					b, err := c.CombinedOutput()
					if err != nil {
						t.Fatalf("%s: go %v: %v\n%s", stage, args, err, b)
					}
				}
			}
			writeCommentedExamples(t, root)
			check("new project")

			withDB := projectTemplates[tc.template].DB
			gens := []struct {
				what string
				run  func() error
			}{
				{"generate api Product --prefix /api", func() error {
					return generateResource(io.Discard, resourceOpts{Root: root, Name: "Product", Prefix: "/api"})
				}},
				{"generate api OrderItem --db", func() error {
					if !withDB && tc.addDB == "" {
						return nil
					}
					return generateResource(io.Discard, resourceOpts{Root: root, Name: "OrderItem", DB: true, Database: tc.addDB})
				}},
				{"generate api Secret --auth", func() error {
					return generateResource(io.Discard, resourceOpts{Root: root, Name: "Secret", Auth: true})
				}},
				{"generate api Vault --auth --db", func() error {
					if !withDB && tc.addDB == "" {
						return nil
					}
					return generateResource(io.Discard, resourceOpts{Root: root, Name: "Vault", DB: true, Auth: true, Database: tc.addDB})
				}},
				{"generate job SendReport", func() error { return generateJob(io.Discard, root, "SendReport", false, false) }},
				{"generate middleware Audit", func() error {
					return generateSimple(io.Discard, root, simpleGen{tmpl: "middleware.go.tmpl", dir: "middleware", suffix: ".go"}, "Audit", false)
				}},
				{"generate model Invoice", func() error {
					return generateSimple(io.Discard, root, simpleGen{tmpl: "model.go.tmpl", dir: "models", suffix: ".go"}, "Invoice", false)
				}},
			}
			for _, g := range gens {
				if err := g.run(); err != nil {
					t.Fatalf("%s: %v", g.what, err)
				}
			}
			// The database handlers must treat SQL in a request as data: attack
			// them (testdata/sqlattack_test.go.txt) on every database. With
			// AEMEATH_TEST_POSTGRES_URL or AEMEATH_TEST_MYSQL_URL that is the
			// real server.
			if withDB || tc.addDB != "" {
				// And a deleted row must stay deleted (testdata/deletedrow_test.go.txt).
				for _, name := range []string{"sqlattack", "deletedrow"} {
					src, err := os.ReadFile(filepath.Join("testdata", name+"_test.go.txt"))
					if err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(root, "handlers", "orderitem_"+name+"_test.go"), src, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			// The time limit of a generated job only works if its method matches the
			// framework's interface. Older frameworks have no such interface; there the method is unused.
			if fileExists(filepath.Join(framework, "jobs", "jobs.go")) {
				src, err := os.ReadFile(filepath.Join(framework, "jobs", "jobs.go"))
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(src, []byte("type Timeouter interface")) {
					assert := "package jobs\n\nimport aejobs \"github.com/naufalraism/aemeath/jobs\"\n\nvar _ aejobs.Timeouter = (*SendReportJob)(nil)\n"
					if err := os.WriteFile(filepath.Join(root, "jobs", "timeouter_assert.go"), []byte(assert), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
			check("after the generators")

			// What 'aemeath ts' and 'aemeath dev --ts-out' do: build the app and let it write its client.
			apiDir := filepath.Join(root, "web", "src", "api")
			var errOut bytes.Buffer
			if err := buildAndGenerate(context.Background(), root, ".", apiDir, io.Discard, &errOut); err != nil {
				t.Fatalf("aemeath ts: %v\n%s", err, errOut.String())
			}
			for _, name := range []string{"client.ts", "schemas.ts"} {
				b, err := os.ReadFile(filepath.Join(apiDir, name))
				if err != nil {
					t.Fatalf("aemeath ts: %v\n%s", err, errOut.String())
				}
				if !bytes.Contains(b, []byte("Product")) {
					t.Errorf("%s does not mention the generated Product resource", name)
				}
			}
		})
	}
}

// writeCommentedExamples copies the app.* calls that main.go shows in its
// comments (RealIP, SetShutdownDelay, ...) into a function of their own, so
// the build proves that uncommenting them gives code that compiles.
func writeCommentedExamples(t *testing.T, root string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(root, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	n := 0
	for _, line := range bytes.Split(src, []byte("\n")) {
		code, ok := bytes.CutPrefix(bytes.TrimSpace(line), []byte("//\tapp."))
		if !ok || bytes.Contains(code, []byte("{...}")) {
			continue
		}
		body.WriteString("\tapp.")
		body.Write(code)
		body.WriteString("\n")
		n++
	}
	if n < 2 {
		t.Fatalf("main.go shows %d commented app.* examples; the template changed, update this check", n)
	}
	file := "package main\n\nimport (\n\t\"time\"\n\n\t\"github.com/naufalraism/aemeath\"\n)\n\nvar _ = time.Second\n\nfunc commentedExamples(app *aemeath.App) {\n" + body.String() + "}\n"
	if err := os.WriteFile(filepath.Join(root, "commented_examples.go"), []byte(file), 0o600); err != nil {
		t.Fatal(err)
	}
}
