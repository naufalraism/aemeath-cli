package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// While PostgreSQL and MySQL create the database, a first server runs that
// only listens on a socket. A health check through that socket calls it ready,
// the app starts, and the server it wants to reach goes away again.
func TestComposeHealthChecksUseTheNetwork(t *testing.T) {
	for _, db := range []string{"postgres", "mysql"} {
		dest := filepath.Join(t.TempDir(), "docker-compose.yml")
		if err := renderTo("docker-compose.yml.tmpl", dest, projectData{Database: db}, false); err != nil {
			t.Fatal(err)
		}
		text, err := os.ReadFile(dest)
		if err != nil {
			t.Fatal(err)
		}
		_, dbService, _ := strings.Cut(string(text), "\n  db:\n")
		_, check, _ := strings.Cut(dbService, "healthcheck:")
		if !strings.Contains(check, "127.0.0.1") {
			t.Errorf("%s: the health check does not use the network:\n%s", db, dbService)
		}
	}
}
