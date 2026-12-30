package cli

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

type projectData struct {
	Module    string
	Title     string
	NPMName   string
	GoVersion string
	Replace   string
	Framework string // the framework release written into go.mod
	Web       bool
	DB        bool
	Database  string // "sqlite", "postgres" or "mysql" (only meaningful when DB is set)
}

var modulePathRe = regexp.MustCompile(`^[A-Za-z0-9._~/-]+$`)

// windowsDevice matches the names Windows keeps for devices, with or without
// an extension.
var windowsDevice = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\.|$)`)

// tildeDigits matches the short names Windows gives long file names (PROGRA~1).
var tildeDigits = regexp.MustCompile(`~[0-9]+(\.|$)`)

// stdPackages are the top-level names of Go's standard library, and "cmd".
// arena and simd are experiments that "go list std" leaves out.
var stdPackages = strings.Fields(`archive arena bufio builtin bytes cmd cmp compress container context crypto
	database debug embed encoding errors expvar flag fmt go hash html image index io iter log maps
	math mime net os path plugin reflect regexp runtime simd slices sort strconv strings structs sync
	syscall testing text time unicode unique unsafe uuid weak`)

// badModule says why Go cannot build a module with this path, or "". The go
// command creates some of these without a word, and every build then fails.
func badModule(module string) string {
	if strings.HasPrefix(module, "-") {
		return "it starts with a dash"
	}
	for _, elem := range strings.Split(module, "/") {
		switch {
		case elem == "":
			return "it has an empty part: no slash at the start or the end, and no two in a row"
		case strings.HasSuffix(elem, "."):
			return "a part of it ends with a dot"
		case strings.HasPrefix(elem, "~"):
			return "a part of it starts with ~"
		case windowsDevice.MatchString(elem):
			return "Windows reserves " + elem + " for a device"
		case tildeDigits.MatchString(elem):
			return "a part of it ends like a short name of Windows (" + elem + ")"
		}
	}
	first, _, _ := strings.Cut(module, "/")
	switch {
	case first == "vendor":
		return "Go looks for vendored packages there"
	case first == "toolchain":
		return "Go keeps it for itself"
	case slices.Contains(stdPackages, first):
		return "it is a package of Go's standard library"
	}
	return ""
}

// projectTemplate is what "aemeath new --template" builds.
type projectTemplate struct {
	Desc     string
	DB       bool
	Web      bool
	Resource string // a CRUD resource created with "generate api", or ""
	Prefix   string // URL prefix of the API routes
}

var projectTemplates = map[string]projectTemplate{
	"api":       {Desc: "a minimal API (default)"},
	"db":        {Desc: "an API with SQLite and a Task CRUD resource", DB: true, Resource: "Task"},
	"fullstack": {Desc: "the db template plus a React + TypeScript app in web/, using the generated client, Zod schemas and hooks", DB: true, Web: true, Resource: "Task", Prefix: "/api"},
}

func templateNames() string {
	names := make([]string, 0, len(projectTemplates))
	for n := range projectTemplates {
		names = append(names, n)
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// webFiles are copied verbatim (apart from the __TITLE__ and __NAME__ tokens)
// because JSX uses {{ }}, which would clash with Go templates.
var webFiles = []struct{ src, dest string }{
	{"web/package.json", "web/package.json"},
	{"web/tsconfig.json", "web/tsconfig.json"},
	{"web/vite.config.ts", "web/vite.config.ts"},
	{"web/index.html", "web/index.html"},
	{"web/gitignore.tmpl", "web/.gitignore"},
	{"web/src/main.tsx", "web/src/main.tsx"},
	{"web/src/App.tsx", "web/src/App.tsx"},
	{"web/src/index.css", "web/src/index.css"},
}

var npmInvalid = regexp.MustCompile(`[^a-z0-9-_.]+`)

// npmName makes a valid package name from a project name.
func npmName(title string) string {
	n := strings.Trim(npmInvalid.ReplaceAllString(strings.ToLower(title), "-"), "-._")
	if n == "" {
		n = "app"
	}
	return n + "-web"
}

func newNewCmd() *cobra.Command {
	var module, replace, template, database string
	var noTidy, noZod bool

	cmd := &cobra.Command{
		Use:   "new [project-name]",
		Short: "Create a new Aemeath project",
		Long: `Creates a project, registers its first resource and runs 'go mod tidy'.

Databases (--database, for the db and fullstack templates): sqlite (default), postgres, mysql.
PostgreSQL and MySQL read DATABASE_URL. 'aemeath generate docker' in the project
writes a docker-compose.yml that starts a matching server ('docker compose up -d db').

