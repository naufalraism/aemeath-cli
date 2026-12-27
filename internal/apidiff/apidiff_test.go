package apidiff

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The two documents in testdata are what the framework writes for a small
// users API before and after a change that touches most rules at once.
func TestCompareUsersAPI(t *testing.T) {
	a, _ := os.ReadFile("testdata/users_before.json")
	b, _ := os.ReadFile("testdata/users_after.json")
	got, err := Compare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"GET /users/{id}: no longer requires login (RequireAuth was removed)",
		`POST /users: request field "age": minimum 18 → 21`,
		`POST /users: request field "name": max length 50 → 30`,
		`POST /users: new required request field "phone": requests without it get 422`,
		`POST /users: response field "email" removed`,
		`POST /users: response field "id": the type changed from integer to string`,
		`GET /users/{id}: response field "email" removed`,
		`GET /users/{id}: response field "id": the type changed from integer to string`,
		"DELETE /users/{id}: removed",
		"GET /stats: new endpoint",
	}
	assertChanges(t, got, want)
	if none, _ := Compare(a, a); len(none) != 0 {
		t.Errorf("a document compared with itself: %v", none)
	}
}

func assertChanges(t *testing.T, got []Change, want []string) {
	t.Helper()
	var lines []string
	for _, c := range got {
		lines = append(lines, c.String())
	}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Errorf("changes:\n  %s\nwant:\n  %s", strings.Join(lines, "\n  "), strings.Join(want, "\n  "))
	}
}

// spec builds a document with one operation, POST /things, from the parts
// a test sets, and the components it needs.
type spec struct {
	params     []any
	bodyType   string // "" for JSON
	body       any
	bodyReq    bool
	response   any
	secure     bool
	components map[string]any
}

