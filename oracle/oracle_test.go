// Package oracle checks the CLI's API diff (internal/apidiff) against
// oasdiff, a mature OpenAPI diff tool. It is a module of its own so oasdiff
// and the framework stay out of the CLI's go.mod and binary.
//
//	cd oracle && go mod tidy && go test ./...
//
// It builds an API with the framework, mutates its OpenAPI document in
// random ways (a field added, a rule made stricter, a type changed, login
// removed, ...) and checks that both tools agree on which endpoints a
// change breaks.
package oracle

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/naufalraism/aemeath"
	"github.com/oasdiff/oasdiff/checker"
	"github.com/oasdiff/oasdiff/diff"
	"github.com/oasdiff/oasdiff/load"

	"github.com/naufalraism/aemeath-cli/internal/apidiff"
)

type Address struct {
	Street string `json:"street" validate:"required,max=100"`
	City   string `json:"city" validate:"required"`
	Zip    string `json:"zip,omitempty" validate:"len=5"`
}

type CreateUser struct {
	Name    string            `json:"name" validate:"required,min=2,max=50"`
	Email   string            `json:"email" validate:"required,email"`
	Age     int               `json:"age" validate:"min=18,max=130"`
	Role    string            `json:"role" validate:"oneof=admin member guest"`
	Tags    []string          `json:"tags,omitempty" validate:"max=10"`
	Address *Address          `json:"address,omitempty"`
	Meta    map[string]string `json:"meta,omitempty"`
}