Templates (--template):
  api        a minimal API (default)
  db         an API with a database (SQLite by default) and a Task CRUD resource
  fullstack  the db template plus a React + TypeScript app in web/ that uses the
             generated client, Zod schemas and React Query hooks`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			if noZod {
				return noZodForNew(template)
			}
			return runNew(cmd, args[0], module, replace, template, database, noTidy)
		},
	}
	cmd.Flags().StringVar(&module, "module", "", "Go module path (default: the project name)")
	cmd.Flags().StringVar(&replace, "replace", "", "path of a local Aemeath checkout to use instead of the published module (for framework development)")
	cmd.Flags().StringVarP(&template, "template", "t", "api", "project template: "+templateNames())
	cmd.Flags().StringVar(&database, "database", "", "database for the db and fullstack templates: "+databaseNames+" (default sqlite)")
	cmd.Flags().BoolVar(&noTidy, "no-tidy", false, "do not run 'go mod tidy' after creating the project")
	// Accepted only to explain where --no-zod belongs.
	cmd.Flags().BoolVar(&noZod, "no-zod", false, "not for new: see 'aemeath ts --no-zod'")
	_ = cmd.Flags().MarkHidden("no-zod")
	return cmd
}

// noZodForNew explains why "new --no-zod" is refused.
func noZodForNew(template string) error {
	if template == "fullstack" {
		return fmt.Errorf("the fullstack template uses Zod in web/src/App.tsx for its form, so it cannot be created without it; " +
			"create the API with -t api or -t db and write the client with 'aemeath ts --no-zod' (or 'aemeath dev --ts-out <dir> --no-zod')")
	}
	return fmt.Errorf("--no-zod is for 'aemeath ts' and 'aemeath dev --ts-out': the %s template writes no TypeScript", template)
}

func runNew(cmd *cobra.Command, target, module, replace, template, database string, noTidy bool) error {
	out := cmd.OutOrStdout()
	tpl, ok := projectTemplates[template]
	if !ok {
		return fmt.Errorf("unknown template %q: choose one of %s", template, templateNames())
	}
	if database != "" && !validDatabase(database) {
		return fmt.Errorf("unknown database %q: choose one of %s", database, databaseNames)
	}
	if database != "" && !tpl.DB {
		return fmt.Errorf("--database only applies to the db and fullstack templates (the %q template has no database)", template)
	}
	if database == "" {
		database = dbSQLite
	}
	base := filepath.Base(filepath.Clean(target))
	if !projectNameRe.MatchString(base) {
		return fmt.Errorf("invalid project name %q: use letters, digits, '.', '_' and '-', starting with a letter or digit", base)
	}
	if module == "" {
		module = base
	}
	if !modulePathRe.MatchString(module) {
		return fmt.Errorf("invalid module path %q", module)
	}
	if why := badModule(module); why != "" {
		return fmt.Errorf("the module path %q cannot be used: %s; choose another name, or keep the folder's name and give a path of your own: --module github.com/you/%s", module, why, base)
	}
	if windowsDevice.MatchString(base) {
		return fmt.Errorf("invalid project name %q: Windows reserves it for a device, so nobody could check the project out there", base)
	}
	if _, err := os.Lstat(target); err == nil { // a link to nowhere has the name too
		return fmt.Errorf("%s already exists", target)
	}

	data := projectData{Module: module, Title: base, NPMName: npmName(base), GoVersion: goVersion(), Framework: frameworkVersion, Web: tpl.Web, DB: tpl.DB, Database: database}
	if replace != "" {
		abs, err := filepath.Abs(replace)
		if err != nil {
			return err
		}
		data.Replace = abs
	}

	files := []struct{ tmpl, dest string }{
		{"go.mod.tmpl", "go.mod"},
		{"main.go.tmpl", "main.go"},
		{"gitignore.tmpl", ".gitignore"},
		{"env.example.tmpl", ".env.example"},
		{"readme.md.tmpl", "README.md"},
	}
	if !tpl.Web {
		files = append(files, struct{ tmpl, dest string }{"main_test.go.tmpl", "main_test.go"})
	}
	var write []newFile
	for _, f := range files {
		content, err := render(f.tmpl, data)
		if err != nil {
			return err
		}
		write = append(write, newFile{filepath.Join(target, f.dest), content})
	}
	if tpl.Web {
		for _, f := range webFiles {
			content, err := renderRaw(f.src, map[string]string{"__TITLE__": data.Title, "__NAME__": data.NPMName})
			if err != nil {
				return err
			}
			write = append(write, newFile{filepath.Join(target, f.dest), content})
		}
	}
	if err := writeFiles(write, false); err != nil {
		_ = os.RemoveAll(target) // there was no such folder before
		return err
	}
	outf(out, "✨ Project %q created in %s (template: %s)\n", base, target, template)

	if tpl.Resource != "" {
		if err := generateResource(out, resourceOpts{Root: target, Name: tpl.Resource, DB: tpl.DB, Database: database, Prefix: tpl.Prefix}); err != nil {
			_ = os.RemoveAll(target)
			return err
		}
	}

	tidied := false
	if !noTidy {
		outln(out, "📦 Running go mod tidy ...")
		tidy := exec.Command("go", "mod", "tidy")
		tidy.Dir = target
		tidy.Stdout = out
		tidy.Stderr = cmd.ErrOrStderr()
		if err := tidy.Run(); err != nil {
			return fmt.Errorf("the project was created, but 'go mod tidy' failed (%w); run it yourself inside %s", err, target)
		}
		tidied = true
	}

	if tpl.Web {
		apiDir := filepath.Join(target, "web", "src", "api")
		generated := false
		if tidied {
			outln(out, "📝 Generating the TypeScript client, Zod schemas and hooks ...")
			ctx, stop := untilStopped()
			err := buildAndGenerate(ctx, target, ".", apiDir, io.Discard, cmd.ErrOrStderr())
			stop()
			if err != nil {
				outf(cmd.ErrOrStderr(), "⚠️  Could not generate them now: %v\n", err)
			} else {
				generated = true
			}
		}
		if !generated {
			outf(out, "👉 Then generate them:\n     cd %s\n     aemeath ts --out web/src/api\n", target)
		}
	}

	printNextSteps(out, target, tpl)
	return nil
}

// printNextSteps has one command on a line: "a && b" is a syntax error in the
// PowerShell that Windows comes with.
func printNextSteps(out io.Writer, target string, tpl projectTemplate) {
	if tpl.Web {
		outf(out, "👉 Next, in one terminal:\n     cd %s\n     aemeath dev --ts-out web/src/api\n   and in a second one:\n     cd %s/web\n     npm install\n     npm run dev      (then open http://localhost:5173)\n", target, target)
	} else {
		outf(out, "👉 Next:\n     cd %s\n     aemeath dev\n", target)
	}
	outln(out, "💡 All commands: aemeath help   (details: aemeath <command> --help)")
}
