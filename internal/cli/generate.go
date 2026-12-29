package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

// genData is what the generator templates receive.
type genData struct {
	Names
	Module   string
	Prefix   string
	DB       bool
	Database string // sqlite, postgres or mysql, when DB is set
	Auth     bool   // the routes need a login
}

var prefixRe = regexp.MustCompile(`^(/[A-Za-z0-9._~-]+)+$`)

// normalizePrefix turns "api", "/api" or "/api/" into "/api"; "" stays empty.
func normalizePrefix(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "/" {
		return "", nil
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(p, "/")
	if !prefixRe.MatchString(p) {
		return "", fmt.Errorf("invalid --prefix %q: use path segments such as /api or /api/v1", p)
	}
	for _, seg := range strings.Split(p[1:], "/") {
		if seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid --prefix %q: '.' and '..' are not allowed", p)
		}
	}
	return p, nil
}

type resourceOpts struct {
	Root   string // the project directory
	Name   string
	Prefix string
	DB     bool // handlers backed by GORM instead of an in-memory store
	// Database is "sqlite", "postgres" or "mysql"; empty means "keep what main.go already uses" (SQLite for a new project).
	Database string
	Force    bool
	NoWire   bool // do not edit main.go
	NoTest   bool
	Auth     bool // the routes answer 401 without a login
}

// servesDocs reports whether main.go puts the API docs at /docs.
func servesDocs(root string) bool {
	src, err := os.ReadFile(filepath.Join(root, "main.go"))
	return err == nil && strings.Contains(string(withoutComments(src)), ".EnableDocs(")
}