func (s spec) json(t *testing.T) []byte {
	t.Helper()
	op := map[string]any{"responses": map[string]any{"400": map[string]any{"description": "x"}}}
	if s.params != nil {
		op["parameters"] = s.params
	}
	if s.body != nil {
		ct := s.bodyType
		if ct == "" {
			ct = "application/json"
		}
		op["requestBody"] = map[string]any{"required": s.bodyReq, "content": map[string]any{ct: map[string]any{"schema": s.body}}}
	}
	if s.response != nil {
		op["responses"].(map[string]any)["200"] = map[string]any{"description": "OK", "content": map[string]any{"application/json": map[string]any{"schema": s.response}}}
	}
	if s.secure {
		op["security"] = []any{map[string]any{"bearerAuth": []any{}}}
	}
	doc := map[string]any{"openapi": "3.0.3", "paths": map[string]any{"/things": map[string]any{"post": op}},
		"components": map[string]any{"schemas": s.components}}
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func compare(t *testing.T, a, b spec) []Change {
	t.Helper()
	got, err := Compare(a.json(t), b.json(t))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func q(name string, required bool, schema map[string]any) map[string]any {
	return map[string]any{"name": name, "in": "query", "required": required, "schema": schema}
}

func TestParameters(t *testing.T) {
	str := map[string]any{"type": "string"}
	limit := func(max float64) map[string]any { return map[string]any{"type": "integer", "maximum": max} }
	before := spec{params: []any{q("sort", false, str), q("limit", false, limit(100)), q("q", false, str), q("page", false, str)}}
	after := spec{params: []any{q("limit", false, limit(50)), q("q", true, str), q("page", false, map[string]any{"type": "integer"}), q("tag", false, str), q("org", true, str)}}
	assertChanges(t, compare(t, before, after), []string{
		`POST /things: query parameter "limit": maximum 100 → 50`,
		`POST /things: new required query parameter "org": requests without it get 422`,
		`POST /things: query parameter "page": the type changed from string to integer`,
		`POST /things: query parameter "q" is now required`,
		`POST /things: query parameter "sort" removed: the server now ignores it`,
		`POST /things: new optional query parameter "tag"`,
	})
}

// Aemeath puts a $ref inside allOf when a field also has a description or
// may be null; nested objects, arrays and maps are compared with their path.
func TestBodiesThroughRefsArraysAndMaps(t *testing.T) {
	item := func(nameMax float64, extra map[string]any) map[string]any {
		props := map[string]any{"name": map[string]any{"type": "string", "maxLength": nameMax}}
		for k, v := range extra {
			props[k] = v
		}
		return map[string]any{"type": "object", "properties": props, "required": []any{"name"}}
	}
	body := func(nullableItem bool) map[string]any {
		return map[string]any{"type": "object", "properties": map[string]any{
			"items":  map[string]any{"type": "array", "items": map[string]any{"$ref": "#/components/schemas/Item"}},
			"owner":  map[string]any{"nullable": nullableItem, "allOf": []any{map[string]any{"$ref": "#/components/schemas/Item"}}},
			"labels": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string", "enum": []any{"a", "b"}}},
		}}
	}
	labelsAfter := body(false)
	labelsAfter["properties"].(map[string]any)["labels"] = map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string", "enum": []any{"a", "c"}}}
	before := spec{body: body(true), components: map[string]any{"Item": item(80, nil)}}
	after := spec{body: labelsAfter, components: map[string]any{"Item": item(40, map[string]any{"qty": map[string]any{"type": "integer"}})}}
	assertChanges(t, compare(t, before, after), []string{
		`POST /things: request field "items[].name": max length 80 → 40`,
		`POST /things: request field "labels{}": no longer accepts "b"`,
		`POST /things: request field "owner": null is no longer accepted`,
		`POST /things: request field "owner.name": max length 80 → 40`,
		`POST /things: new optional request field "items[].qty"`,
		`POST /things: request field "labels{}": now also accepts "c"`,
		`POST /things: new optional request field "owner.qty"`,
	})
}

// Since v0.30.0 the framework writes a $ref that may be null as anyOf, and an
// enum that may be null lists it. Neither is a change of the API by itself,
// and changes inside are found in both spellings.
func TestBothSpellingsOfNull(t *testing.T) {
	ref := map[string]any{"$ref": "#/components/schemas/Item"}
	old := map[string]any{"nullable": true, "allOf": []any{ref}}
	now := map[string]any{"anyOf": []any{ref, map[string]any{"type": "object", "nullable": true, "enum": []any{nil}}}}
	body := func(owner map[string]any, kinds ...any) map[string]any {
		return map[string]any{"type": "object", "properties": map[string]any{
			"owner": owner, "kind": map[string]any{"type": "string", "nullable": true, "enum": kinds},
		}}
	}
	item := func(max float64) map[string]any {
		return map[string]any{"Item": map[string]any{"type": "object", "properties": map[string]any{"name": map[string]any{"type": "string", "maxLength": max}}}}
	}
	assertChanges(t, compare(t, spec{body: body(old, "a", "b"), components: item(80)}, spec{body: body(now, "a", "b", nil), components: item(80)}), []string{})
	assertChanges(t, compare(t, spec{body: body(now, "a", "b", nil), components: item(80)}, spec{body: body(now, "a", nil), components: item(40)}), []string{
		`POST /things: request field "kind": no longer accepts "b"`,
		`POST /things: request field "owner.name": max length 80 → 40`,
	})
	assertChanges(t, compare(t, spec{body: body(now, "a", nil), components: item(80)}, spec{body: body(ref, "a", nil), components: item(80)}), []string{
		`POST /things: request field "owner": null is no longer accepted`,
	})
}

func TestResponsesAreComparedFromTheClientsSide(t *testing.T) {
	user := func(props map[string]any, req ...any) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": req}
	}
	status := func(values ...any) map[string]any { return map[string]any{"type": "string", "enum": values} }
	before := spec{response: user(map[string]any{
		"id": map[string]any{"type": "integer"}, "email": map[string]any{"type": "string"},
		"status": status("active", "banned"), "bio": map[string]any{"type": "string"},
	}, "id", "email", "status", "bio")}
	after := spec{response: user(map[string]any{
		"id": map[string]any{"type": "integer"}, "email": map[string]any{"type": "string", "nullable": true},
		"status": status("active", "banned", "pending"), "bio": map[string]any{"type": "string"},
		"avatar": map[string]any{"type": "string"},
	}, "id", "email", "status")}
	assertChanges(t, compare(t, before, after), []string{
		`POST /things: response field "bio" may now be missing`,
		`POST /things: response field "email": may now be null`,
		`POST /things: response field "status": may now also be "pending"`,
		`POST /things: new response field "avatar"`,
	})
}

func TestSecurityBodyAndRecursion(t *testing.T) {
	node := map[string]any{"type": "object", "properties": map[string]any{
		"name":     map[string]any{"type": "string", "minLength": 1.0},
		"children": map[string]any{"type": "array", "items": map[string]any{"$ref": "#/components/schemas/Node"}},
	}}
	nodeAfter := map[string]any{"type": "object", "properties": map[string]any{
		"name":     map[string]any{"type": "string", "minLength": 3.0, "pattern": "^[a-z]+$"},
		"children": map[string]any{"type": "array", "items": map[string]any{"$ref": "#/components/schemas/Node"}},
	}}
	ref := map[string]any{"$ref": "#/components/schemas/Node"}
	before := spec{body: ref, components: map[string]any{"Node": node}}
	after := spec{body: ref, bodyReq: true, secure: true, components: map[string]any{"Node": nodeAfter}}
	assertChanges(t, compare(t, before, after), []string{
		"POST /things: now requires login: callers without a token get 401",
		"POST /things: the request body is now required",
		`POST /things: request field "name": min length 1 → 3`,
		`POST /things: request field "name": the pattern changed to ^[a-z]+$`,
	})
	form := spec{body: ref, bodyType: "multipart/form-data", components: map[string]any{"Node": node}}
	assertChanges(t, compare(t, before, form), []string{
		"POST /things: the request body is now multipart/form-data instead of application/json",
	})
}

func TestSummary(t *testing.T) {
	changes := []Change{
		{Security, "GET /a", "no longer requires login (RequireAuth was removed)"},
		{Breaking, "POST /b", "removed"},
		{Breaking, "POST /c", "removed"},
		{Info, "GET /d", "new endpoint"},
	}
	want := "📋 API changes since the last build:\n" +
		"   🔓 GET /a: no longer requires login (RequireAuth was removed)\n" +
		"   ❌ POST /b: removed\n" +
		"   ... and 2 more (aemeath routes lists the API as it is now)\n" +
		"   (1 security, 2 breaking, 1 new or relaxed)\n"
	if got := Summary(changes, 2); got != want {
		t.Errorf("Summary:\n%s\nwant:\n%s", got, want)
	}
	if Summary(nil, 5) != "" {
		t.Error("no changes should print nothing")
	}
	if _, err := Compare([]byte("{"), []byte("{}")); err == nil {
		t.Error("a broken document should be an error")
	}
}

// A response that is a list: its fields are named "[].name".
func TestListResponses(t *testing.T) {
	list := func(props map[string]any, req ...any) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": props, "required": req}}
	}
	before := spec{response: list(map[string]any{"id": map[string]any{"type": "integer"}, "note": map[string]any{"type": "string"}}, "id")}
	after := spec{response: list(map[string]any{}, nil...)}
	assertChanges(t, compare(t, before, after), []string{
		`POST /things: response field "[].id" removed`,
		`POST /things: response field "[].note" removed (it was optional)`,
	})
}
