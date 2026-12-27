package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const commentedMain = `package main

import (
	"log"

	"github.com/naufalraism/aemeath"
)

func main() {
	app := aemeath.New()
	LINE
	// aemeath:plugins
	// aemeath:handlers
	if err := app.Listen(":3000"); err != nil {
		log.Fatal(err)
	}
}
`

// A registration that is commented out is not one: "main.go already
// registers ..." was printed, and nothing was added.
func TestCommentedOutRegistrationsDoNotCount(t *testing.T) {
	n, err := parseName("Task")
	if err != nil {
		t.Fatal(err)
	}
	for line, c := range map[string]struct {
		spec wireSpec
		want wireOutcome
		add  string
	}{
		"// handlers.TaskHandler(app)":                                   {handlerWire("m", n), wired, "\n\thandlers.TaskHandler(app)\n"},
		"/*" + strings.Repeat("\r\n é", 30) + `postgres.Open("x")*/ x()`: {dbPluginWire(dbSQLite), wired, "sqlite.Open("},
		"y() // aejobs.New()":                                            {jobsRunnerWire(), wired, "aejobs.New(aejobs.WithWorkers(4))"},
		"handlers.TaskHandler(app) // on":                                {handlerWire("m", n), alreadyWired, ""},
		`url := "http://x"; handlers.TaskHandler(app)`:                   {handlerWire("m", n), alreadyWired, ""}, // // in a string
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "main.go")
		if err := os.WriteFile(path, []byte(strings.Replace(commentedMain, "LINE", line, 1)), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := wireMain(dir, c.spec)
		if err != nil || res.Outcome != c.want {
			t.Errorf("%q: outcome %v (%s), %v; want %v", line, res.Outcome, res.Reason, err, c.want)
		}
		got, _ := os.ReadFile(path)
		if !strings.Contains(string(got), c.add) {
			t.Errorf("%q: %q was not added:\n%s", line, c.add, got)
		}
		if strings.Contains(line, "postgres") && detectDatabase(dir) != dbSQLite {
			t.Errorf("%q: the project uses %s", line, detectDatabase(dir))
		}
	}
}
