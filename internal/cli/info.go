package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
)

// projectInfo is what "aemeath info" shows and "aemeath doctor" starts
// from: facts, without judging them.
type projectInfo struct {
	CLI          string
	Go           string // "go1.27.4 windows/amd64", or "" when go is not in PATH
	HasProject   bool   // there is a go.mod
	Module       string
	Framework    string // the version go.mod requires, or ""
	Replaced     bool   // the framework is a local checkout
	Template     string // api, db or fullstack (guessed from the files)
	Database     string // sqlite, postgres, mysql, or ""
	TSDir        string // web/src/api when it exists
	TSFiles      []string
	Node, NPM    string // versions, for a project with web/
	NodeExpected bool   // the project has web/, so node matters
}

var (
	moduleRe = regexp.MustCompile(`(?m)^module\s+(\S+)`)
	dbImport = regexp.MustCompile(`"github\.com/naufalraism/aemeath/db/(sqlite|postgres|mysql)"`)
)

// collectInfo reads the project in dir. It runs go, node and npm for their
// versions, each with a short time limit.
func collectInfo(ctx context.Context, dir string) projectInfo {
	info := projectInfo{CLI: resolveVersion()}
	if v := runQuiet(ctx, dir, "go", "env", "GOVERSION", "GOOS", "GOARCH"); v != "" {
		f := strings.Fields(v)
		if len(f) == 3 {
			info.Go = f[0] + " " + f[1] + "/" + f[2]
		}
	}
	gomod, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return info
	}
	info.HasProject = true
	if m := moduleRe.FindSubmatch(gomod); m != nil {
		info.Module = string(m[1])
	}
	info.Framework, info.Replaced = projectFramework(dir)

	info.Template = "api"
	if main, err := os.ReadFile(filepath.Join(dir, "main.go")); err == nil {
		if m := dbImport.FindSubmatch(withoutComments(main)); m != nil {
			info.Database = string(m[1])
			info.Template = "db"
		}
	}
	if fi, err := os.Stat(filepath.Join(dir, "web")); err == nil && fi.IsDir() {
		info.Template = "fullstack"
		info.NodeExpected = true
		info.Node = runQuiet(ctx, dir, "node", "--version")
		info.NPM = runQuiet(ctx, dir, "npm", "--version") // npm.cmd on Windows, found through PATHEXT
	}
	api := filepath.Join("web", "src", "api")
	for _, f := range tsFiles {
		if _, err := os.Stat(filepath.Join(dir, api, f)); err == nil {
			info.TSDir = filepath.ToSlash(api)
			info.TSFiles = append(info.TSFiles, f)
		}
	}
	return info
}

// runQuiet runs a short command and returns its trimmed output, or "" when
// it is missing or fails.
func runQuiet(ctx context.Context, dir, name string, args ...string) string {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func orMissing(s, missing string) string {
	if s == "" {
		return missing
	}
	return s
}

// print writes the facts as an aligned list.
func (i projectInfo) print(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	line := func(k, v string) { outf(tw, "%s\t%s\n", k, v) }
	line("Aemeath CLI", i.CLI)
	line("  tested with", fmt.Sprintf("framework %s (accepts %s and later)", frameworkVersion, minFrameworkVersion))
	line("Go", orMissing(i.Go, "not found in PATH"))
	if !i.HasProject {
		line("Project", "none (no go.mod in this folder)")
		return tw.Flush()
	}
	fw := orMissing(i.Framework, "not required in go.mod")
	if i.Replaced {
		fw += " (replaced by a local checkout)"
	}
	line("Project", i.Module)
	line("  framework", fw)
	tmpl := i.Template
	if i.Database != "" {
		tmpl += " (" + i.Database + ")"
	}
	line("  template", tmpl+", guessed from the files")
	if i.TSDir != "" {
		line("  TypeScript", i.TSDir+" ("+strings.Join(i.TSFiles, ", ")+")")
	}
	if i.NodeExpected {
		line("Node / npm", orMissing(i.Node, "node not found")+" / "+orMissing(i.NPM, "npm not found"))
	}
	return tw.Flush()
}

func newInfoCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "info",
		Short: "Show the versions of the CLI, Go, the framework and the project",
		Long: `Shows the facts about this machine and the project in the current folder:
the CLI version and the framework versions it is tested with, Go, the
framework version the project requires, its template and database, the
generated TypeScript files and, for a project with a frontend, Node and npm.

Nothing is checked or changed, and nothing is fetched from the internet: paste
the output into a bug report. "aemeath doctor" checks the project.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			return collectInfo(cmd.Context(), ".").print(cmd.OutOrStdout())
		},
	}
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the CLI version (the same as --version and -v)",
		Args:  cobra.NoArgs,
		Run: func(cmd *cobra.Command, args []string) {
			outf(cmd.OutOrStdout(), "aemeath version %s\n", resolveVersion())
		},
	}
}
