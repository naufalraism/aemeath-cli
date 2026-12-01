package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

func newRoutesCmd() *cobra.Command {
	var pkg string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "routes",
		Short: "List the API's routes: method, path, login and summary",
		Long: `Builds the project, asks it for its OpenAPI document and lists every route
registered with aemeath.GET, POST, PUT, PATCH, DELETE or Route: the method, the
path, whether it requires login (RequireAuth) and its summary.

Routes registered with app.Handle (static files, /healthz, ...) are not in the
OpenAPI document and are not listed. Needs Aemeath framework v0.25.0 or later.
--json prints the OpenAPI document itself.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			cmd.SilenceUsage = true
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			res, err := buildAndRun(ctx, ".", pkg, genOptions{}, cmd.ErrOrStderr(), cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			if res.openAPI == nil {
				v, _ := projectFramework(".")
				return fmt.Errorf("the program wrote no OpenAPI document: aemeath routes needs framework %s or later (this project uses %s); run: go get github.com/naufalraism/aemeath@%s", openAPIFramework, orUnknown(v), frameworkVersion)
			}
			if asJSON {
				_, err := cmd.OutOrStdout().Write(res.openAPI)
				return err
			}
			return printRoutes(cmd.OutOrStdout(), res.openAPI)
		},
	}
	cmd.Flags().StringVar(&pkg, "pkg", ".", "package to build and run")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the OpenAPI document instead of the table")
	return cmd
}

func orUnknown(v string) string {
	if v == "" {
		return "an unknown version"
	}
	return v
}

type routeRow struct {
	method, path, summary string
	login, deprecated     bool
}

// printRoutes writes the table of routes in an OpenAPI document.
func printRoutes(w io.Writer, doc []byte) error {
	var d struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(doc, &d); err != nil {
		return fmt.Errorf("reading the OpenAPI document: %w", err)
	}
	var rows []routeRow
	for path, item := range d.Paths {
		for method, raw := range item {
			if methodRank(method) == len(httpMethods) {
				continue // "parameters" and other path-level keys
			}
			var op struct {
				Summary    string `json:"summary"`
				Deprecated bool   `json:"deprecated"`
				Security   []any  `json:"security"`
			}
			if err := json.Unmarshal(raw, &op); err != nil {
				return fmt.Errorf("reading %s %s in the OpenAPI document: %w", method, path, err)
			}
			rows = append(rows, routeRow{strings.ToUpper(method), path, op.Summary, len(op.Security) > 0, op.Deprecated})
		}
	}
	if len(rows) == 0 {
		outln(w, "No routes: register them with aemeath.GET, POST, ... before app.Listen.")
		return nil
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].path != rows[j].path {
			return rows[i].path < rows[j].path
		}
		return methodRank(rows[i].method) < methodRank(rows[j].method)
	})
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	outln(tw, "METHOD\tPATH\tLOGIN\tSUMMARY")
	login := 0
	for _, r := range rows {
		l := ""
		if r.login {
			l = "yes"
			login++
		}
		s := r.summary
		if r.deprecated {
			s = strings.TrimSpace("(deprecated) " + s)
		}
		outf(tw, "%s\t%s\t%s\t%s\n", r.method, r.path, l, s)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	routes, verb := "routes", "require"
	if len(rows) == 1 {
		routes = "route"
	}
	if login == 1 {
		verb = "requires"
	}
	outf(w, "\n%d %s, %d %s login (RequireAuth).\n", len(rows), routes, login, verb)
	return nil
}

var httpMethods = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func methodRank(m string) int {
	for i, x := range httpMethods {
		if strings.EqualFold(x, m) {
			return i
		}
	}
	return len(httpMethods)
}
