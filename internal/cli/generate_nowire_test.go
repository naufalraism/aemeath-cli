package cli

import (
	"strings"
	"testing"
)

// With --no-wire the lines to add name the database that was asked for. They
// were those of SQLite for every one.
func TestNoWireNamesTheDatabase(t *testing.T) {
	for _, db := range []string{dbSQLite, dbPostgres, dbMySQL} {
		dir := t.TempDir()
		write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
		var out strings.Builder
		if err := generateResource(&out, resourceOpts{Root: dir, Name: "Product", DB: true, Database: db, NoWire: true}); err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`"` + aemeathModule + "/db/" + db + `"`, db + ".Open(", "app.RegisterPlugin(database)", "handlers.ProductHandler(app)"} {
			if !strings.Contains(out.String(), want) {
				t.Errorf("%s: no %s in\n%s", db, want, out.String())
			}
		}
	}
}

// Without a database there is nothing to say about one.
func TestNoWireWithoutADatabase(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module x\n\ngo 1.27\n")
	var out strings.Builder
	if err := generateResource(&out, resourceOpts{Root: dir, Name: "Product", NoWire: true}); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); strings.Contains(s, "database") || strings.Contains(s, "/db/") || !strings.Contains(s, "handlers.ProductHandler(app)") {
		t.Error(s)
	}
}
