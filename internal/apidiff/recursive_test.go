package apidiff

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func getDoc(root string, schemas ...string) []byte {
	return []byte(`{"paths":{"/c":{"get":{"responses":{"200":{"content":{"application/json":{"schema":` + root +
		`}}}}}}},"components":{"schemas":{` + strings.Join(schemas, ",") + `}}}`)
}

func compared(t *testing.T, before, after []byte) string {
	t.Helper()
	type result struct {
		changes []Change
		err     error
	}
	done := make(chan result, 1)
	go func() {
		c, err := Compare(before, after)
		done <- result{c, err}
	}()
	select {
	case r := <-done:
		if r.err != nil {
			t.Fatal(r.err)
		}
		return Summary(r.changes, 0)
	case <-time.After(10 * time.Second):
		t.Fatal("no answer after 10 seconds")
		return ""
	}
}

// A type that contains itself and got another name was compared for ever:
// "aemeath dev" took all the memory of the machine.
func TestRenamedRecursiveType(t *testing.T) {
	ref := func(name string) string { return `{"$ref":"#/components/schemas/` + name + `"}` }
	comment := func(name, extra string) string {
		return `"` + name + `":{"type":"object","properties":{` + extra + `"replies":{"type":"array","items":` + ref(name) + `}}}`
	}
	before := getDoc(ref("Comment"), comment("Comment", ""))
	if s := compared(t, before, getDoc(ref("Post"), comment("Post", ""))); s != "" {
		t.Errorf("only the name changed: %s", s)
	}
	s := compared(t, before, getDoc(ref("Post"), comment("Post", `"likes":{"type":"integer"},`)))
	if strings.Count(s, "likes") != 1 || !strings.Contains(s, `new response field "likes"`) {
		t.Errorf("a new field: %s", s)
	}
	list := func(name string) []byte {
		return getDoc(ref(name), `"`+name+`":{"type":"array","items":`+ref(name)+`}`)
	}
	if s := compared(t, list("A"), list("B")); s != "" {
		t.Errorf("a list of itself: %s", s)
	}
	// Named in turns: a name on one side never meets a name on the other.
	inTurns := func(root, name string) []byte {
		return getDoc(root, `"`+name+`":{"type":"object","properties":{"x":{"type":"object","properties":{"x":`+ref(name)+`}}}}`)
	}
	if s := compared(t, inTurns(ref("A"), "A"), inTurns(`{"type":"object","properties":{"x":`+ref("B")+`}}`, "B")); s != "" {
		t.Errorf("the same shape: %s", s)
	}
}

// Types that all refer to each other are reached along very many paths: 12 of
// them took minutes.
func TestTypesThatReferToEachOther(t *testing.T) {
	const n = 14
	types := func(extra string) []string {
		var out []string
		for i := range n {
			fields := []string{`"id":{"type":"integer"}`}
			for j := range n {
				fields = append(fields, fmt.Sprintf(`"f%d":{"type":"array","items":{"$ref":"#/components/schemas/T%d"}}`, j, j))
			}
			if i == n-1 {
				fields = append(fields, extra)
			}
			out = append(out, fmt.Sprintf(`"T%d":{"type":"object","properties":{%s}}`, i, strings.Join(fields, ",")))
		}
		return out
	}
	root := `{"$ref":"#/components/schemas/T0"}`
	before := getDoc(root, types(`"z":{"type":"string"}`)...)
	if s := compared(t, before, before); s != "" {
		t.Errorf("nothing changed: %s", s)
	}
	s := compared(t, before, getDoc(root, types(`"z":{"type":"integer"}`)...))
	if c := strings.Count(s, "the type changed"); c < 1 || c > maxPlaces {
		t.Errorf("a changed field is reported %d times: %s", c, s)
	}
}
