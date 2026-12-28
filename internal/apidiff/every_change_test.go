package apidiff

import (
	"os"
	"strings"
	"testing"
)

// Two documents that differ in every way Compare knows, against the lists in
// testdata: forward, back, and each with itself. UPDATE_APIDIFF=1 writes them.
func TestEveryChange(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return []byte(strings.ReplaceAll(string(b), "\r\n", "\n")) // a checkout on Windows
	}
	before, after := read("before.json"), read("after.json")
	for _, c := range []struct {
		a, b []byte
		want string
	}{{before, after, "forward.txt"}, {after, before, "back.txt"}, {before, before, ""}, {after, after, ""}} {
		for range 20 { // the order does not depend on that of a map
			changes, err := Compare(c.a, c.b)
			if err != nil {
				t.Fatal(err)
			}
			got := Summary(changes, 0)
			if c.want != "" && os.Getenv("UPDATE_APIDIFF") != "" {
				if err := os.WriteFile("testdata/"+c.want, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want := ""
			if c.want != "" {
				want = string(read(c.want))
			}
			if got != want {
				t.Fatalf("%q:\n%s\nwant\n%s", c.want, got, want)
			}
		}
	}
	changes, _ := Compare(before, after)
	for _, c := range []struct {
		max  int
		rest bool
	}{{len(changes), false}, {len(changes) - 1, true}, {len(changes) + 1, false}} {
		if got := strings.Contains(Summary(changes, c.max), "... and"); got != c.rest {
			t.Errorf("max %d of %d: %v", c.max, len(changes), got)
		}
	}
	for _, c := range [][2]string{{"{", "{}"}, {"{}", "{"}} {
		if _, err := Compare([]byte(c[0]), []byte(c[1])); err == nil {
			t.Errorf("Compare(%s, %s) has no error", c[0], c[1])
		}
	}
}
