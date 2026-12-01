package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPrintRoutes(t *testing.T) {
	doc := `{"paths":{
	  "/users/{id}":{"get":{"summary":"Get a user","security":[{"bearerAuth":[]}]},"delete":{"summary":"Delete a user","deprecated":true,"security":[{"bearerAuth":[]}]}},
	  "/users":{"post":{"summary":"Create a user"},"get":{},"parameters":[]}}}`
	var out bytes.Buffer
	if err := printRoutes(&out, []byte(doc)); err != nil {
		t.Fatal(err)
	}
	want := "METHOD  PATH         LOGIN  SUMMARY\n" +
		"GET     /users\n" +
		"POST    /users              Create a user\n" +
		"GET     /users/{id}  yes    Get a user\n" +
		"DELETE  /users/{id}  yes    (deprecated) Delete a user\n" +
		"\n4 routes, 2 require login (RequireAuth).\n"
	got := out.String()
	// tabwriter pads the last column; compare without trailing spaces.
	var lines []string
	for _, l := range strings.Split(got, "\n") {
		lines = append(lines, strings.TrimRight(l, " "))
	}
	if strings.Join(lines, "\n") != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	out.Reset()
	_ = printRoutes(&out, []byte(`{"paths":{"/a":{"get":{"security":[{}]}}}}`))
	if !strings.HasSuffix(out.String(), "\n1 route, 1 requires login (RequireAuth).\n") {
		t.Errorf("one route: %q", out.String())
	}
	out.Reset()
	_ = printRoutes(&out, []byte(`{"paths":{}}`))
	if !strings.Contains(out.String(), "No routes") {
		t.Errorf("no routes: %q", out.String())
	}
}

// The command builds the project, reads the document the program writes
// and prints the table; --json prints the document.
func TestRoutesCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := t.TempDir()
	aemeathProject(t, dir, usersDoc(true, "name"))
	t.Chdir(dir)
	for args, want := range map[string]string{
		"routes":        "POST    /users  yes",
		"routes --json": `"/users"`,
	} {
		root := newRootCmd()
		var out, errs lockedBuffer
		root.SetOut(&out)
		root.SetErr(&errs)
		root.SetArgs(strings.Fields(args))
		if err := root.Execute(); err != nil {
			t.Fatalf("%s: %v\n%s", args, err, errs.String())
		}
		if !strings.Contains(out.String(), want) {
			t.Errorf("%s:\n%s\nwant %q", args, out.String(), want)
		}
	}
}

// A program from an older framework writes no document: the error says
// which version is needed.
func TestRoutesNeedsANewFramework(t *testing.T) {
	if testing.Short() {
		t.Skip("builds Go programs")
	}
	dir := writeProject(t, strings.Replace(tsProgram, "%s", "v1", 1))
	_ = os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module old\n\ngo 1.22\n"), 0o644)
	t.Chdir(dir)
	root := newRootCmd()
	var out lockedBuffer
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetArgs([]string{"routes"})
	err := root.Execute()
	if err == nil || !strings.Contains(err.Error(), "needs framework v0.25.0 or later") {
		t.Fatalf("err = %v", err)
	}
}
