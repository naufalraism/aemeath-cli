package cli

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// The help said that docker-compose.yml starts the database, but "aemeath
// new" does not write that file: "aemeath generate docker" does.
func TestNewHelpSaysWhoWritesTheComposeFile(t *testing.T) {
	help := newNewCmd().Long
	if strings.Contains(help, "docker-compose.yml") && !strings.Contains(help, "aemeath generate docker") {
		t.Errorf("the help of new names docker-compose.yml without the command that writes it:\n%s", help)
	}
	target := filepath.Join(t.TempDir(), "shop")
	cmd := &cobra.Command{}
	cmd.SetOut(io.Discard)
	if err := runNew(cmd, target, "example.com/shop", "", "db", "postgres", true); err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile(filepath.Join(target, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(readme); !strings.Contains(text, "`aemeath generate docker`, then `docker compose up db`") {
		t.Errorf("the project's README starts the database without the command that writes the file:\n%s", text)
	}
	if _, err := os.Stat(filepath.Join(target, "docker-compose.yml")); err == nil {
		t.Error("new writes docker-compose.yml now: say so in its help")
	}
}
