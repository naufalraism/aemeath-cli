package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Wherever the disk gets full, aemeath new leaves nothing and can be run
// again. When it happened in the first resource, half a project stayed, and
// the same command was then refused because the folder "already exists".
func TestNewLeavesNothingWhereverTheDiskGetsFull(t *testing.T) {
	full := errors.New("no space left on device")
	defer func(w func(*os.File, []byte) (int, error)) { writeTo = w }(writeTo)
	for _, template := range []string{"api", "db", "fullstack"} {
		for room := 0; ; room++ {
			if room > 100 {
				t.Fatalf("%s: over 100 files", template)
			}
			dir := t.TempDir()
			n := 0
			writeTo = func(f *os.File, b []byte) (int, error) {
				if n++; n > room {
					return 0, full
				}
				return f.Write(b)
			}
			_, err := runCLI(t, dir, "new", "shop", "--template", template, "--no-tidy")
			writeTo = (*os.File).Write
			if err == nil {
				break // there was room for all of it
			}
			if _, serr := os.Lstat(filepath.Join(dir, "shop")); !os.IsNotExist(serr) {
				t.Errorf("%s, room for %d files: %v, and left %s", template, room, err, files(t, dir))
			}
		}
	}
}

// A link to a folder that is not there (an unplugged disk) has the name.
func TestNewKeepsALinkToAMissingFolder(t *testing.T) {
	dir := t.TempDir()
	link := filepath.Join(dir, "shop")
	if err := os.Symlink(filepath.Join(dir, "gone"), link); err != nil {
		t.Skip("no links here:", err)
	}
	if _, err := runCLI(t, dir, "new", "shop", "--no-tidy"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error %v", err)
	}
	if _, err := os.Lstat(link); err != nil {
		t.Errorf("the link is gone: %v", err)
	}
}
