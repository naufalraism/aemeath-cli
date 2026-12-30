package apidiff

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// said compares two documents and returns every change, one on a line.
func said(t *testing.T, before, after any) string {
	t.Helper()
	a, _ := json.Marshal(before)
	b, _ := json.Marshal(after)
	changes, err := Compare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, c := range changes {
		out = append(out, fmt.Sprintf("%d %s", c.Level, c.Message))
	}
	return strings.Join(out, "\n")
}

func document(op m, components m) m {
	return m{"paths": m{"/x": m{"post": op}}, "components": m{"schemas": components}}
}

func body(s any) m {
	return m{"requestBody": m{"content": m{"application/json": m{"schema": s}}}}
}

func answer(code string, s any) m {
	r := m{}
	if s != nil {
		r["content"] = m{"application/json": m{"schema": s}}
	}
	return m{"responses": m{code: r}}
}

func param(s any) m { return m{"parameters": []any{m{"in": "query", "name": "q", "schema": s}}} }

// All that is said of a change, and what is not said.
func TestExactlyWhatIsSaid(t *testing.T) {
	str, number, integer := m{"type": "string"}, m{"type": "number"}, m{"type": "integer"}
	null := m{"enum": []any{nil}, "nullable": true}
	a, b := m{"$ref": "#/components/schemas/A"}, m{"$ref": "#/components/schemas/B"}
	types := m{"A": m{"type": "object", "properties": m{"f": str}}, "B": str}
	array := func(items any) m { return m{"type": "array", "items": items} }
	object := func(k string, v any) m { return m{"type": "object", "properties": m{k: v}} }
	dict := func(v any) m { return m{"type": "object", "additionalProperties": v} }
	rule := func(typ, k string, v any) m { return m{"type": typ, k: v} }
	for name, c := range map[string]struct {
		before, after m
		want          string
	}{
		// A schema that may be null, in each way it was written.
		"allOf, null outside":       {body(a), body(m{"allOf": []any{a}, "nullable": true}), ""},
		"allOf, null inside":        {body(m{"allOf": []any{m{"$ref": a["$ref"], "nullable": true}}}), body(a), "2 request body: null is no longer accepted"},
		"anyOf with null":           {body(m{"anyOf": []any{a, null}}), body(a), "2 request body: null is no longer accepted"},
		"anyOf of two":              {body(m{"anyOf": []any{a, b}}), body(a), "2 request body: the type changed from any to object"},
		"anyOf of a value and one":  {body(m{"anyOf": []any{a, m{"enum": []any{"x"}}}}), body(a), "2 request body: the type changed from any to object"},
		"anyOf of three":            {body(m{"anyOf": []any{a, null, b}}), body(a), "2 request body: the type changed from any to object"},
		"a type that is not there":  {body(m{"$ref": "#/components/schemas/Gone"}), body(a), ""},
		"to a type that is no more": {body(a), body(m{"$ref": "#/components/schemas/Gone"}), ""},

		// Responses and bodies.
		"another code":             {answer("200", str), answer("201", str), "0 answers 201 instead of 200"},
		"a redirect became a body": {answer("302", nil), answer("200", str), "0 the response now has a body"},
		"a body became a redirect": {answer("200", str), answer("302", nil), "2 the response no longer has a body"},
		"no body at all":           {answer("204", nil), answer("204", nil), ""},
		"a body where none was":    {m{}, body(str), "0 now accepts a request body (application/json)"},

		// Where it is.
		"a field of a parameter":    {param(object("a", str)), param(object("a", integer)), `2 query parameter "q.a": the type changed from string to integer`},
		"an element of a parameter": {param(array(str)), param(array(integer)), `2 query parameter "q[]": the type changed from string to integer`},
		"an element of the body":    {body(array(str)), body(array(integer)), `2 request body "[]": the type changed from string to integer`},
		"a field of an element":     {body(array(object("a", str))), body(array(object("a", integer))), `2 request field "[].a": the type changed from string to integer`},
		"a value of a map":          {answer("200", dict(str)), answer("200", dict(integer)), `2 response "{}": the type changed from string to integer`},
		"a map of anything":         {body(dict(true)), body(dict(str)), ""},
		"a list in a field":         {answer("200", object("a", array(str))), answer("200", object("a", array(integer))), `2 response field "a[]": the type changed from string to integer`},

		// Types that are wider or narrower than they were.
		"integer to number, asked":    {body(integer), body(number), ""},
		"integer to number, answered": {answer("200", integer), answer("200", number), "2 response: the type changed from integer to number"},
		"number to integer, asked":    {body(number), body(integer), "2 request body: the type changed from number to integer"},
		"number to integer, answered": {answer("200", number), answer("200", integer), ""},
		"text to number, asked":       {body(str), body(number), "2 request body: the type changed from string to number"},
		"number to text, answered":    {answer("200", number), answer("200", str), "2 response: the type changed from number to string"},
		"int32 to int64":              {body(rule("integer", "format", "int32")), body(rule("integer", "format", "int64")), ""},
		"a date":                      {body(str), body(rule("string", "format", "date")), "2 request body: the type changed from string to string (date)"},
		"an object without a type":    {body(m{"properties": m{"a": str}}), body(object("a", str)), ""},

		// Rules only count for what is asked.
		"a rule in an answer":       {answer("200", rule("integer", "minimum", 1)), answer("200", rule("integer", "minimum", 5)), ""},
		"a new rule of 0":           {body(integer), body(rule("integer", "minimum", 0)), "2 request body: new minimum 0"},
		"a rule of 0 that went":     {body(rule("integer", "minimum", 0)), body(integer), "0 request body: no minimum any more (was 0)"},
		"a large number":            {body(integer), body(rule("integer", "maximum", 1000000)), "2 request body: new maximum 1000000"},
		"a fraction":                {body(number), body(rule("number", "maximum", 0.5)), "2 request body: new maximum 0.5"},
		"an answer no longer named": {answer("200", rule("string", "enum", []any{"a"})), answer("200", str), `1 response: may now hold any value, not only "a"`},
		"optional now, answered": {answer("200", m{"type": "object", "properties": m{"a": str}, "required": []any{"a", 5}}), answer("200", object("a", str)),
			`2 response field "a" may now be missing`},
		"optional now, asked": {body(m{"type": "object", "properties": m{"a": str}, "required": []any{"a"}}), body(object("a", str)),
			`0 request field "a" is now optional`},
	} {
		if got := said(t, document(c.before, types), document(c.after, types)); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
	for method, want := range map[string]int{"GET": 0, "options": 6, "trace": 7, "": 7} {
		if got := methodRank(method); got != want {
			t.Errorf("%q: %d, want %d", method, got, want)
		}
	}
	if endpointLess("GET /a", "POST /a") != true || endpointLess("POST /a", "GET /a") || endpointLess("GET /a", "GET /a") || !endpointLess("POST /a", "GET /b") {
		t.Error("the order of endpoints")
	}
}

// A document of another tool may say more or less than one of Aemeath.
func TestUnusualSchemas(t *testing.T) {
	compare := func(before, after string) string {
		doc := func(schema string) []byte {
			return []byte(`{"paths":{"/x":{"get":{"responses":{"200":{"content":{"application/json":{"schema":` + schema + `}}}}}}}}`)
		}
		changes, err := Compare(doc(before), doc(after))
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(changes)
	}
	const props = `"properties":{"a":{"type":"string"}}`
	for _, c := range [][3]string{
		{`{"type":"text",` + props + `}`, `{"type":"object",` + props + `}`, "[GET /x: response: the type changed from text to object]"},
		{`{` + props + `}`, `{"type":"object",` + props + `}`, "[]"},
		{`{"type":"object","additionalProperties":{"type":"string","enum":["a"],"nullable":true}}`, `{"type":"object"}`, "[]"},
		{`{"type":"object"}`, `{"type":"object","additionalProperties":{"type":"string","enum":["a"],"nullable":true}}`, "[]"},
	} {
		if got := compare(c[0], c[1]); got != c[2] {
			t.Errorf("%s to %s: %s, want %s", c[0], c[1], got, c[2])
		}
	}
}
