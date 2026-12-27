package apidiff

import (
	"encoding/json"
	"testing"
)

type m = map[string]any

func field(schema m, required ...any) m {
	s := m{"type": "object", "properties": m{"f": schema}}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

// Every kind of change is said once, with how much it matters. A message that
// is missing here means that somebody breaks clients without a word.
func TestEveryKindOfChangeIsSaid(t *testing.T) {
	str := m{"type": "string"}
	num := func(k string, v any) m { return m{"type": "number", k: v} }
	with := func(k string, v any) m { return m{"type": "string", k: v} }
	list := func(k string, v any) m { return m{"type": "array", "items": str, k: v} }
	req := func(s m) spec { return spec{body: field(s)} }
	res := func(s m) spec { return spec{response: field(s, "f")} }
	ref := func(name string, schema m) spec {
		return spec{response: m{"$ref": "#/components/schemas/" + name}, components: m{name: schema}}
	}
	for name, c := range map[string]struct {
		a, b  spec
		level Level
		want  string // "" for no change
	}{
		"parameter optional":     {spec{params: []any{q("q", true, str)}}, spec{params: []any{q("q", false, str)}}, Info, `query parameter "q" is now optional`},
		"body added":             {spec{}, spec{body: field(str)}, Info, "now accepts a request body (application/json)"},
		"body added, required":   {spec{}, spec{body: field(str), bodyReq: true}, Breaking, "now requires a request body (application/json)"},
		"body gone":              {spec{body: field(str)}, spec{}, Warning, "no longer reads the request body: the server now ignores it"},
		"body required":          {spec{body: field(str)}, spec{body: field(str), bodyReq: true}, Breaking, "the request body is now required"},
		"field required":         {spec{body: field(str)}, spec{body: field(str, "f")}, Breaking, `request field "f" is now required`},
		"field optional":         {spec{body: field(str, "f")}, spec{body: field(str)}, Info, `request field "f" is now optional`},
		"field ignored":          {req(str), spec{body: m{"type": "object", "properties": m{}}}, Warning, `request field "f" removed: the server now ignores it`},
		"answer has a body":      {spec{}, spec{}, Info, ""},
		"any value in answers":   {res(with("enum", []any{"a", "b"})), res(str), Warning, `response field "f": may now hold any value, not only "a", "b"`},
		"any value accepted":     {req(with("enum", []any{"a", "b"})), req(str), Info, `request field "f": any value is now accepted, not only "a", "b"`},
		"only some accepted":     {req(str), req(with("enum", []any{"a"})), Breaking, `request field "f": now only accepts "a"`},
		"only some in answers":   {res(str), res(with("enum", []any{"a"})), Info, ""},
		"value no longer sent":   {res(with("enum", []any{"a", "b"})), res(with("enum", []any{"a"})), Info, `response field "f": no longer returns "b"`},
		"value not accepted":     {req(with("enum", []any{"a", "b"})), req(with("enum", []any{"a"})), Breaking, `request field "f": no longer accepts "b"`},
		"value may be sent":      {res(with("enum", []any{"a"})), res(with("enum", []any{"a", "b"})), Warning, `response field "f": may now also be "b"`},
		"new minimum":            {req(num("x", 1.0)), req(num("minimum", 2.5)), Breaking, `request field "f": new minimum 2.5`},
		"no maximum":             {req(num("maximum", 7.0)), req(num("x", 1.0)), Info, `request field "f": no maximum any more (was 7)`},
		"minimum lower":          {req(num("minimum", 7.0)), req(num("minimum", 3.0)), Info, `request field "f": minimum 7 → 3`},
		"maximum higher":         {req(num("maximum", 7.0)), req(num("maximum", 9.0)), Info, `request field "f": maximum 7 → 9`},
		"longer lists":           {req(list("maxItems", 5.0)), req(list("maxItems", 2.0)), Breaking, `request field "f": max items 5 → 2`},
		"minimum excluded":       {req(num("minimum", 1.0)), req(m{"type": "number", "minimum": 1.0, "exclusiveMinimum": true}), Breaking, `request field "f": the minimum is now excluded`},
		"no pattern":             {req(with("pattern", "^a")), req(str), Info, `request field "f": no pattern any more`},
		"new pattern":            {req(str), req(with("pattern", "^a")), Breaking, `request field "f": the pattern changed to ^a`},
		"file types":             {req(with("x-accept", []any{"image/png", "image/gif"})), req(with("x-accept", []any{"image/png"})), Breaking, `request field "f": accepted file types changed to [image/png]`},
		"file types gone":        {req(with("x-accept", []any{"image/png"})), req(str), Info, ""},
		"null in answers":        {res(str), res(with("nullable", true)), Breaking, `response field "f": may now be null`},
		"null not accepted":      {req(with("nullable", true)), req(str), Breaking, `request field "f": null is no longer accepted`},
		"null of a component":    {ref("T", str), ref("T", with("nullable", true)), Breaking, "response: may now be null"},
		"null inside allOf":      {res(m{"allOf": []any{str}}), res(m{"allOf": []any{with("nullable", true)}}), Breaking, `response field "f": may now be null`},
		"null beside allOf":      {res(m{"allOf": []any{str}}), res(m{"allOf": []any{str}, "nullable": true}), Breaking, `response field "f": may now be null`},
		"whole number to number": {req(m{"type": "integer"}), req(m{"type": "number"}), Info, ""},
		"list to map":            {res(list("x", 1.0)), res(m{"type": "object", "additionalProperties": str}), Breaking, `response field "f": the type changed from array to object`},
		"values of a map":        {res(m{"type": "object", "additionalProperties": str}), res(m{"type": "object", "additionalProperties": m{"type": "integer"}}), Breaking, `response field "f{}": the type changed from string to integer`},
		"map without a type":     {res(m{"type": "object", "additionalProperties": true}), res(m{"type": "object", "additionalProperties": str}), Info, ""},
	} {
		got := compare(t, c.a, c.b)
		switch {
		case c.want == "" && len(got) == 0:
		case c.want == "" || len(got) != 1 || got[0].Message != c.want || got[0].Level != c.level:
			t.Errorf("%s: %v (level of the first: %v), want level %v: %q", name, got, levelOf(got), c.level, c.want)
		}
	}
}

func levelOf(c []Change) any {
	if len(c) == 0 {
		return nil
	}
	return c[0].Level
}

// What an operation says about itself, and its answer as a whole.
func TestOperationsAndAnswers(t *testing.T) {
	doc := func(op m) []byte { return marshal(t, m{"paths": m{"/x": m{"get": op}}}) }
	answer := func(code string, body bool) m {
		r := m{"description": "x"}
		if body {
			r["content"] = m{"application/json": m{"schema": m{"type": "string"}}}
		}
		return m{"responses": m{code: r, "500": m{}}}
	}
	old := answer("200", true)
	old["deprecated"] = true
	for name, c := range map[string]struct {
		a, b  []byte
		level Level
		want  string
	}{
		"another status": {doc(answer("200", true)), doc(answer("201", true)), Info, "GET /x: answers 201 instead of 200"},
		"no body":        {doc(answer("200", true)), doc(answer("200", false)), Breaking, "GET /x: the response no longer has a body"},
		"a body":         {doc(answer("200", false)), doc(answer("200", true)), Info, "GET /x: the response now has a body"},
		"deprecated":     {doc(answer("200", true)), doc(old), Info, "GET /x: now deprecated"},
		"removed":        {doc(answer("200", true)), marshal(t, m{}), Breaking, "GET /x: removed"},
		"removed later":  {doc(old), marshal(t, m{}), Breaking, "GET /x: removed (it was deprecated)"},
	} {
		got, err := Compare(c.a, c.b)
		if err != nil || len(got) != 1 || got[0].String() != c.want || got[0].Level != c.level {
			t.Errorf("%s: %v %v, want %q", name, got, err, c.want)
		}
	}
}

func marshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