type plannedFile struct {
	tmpl         string
	dest         string
	content      []byte
	skipIfExists bool // an existing file is used as it is (the shared model)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// generateResource creates the handlers (and the model and tests) of a CRUD
// resource and registers them in main.go. Nothing is written unless every file
// can be: a name collision never leaves half of a resource behind.
func generateResource(out io.Writer, o resourceOpts) error {
	names, err := parseName(o.Name)
	if err != nil {
		return err
	}
	module, err := projectModule(o.Root)
	if err != nil {
		return err
	}
	prefix, err := normalizePrefix(o.Prefix)
	if err != nil {
		return err
	}
	if prefix+"/"+names.Route == "/docs" && servesDocs(o.Root) {
		return fmt.Errorf("the routes of %s would be at /docs, where main.go has the API docs, and the server could not start; give them a prefix: --prefix /api", names.Pascal)
	}
	if prefix+"/"+names.Route == "/assets" && fileExists(filepath.Join(o.Root, viteConfig)) {
		return fmt.Errorf("the routes of %s would be at /assets, where the built React app has its scripts, and its pages would stay empty; give them a prefix: --prefix /api", names.Pascal)
	}
	data := genData{Names: names, Module: module, Prefix: prefix, DB: o.DB, Auth: o.Auth}
	if o.DB {
		data.Database = o.Database
		if data.Database == "" {
			data.Database = detectDatabase(o.Root)
		} else if has := openedDatabases(o.Root); len(has) > 0 && !slices.Contains(has, data.Database) && !o.NoWire {
			return fmt.Errorf("main.go opens %s, and an app has one database: leave out --database to use it, or change main.go to %s first", has[0], data.Database)
		}
	}

	handlerTmpl, testTmpl := "handler.go.tmpl", "test.go.tmpl"
	if o.DB {
		handlerTmpl, testTmpl = "handler_db.go.tmpl", "test_db.go.tmpl"
	}
	plan := []plannedFile{{tmpl: handlerTmpl, dest: filepath.Join("handlers", names.File+".go")}}
	if !o.NoTest {
		plan = append(plan, plannedFile{tmpl: testTmpl, dest: filepath.Join("handlers", names.File+"_test.go")})
	}
	if o.DB {
		plan = append(plan, plannedFile{tmpl: "model.go.tmpl", dest: filepath.Join("models", names.File+".go"), skipIfExists: true})
	}

	// Render everything and check for collisions before writing anything.
	var taken []string
	for i := range plan {
		content, err := render(plan[i].tmpl, data)
		if err != nil {
			return err
		}
		plan[i].content = content
		if !o.Force && !plan[i].skipIfExists && fileExists(filepath.Join(o.Root, plan[i].dest)) {
			taken = append(taken, plan[i].dest)
		}
	}
	if len(taken) > 0 {
		return fmt.Errorf("nothing was written because %s already exist(s) (use --force to overwrite)", strings.Join(taken, ", "))
	}

	files := make([]newFile, 0, len(plan))
	for _, f := range plan {
		if path := filepath.Join(o.Root, f.dest); !f.skipIfExists || !fileExists(path) {
			files = append(files, newFile{path, f.content})
		}
	}
	if err := writeFiles(files, o.Force); err != nil {
		return err
	}
	for i, f := range plan {
		if i < len(files) { // only the last one, the model, is ever left out
			outf(out, "✨ %s created\n", f.dest)
		} else {
			outf(out, "ℹ️  %s already exists, so it is used as it is (the handlers expect the fields ID and Name)\n", f.dest)
		}
	}

	if o.NoWire {
		printManualHandlerWiring(out, module, names, data.Database)
		printAccess(out, prefix+"/"+names.Route, o.Auth)
		printNotForwarded(out, o.Root, prefix+"/"+names.Route)
		return nil
	}
	if o.DB {
		kind := data.Database
		wireAndReport(out, o.Root, dbPluginWire(kind), "the database plugin", []string{
			dbManualLine(kind),
		}, "import \""+dbImportPath(kind)+"\"")
	}
	wireAndReport(out, o.Root, handlerWire(module, names), "handlers."+names.Pascal+"Handler(app)", []string{
		"handlers." + names.Pascal + "Handler(app)",
	}, fmt.Sprintf("import %q", module+"/handlers"))
	printAccess(out, prefix+"/"+names.Route, o.Auth)
	printNotForwarded(out, o.Root, prefix+"/"+names.Route)
	return nil
}

var viteConfig = filepath.Join("web", "vite.config.ts")

// forwardedRe finds the paths in the proxy section of vite.config.ts.
var forwardedRe = regexp.MustCompile("[\"'](/[^\"']*)[\"']\\s*:")

// printNotForwarded says so when the React app in web/ cannot reach the routes
// while developing: Vite answers a path it does not forward with a page, and
// the client reports invalid JSON.
func printNotForwarded(out io.Writer, root, path string) {
	src, err := os.ReadFile(filepath.Join(root, viteConfig))
	if err != nil {
		return
	}
	forwarded := forwardedRe.FindAllSubmatch(src, -1)
	for _, m := range forwarded {
		if strings.HasPrefix(path, string(m[1])) {
			return
		}
	}
	if len(forwarded) == 0 {
		return // no proxy section of a kind this reads
	}
	outf(out, "⚠️  The React app cannot reach %s while developing: web/vite.config.ts forwards only other paths to Go.\n", path)
	outln(out, "     Generate with --prefix /api, or add the path there.")
}

// printAccess says who can use the new routes. Open routes are easy to try,
// and just as easy to put on the internet by accident.
func printAccess(out io.Writer, path string, auth bool) {
	if auth {
		outf(out, "🔒 %s answers 401 until a middleware calls c.MarkAuthenticated(): https://naufalraism.github.io/aemeath/guide/auth\n", path)
		return
	}
	outf(out, "⚠️  %s has no login check: anyone who can reach the server can read, change and delete its data.\n", path)
	outln(out, "     Before the app is public, add aemeath.RequireAuth() to its routes, or generate with --auth.")
}

func printManualHandlerWiring(out io.Writer, module string, n Names, database string) {
	outln(out, "👉 Register it in main.go:")
	outf(out, "     import %q\n", module+"/handlers")
	if database != "" {
		outln(out, "     // and the database plugin, before the handlers:")
		outf(out, "     import %q\n     %s\n", dbImportPath(database), dbManualLine(database))
	}
	outf(out, "     handlers.%sHandler(app)\n", n.Pascal)
}

// wireAndReport edits main.go and tells the user what happened, or what to do by hand.
func wireAndReport(out io.Writer, root string, spec wireSpec, what string, manual []string, importLine string) {
	res, err := wireMain(root, spec)
	switch {
	case err != nil:
		outf(out, "⚠️  Could not edit main.go (%v). Add this yourself:\n", err)
	case res.Outcome == wired:
		outf(out, "✨ main.go: registered %s\n", what)
		return
	case res.Outcome == alreadyWired:
		outf(out, "ℹ️  main.go already registers %s\n", what)
		return
	default:
		outf(out, "⚠️  I left main.go alone (%s). Add this yourself:\n", res.Reason)
	}
	outf(out, "     %s\n", importLine)
	for _, line := range manual {
		outf(out, "     %s\n", line)
	}
}

type simpleGen struct {
	use, short string
	tmpl       string
	dir        string
	suffix     string
}

// generateJob creates a background job and registers the runner in main.go.
func generateJob(out io.Writer, root, rawName string, force, noWire bool) error {
	names, err := parseName(rawName)
	if err != nil {
		return err
	}
	module, err := projectModule(root)
	if err != nil {
		return err
	}
	dest := filepath.Join("jobs", names.File+".go")
	if err := renderTo("job.go.tmpl", filepath.Join(root, dest), genData{Names: names, Module: module}, force); err != nil {
		return err
	}
	outf(out, "✨ %s created\n", dest)

	manual := []string{`if err := app.RegisterPlugin(aejobs.New(aejobs.WithWorkers(4))); err != nil { log.Fatal(err) }`}
	imp := `import aejobs "github.com/naufalraism/aemeath/jobs"`
	if noWire {
		outf(out, "👉 Register the job runner in main.go:\n     %s\n     %s\n", imp, manual[0])
	} else {
		wireAndReport(out, root, jobsRunnerWire(), "the job runner (aejobs.New)", manual, imp)
	}
	outf(out, "👉 Enqueue it from a handler: aejobs.From(c).Enqueue(&jobs.%sJob{})\n", names.Pascal)
	return nil
}

func newGenerateCmd() *cobra.Command {
	var force bool

	gen := &cobra.Command{
		Use:   "generate",
		Short: "Generate code (api, job, model, middleware, test, docker)",
	}
	gen.PersistentFlags().BoolVarP(&force, "force", "f", false, "overwrite files that already exist")

	var apiOpts resourceOpts
	api := &cobra.Command{
		Use:   "api [Name]",
		Short: "Generate CRUD handlers (and tests) for a resource and register them in main.go",
		Long: `Generates handlers/<name>.go with list, create, get, update and delete routes, a test
file for them, and registers the handlers in main.go.

By default the handlers keep their data in memory, so they work immediately. With
--db they use GORM instead: a model is created in models/, the database plugin is
registered in main.go (SQLite, or PostgreSQL/MySQL with --database postgres|mysql, which
read the connection string from DATABASE_URL), and the table is created when the server starts.

main.go is only edited at the "// aemeath:plugins" and "// aemeath:handlers" comments,
or before app.Listen, and only when it parses. If it cannot be edited safely it is
left alone and the lines to add are printed. Use --no-wire to skip the edit.

The routes are open to anyone unless you pass --auth: they then answer 401 until a
middleware of yours has checked the login and called c.MarkAuthenticated().`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			apiOpts.Root, apiOpts.Name, apiOpts.Force = ".", args[0], force
			if apiOpts.Database != "" && !validDatabase(apiOpts.Database) {
				return fmt.Errorf("unknown database %q: choose one of %s", apiOpts.Database, databaseNames)
			}
			if apiOpts.Database != "" && !apiOpts.DB {
				return fmt.Errorf("--database only applies together with --db")
			}
			return generateResource(cmd.OutOrStdout(), apiOpts)
		},
	}
	api.Flags().BoolVar(&apiOpts.DB, "db", false, "back the handlers with GORM instead of an in-memory store")
	api.Flags().StringVar(&apiOpts.Database, "database", "", "database to register with --db: "+databaseNames+" (default: what main.go already uses, else sqlite)")
	api.Flags().StringVar(&apiOpts.Prefix, "prefix", "", "URL prefix of the routes, for example /api")
	api.Flags().BoolVar(&apiOpts.NoWire, "no-wire", false, "do not edit main.go")
	api.Flags().BoolVar(&apiOpts.NoTest, "no-test", false, "do not generate the test file")
	api.Flags().BoolVar(&apiOpts.Auth, "auth", false, "the routes need a login (aemeath.RequireAuth)")
	gen.AddCommand(api)

	var testDB, testAuth bool
	var testPrefix string
	testCmd := &cobra.Command{
		Use:   "test [Name]",
		Short: "Generate tests for the handlers of a resource (use the same --db, --auth and --prefix as for api)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return generateTestOnly(cmd.OutOrStdout(), ".", args[0], testPrefix, testDB, testAuth, force)
		},
	}
	testCmd.Flags().BoolVar(&testDB, "db", false, "the handlers use the database")
	testCmd.Flags().StringVar(&testPrefix, "prefix", "", "URL prefix of the routes")
	testCmd.Flags().BoolVar(&testAuth, "auth", false, "the routes need a login")
	gen.AddCommand(testCmd)

	var noWireJob bool
	job := &cobra.Command{
		Use:   "job [Name]",
		Short: "Generate a background job and register the job runner in main.go",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return generateJob(cmd.OutOrStdout(), ".", args[0], force, noWireJob)
		},
	}
	job.Flags().BoolVar(&noWireJob, "no-wire", false, "do not edit main.go")
	gen.AddCommand(job)

	for _, s := range []simpleGen{
		{use: "model [Name]", short: "Generate a GORM model", tmpl: "model.go.tmpl", dir: "models", suffix: ".go"},
		{use: "middleware [Name]", short: "Generate a custom middleware", tmpl: "middleware.go.tmpl", dir: "middleware", suffix: ".go"},
	} {
		s := s
		gen.AddCommand(&cobra.Command{
			Use:   s.use,
			Short: s.short,
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				cmd.SilenceUsage = true
				return generateSimple(cmd.OutOrStdout(), ".", s, args[0], force)
			},
		})
	}

	gen.AddCommand(&cobra.Command{
		Use:   "docker",
		Short: "Generate Dockerfile, docker-compose.yml and .dockerignore",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if _, err := projectModule("."); err != nil {
				return err
			}
			data := projectData{GoVersion: goVersion(), Web: fileExists(filepath.Join("web", "package.json")), Database: projectDatabase(".")}
			plan := []struct{ tmpl, dest string }{
				{"Dockerfile.tmpl", "Dockerfile"},
				{"docker-compose.yml.tmpl", "docker-compose.yml"},
				{"dockerignore.tmpl", ".dockerignore"},
			}
			for _, f := range plan {
				if !force && fileExists(f.dest) {
					return fmt.Errorf("nothing was written because %s already exists (use --force to overwrite)", f.dest)
				}
			}
			var files []newFile
			for _, f := range plan {
				content, err := render(f.tmpl, data)
				if err != nil {
					return err
				}
				files = append(files, newFile{f.dest, content})
			}
			if err := writeFiles(files, force); err != nil {
				return err
			}
			for _, f := range plan {
				outf(cmd.OutOrStdout(), "✨ %s created\n", f.dest)
			}
			outln(cmd.OutOrStdout(), "👉 Run: docker compose up --build")
			return nil
		},
	})
	return gen
}