type User struct {
	ID        int        `json:"id"`
	Name      string     `json:"name"`
	Email     string     `json:"email"`
	Role      string     `json:"role" validate:"oneof=admin member guest"`
	Address   *Address   `json:"address,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	DeletedAt *time.Time `json:"deleted_at,omitempty"`
}

type ListUsers struct {
	Limit  int    `query:"limit" validate:"gte=0,lte=100"`
	Offset int    `query:"offset" validate:"gte=0"`
	Q      string `query:"q" validate:"max=50"`
}

type ByID struct {
	ID int `path:"id"`
}

type UpdateUser struct {
	ID   int    `path:"id"`
	Name string `json:"name" validate:"required,max=50"`
}

func baseDocument(t *testing.T) []byte {
	t.Helper()
	app := aemeath.New()
	aemeath.GET(app, "/users", func(c *aemeath.Ctx, in ListUsers) ([]User, error) { return nil, nil })
	aemeath.POST(app, "/users", func(c *aemeath.Ctx, in CreateUser) (User, error) { return User{}, nil }, aemeath.Status(201))
	aemeath.GET(app, "/users/{id}", func(c *aemeath.Ctx, in ByID) (User, error) { return User{}, nil }, aemeath.RequireAuth())
	aemeath.PUT(app, "/users/{id}", func(c *aemeath.Ctx, in UpdateUser) (User, error) { return User{}, nil }, aemeath.RequireAuth())
	aemeath.DELETE(app, "/users/{id}", func(c *aemeath.Ctx, in ByID) (struct{}, error) { return struct{}{}, nil }, aemeath.Status(204))
	b, err := json.Marshal(app.OpenAPI(aemeath.Info{Title: "oracle", Version: "1"}))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

type obj = map[string]any

// mutation changes doc in place and reports what it did ("" when it found
// no place to apply).
type mutation struct {
	name string
	do   func(r *rand.Rand, doc obj) string
}

// node is a schema somewhere in the document, with whether a client
// sends it (request) or receives it.
type node struct {
	s       obj
	request bool
	where   string
}

// schemas lists the object schemas the document uses, inline and in
// components, with their side.
func schemas(doc obj) []node {
	var out []node
	comps := doc["components"].(obj)["schemas"].(obj)
	for _, name := range keys(comps) {
		s := comps[name].(obj)
		if _, ok := s["properties"]; !ok {
			continue
		}
		// Request types: the Create and Update bodies and what they use
		// (the framework names a type used on both sides AddressInput).
		req := strings.HasPrefix(name, "Create") || strings.HasPrefix(name, "Update") || strings.HasSuffix(name, "Input")
		out = append(out, node{s, req, name})
	}
	// The framework writes request bodies inline, in the operation.
	paths := doc["paths"].(obj)
	for _, p := range keys(paths) {
		item := paths[p].(obj)
		for _, m := range keys(item) {
			rb, _ := item[m].(obj)["requestBody"].(obj)
			content, _ := rb["content"].(obj)
			for _, ct := range keys(content) {
				if s, ok := content[ct].(obj)["schema"].(obj); ok {
					if _, ok := s["properties"]; ok {
						out = append(out, node{s, true, "body of " + strings.ToUpper(m) + " " + p})
					}
				}
			}
		}
	}
	return out
}

func keys(m obj) []string {
	k := make([]string, 0, len(m))
	for n := range m {
		k = append(k, n)
	}
	sort.Strings(k)
	return k
}

func pick[T any](r *rand.Rand, list []T) T { return list[r.IntN(len(list))] }

func props(s obj) obj { p, _ := s["properties"].(obj); return p }

func requiredList(s obj) []any { l, _ := s["required"].([]any); return l }

func scalarProps(s obj) []string {
	var out []string
	for _, k := range keys(props(s)) {
		p := props(s)[k].(obj)
		if t, _ := p["type"].(string); t == "string" || t == "integer" || t == "number" {
			out = append(out, k)
		}
	}
	return out
}

var mutations = []mutation{
	{"remove endpoint", func(r *rand.Rand, doc obj) string {
		paths := doc["paths"].(obj)
		p := pick(r, keys(paths))
		item := paths[p].(obj)
		m := pick(r, keys(item))
		delete(item, m)
		if len(item) == 0 {
			delete(paths, p)
		}
		return m + " " + p
	}},
	{"add endpoint", func(r *rand.Rand, doc obj) string {
		doc["paths"].(obj)[fmt.Sprintf("/new%d", r.IntN(100))] = obj{"get": obj{"responses": obj{"200": obj{"description": "OK"}}}}
		return "GET /new"
	}},
	{"toggle login", func(r *rand.Rand, doc obj) string {
		paths := doc["paths"].(obj)
		p := pick(r, keys(paths))
		item := paths[p].(obj)
		m := pick(r, keys(item))
		op := item[m].(obj)
		if _, ok := op["security"]; ok {
			delete(op, "security")
			return "remove login " + m + " " + p
		}
		op["security"] = []any{obj{"bearerAuth": []any{}}}
		return "add login " + m + " " + p
	}},
	{"add field", func(r *rand.Rand, doc obj) string {
		n := pick(r, schemas(doc))
		props(n.s)["extra"] = obj{"type": "string"}
		if r.IntN(2) == 0 {
			n.s["required"] = append(requiredList(n.s), "extra")
			return "add required field to " + n.where
		}
		return "add optional field to " + n.where
	}},
	{"remove field", func(r *rand.Rand, doc obj) string {
		n := pick(r, schemas(doc))
		k := pick(r, keys(props(n.s)))
		delete(props(n.s), k)
		n.s["required"] = slices.DeleteFunc(requiredList(n.s), func(v any) bool { return v == k })
		return "remove " + n.where + "." + k
	}},
	{"toggle required", func(r *rand.Rand, doc obj) string {
		n := pick(r, schemas(doc))
		k := pick(r, keys(props(n.s)))
		req := requiredList(n.s)
		if slices.Contains(req, any(k)) {
			n.s["required"] = slices.DeleteFunc(req, func(v any) bool { return v == k })
			return "make optional " + n.where + "." + k
		}
		n.s["required"] = append(req, k)
		return "make required " + n.where + "." + k
	}},
	{"change type", func(r *rand.Rand, doc obj) string {
		n := pick(r, schemas(doc))
		list := scalarProps(n.s)
		if len(list) == 0 {
			return ""
		}
		k := pick(r, list)
		p := props(n.s)[k].(obj)
		if p["type"] == "string" {
			props(n.s)[k] = obj{"type": "boolean"}
		} else {
			props(n.s)[k] = obj{"type": "string"}
		}
		return "retype " + n.where + "." + k
	}},
	{"change a bound", func(r *rand.Rand, doc obj) string {
		var cands []struct {
			p   obj
			key string
			at  string
		}
		for _, n := range schemas(doc) {
			for _, k := range keys(props(n.s)) {
				p := props(n.s)[k].(obj)
				for _, b := range []string{"maxLength", "minLength", "maximum", "minimum", "maxItems"} {
					if _, ok := p[b].(float64); ok {
						cands = append(cands, struct {
							p   obj
							key string
							at  string
						}{p, b, n.where + "." + k})
					}
				}
			}
		}
		if len(cands) == 0 {
			return ""
		}
		c := pick(r, cands)
		delta := float64(1 + r.IntN(5))
		if r.IntN(2) == 0 {
			delta = -delta
		}
		v := c.p[c.key].(float64) + delta
		if v < 0 && c.key != "minimum" && c.key != "maximum" {
			v = 0
		}
		if v == c.p[c.key].(float64) {
			return ""
		}
		c.p[c.key] = v
		return fmt.Sprintf("%s %+g on %s", c.key, delta, c.at)
	}},
	{"change an enum", func(r *rand.Rand, doc obj) string {
		for _, n := range schemas(doc) {
			for _, k := range keys(props(n.s)) {
				p := props(n.s)[k].(obj)
				if e, ok := p["enum"].([]any); ok {
					if r.IntN(2) == 0 && len(e) > 1 {
						p["enum"] = e[1:]
						return "drop enum value of " + n.where + "." + k
					}
					p["enum"] = append(slices.Clone(e), "extra")
					return "add enum value to " + n.where + "." + k
				}
			}
		}
		return ""
	}},
	{"query parameter", func(r *rand.Rand, doc obj) string {
		op := doc["paths"].(obj)["/users"].(obj)["get"].(obj)
		params, _ := op["parameters"].([]any)
		switch r.IntN(3) {
		case 0:
			op["parameters"] = append(params, obj{"name": "extra", "in": "query", "required": true, "schema": obj{"type": "string"}})
			return "add required query parameter"
		case 1:
			op["parameters"] = append(params, obj{"name": "extra", "in": "query", "schema": obj{"type": "string"}})
			return "add optional query parameter"
		}
		if len(params) == 0 {
			return ""
		}
		op["parameters"] = params[1:]
		return "remove a query parameter"
	}},
}

func clone(t *testing.T, b []byte) obj {
	var doc obj
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// oasdiffBreaking returns the endpoints oasdiff reports an error for.
func oasdiffBreaking(t *testing.T, a, b []byte) map[string][]string {
	t.Helper()
	loader := openapi3.NewLoader()
	loader.Context = context.Background()
	s1, err := load.NewSpecInfoFromData(loader, a, "before")
	if err != nil {
		t.Fatal(err)
	}
	s2, err := load.NewSpecInfoFromData(loader, b, "after")
	if err != nil {
		t.Fatal(err)
	}
	d, src, err := diff.GetPathsDiff(diff.NewConfig(), []*load.SpecInfo{s1}, []*load.SpecInfo{s2})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, c := range checker.CheckBackwardCompatibilityUntilLevel(checker.NewConfig(checker.GetAllChecks()), d, src, checker.ERR) {
		if c.GetLevel() == checker.ERR {
			ep := c.GetOperation() + " " + c.GetPath()
			out[ep] = append(out[ep], c.GetId())
		}
	}
	return out
}

func oursBreaking(t *testing.T, a, b []byte) map[string][]string {
	t.Helper()
	changes, err := apidiff.Compare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]string{}
	for _, c := range changes {
		if c.Level >= apidiff.Breaking {
			out[c.Endpoint] = append(out[c.Endpoint], c.Message)
		}
	}
	return out
}

// Where the two tools judge a change differently on purpose. Everything
// else must agree.
var knownDifferences = []struct {
	applies func(what string) bool
	why     string
}{
	{func(w string) bool { return strings.HasPrefix(w, "add login") },
		"oasdiff does not call a new login requirement breaking; callers without a token get 401 from then on, so the CLI does"},
	{func(w string) bool { return strings.Contains(w, "Address") },
		"the framework writes a pointer to a struct as allOf around a $ref; oasdiff does not look inside it, the CLI does (a field added to or removed from Address matters to clients)"},
	{func(w string) bool { return strings.Contains(w, "Error.") },
		"Error, ValidationError and FieldError are the framework's error bodies: an app cannot change them, so the CLI compares success responses only"},
}

func TestBreakingChangesAgreeWithOasdiff(t *testing.T) {
	base := baseDocument(t)
	disagree := map[string][]string{}
	runs := 0
	for i := 0; i < 2000; i++ {
		r := rand.New(rand.NewPCG(7, uint64(i)))
		doc := clone(t, base)
		m := pick(r, mutations)
		what := m.do(r, doc)
		if what == "" {
			continue
		}
		after, _ := json.Marshal(doc)
		theirs, ours := oasdiffBreaking(t, base, after), oursBreaking(t, base, after)
		runs++
		eps := map[string]bool{}
		for ep := range theirs {
			eps[ep] = true
		}
		for ep := range ours {
			eps[ep] = true
		}
		for ep := range eps {
			if (len(theirs[ep]) > 0) == (len(ours[ep]) > 0) {
				continue
			}
			known := false
			for _, k := range knownDifferences {
				known = known || k.applies(what)
			}
			if known {
				continue
			}
			key := m.name
			if len(disagree[key]) < 3 {
				disagree[key] = append(disagree[key], fmt.Sprintf("%s: %s\n      oasdiff: %v\n      CLI:     %v", what, ep, theirs[ep], ours[ep]))
			}
		}
	}
	t.Logf("%d mutated documents compared", runs)
	for _, k := range keys(func() obj {
		o := obj{}
		for k := range disagree {
			o[k] = nil
		}
		return o
	}()) {
		t.Errorf("%s:\n    %s", k, strings.Join(disagree[k], "\n    "))
	}
}