func generateTestOnly(out io.Writer, root, rawName, rawPrefix string, db, auth, force bool) error {
	names, err := parseName(rawName)
	if err != nil {
		return err
	}
	module, err := projectModule(root)
	if err != nil {
		return err
	}
	prefix, err := normalizePrefix(rawPrefix)
	if err != nil {
		return err
	}
	tmpl := "test.go.tmpl"
	if db {
		tmpl = "test_db.go.tmpl"
	}
	dest := filepath.Join("handlers", names.File+"_test.go")
	if err := renderTo(tmpl, filepath.Join(root, dest), genData{Names: names, Module: module, Prefix: prefix, DB: db, Auth: auth, Database: detectDatabase(root)}, force); err != nil {
		return err
	}
	outf(out, "✨ %s created\n", dest)
	outf(out, "👉 It needs handlers/%s.go (aemeath generate api %s). Run: go test ./...\n", names.File, names.Pascal)
	return nil
}

func generateSimple(out io.Writer, root string, s simpleGen, rawName string, force bool) error {
	names, err := parseName(rawName)
	if err != nil {
		return err
	}
	module, err := projectModule(root)
	if err != nil {
		return err
	}
	dest := filepath.Join(s.dir, names.File+s.suffix)
	if err := renderTo(s.tmpl, filepath.Join(root, dest), genData{Names: names, Module: module}, force); err != nil {
		return err
	}
	outf(out, "✨ %s created\n", dest)
	switch s.dir {
	case "models":
		outln(out, "👉 Run 'go mod tidy' to add gorm.io/gorm. aemeath generate api "+names.Pascal+" --db uses this model.")
	case "middleware":
		outln(out, "👉 Use it in main.go (the order of middlewares matters, so this is not done for you):")
		outf(out, "     import %q\n     app.Use(middleware.%sMiddleware())\n", module+"/middleware", names.Pascal)
	}
	return nil
}

// projectModule returns the module path of the project in root. Every generator
// asks for it first: in another folder its files would be of no use.
func projectModule(root string) (string, error) {
	module := modulePath(root)
	if module == "" {
		return "", fmt.Errorf("go.mod not found: run this command from the root of your project")
	}
	return module, checkFramework(root)
}

func dbImportPath(kind string) string {
	switch kind {
	case dbPostgres:
		return aemeathModule + "/db/postgres"
	case dbMySQL:
		return aemeathModule + "/db/mysql"
	}
	return aemeathModule + "/db/sqlite"
}

func dbManualLine(kind string) string {
	open := sqliteOpen
	switch kind {
	case dbPostgres:
		open = `postgres.Open(os.Getenv("DATABASE_URL"))`
	case dbMySQL:
		open = `mysql.Open(os.Getenv("DATABASE_URL"))`
	}
	return `if database, err := ` + open + `; err != nil { log.Fatal(err) } else if err := app.RegisterPlugin(database); err != nil { log.Fatal(err) }`
}
