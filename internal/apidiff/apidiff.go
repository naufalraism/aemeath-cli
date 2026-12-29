// Package apidiff compares two OpenAPI documents written by an Aemeath app
// (before and after a change to the code) and says what changed for the
// clients: what breaks them, what changes their security, and what is only
// new.
//
// It reads the subset of OpenAPI 3.0 that Aemeath writes (paths,
// parameters, JSON or form bodies, responses, components with $ref, allOf or
// anyOf around a $ref, nullable, the validation keywords), not every OpenAPI
// document. Its tests compare it with oasdiff on documents the framework
// generates.
package apidiff

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Level says how much a change matters to clients.
type Level int

const (
	// Info is a change no client notices unless it wants to: a new
	// endpoint, a new optional field, a rule made looser.
	Info Level = iota
	// Warning is a change that does not make a request fail but may change
	// what a client gets: a request field the server now ignores, an enum
	// value a client may not know.
	Warning
	// Breaking is a change that makes requests that worked fail, or gives
	// clients a response they do not expect.
	Breaking
	// Security is a change to who may call an endpoint.
	Security
)

// Change is one difference.
type Change struct {
	Level    Level
	Endpoint string // "POST /users"
	Message  string
}

func (c Change) String() string { return c.Endpoint + ": " + c.Message }

// Compare returns the changes from the document before to the document
// after, the most serious first, then by endpoint.
func Compare(before, after []byte) ([]Change, error) {
	var a, b doc
	if err := json.Unmarshal(before, &a.root); err != nil {
		return nil, fmt.Errorf("reading the earlier OpenAPI document: %w", err)
	}
	if err := json.Unmarshal(after, &b.root); err != nil {
		return nil, fmt.Errorf("reading the new OpenAPI document: %w", err)
	}
	d := &differ{a: &a, b: &b}
	d.compare()
	sort.SliceStable(d.out, func(i, j int) bool {
		if d.out[i].Level != d.out[j].Level {
			return d.out[i].Level > d.out[j].Level
		}
		return endpointLess(d.out[i].Endpoint, d.out[j].Endpoint)
	})
	return d.out, nil
}

// endpointLess orders by path, then by method in the usual order.
func endpointLess(x, y string) bool {
	mx, px, _ := strings.Cut(x, " ")
	my, py, _ := strings.Cut(y, " ")
	if px != py {
		return px < py
	}
	return methodRank(mx) < methodRank(my)
}

var methods = []string{"get", "post", "put", "patch", "delete", "head", "options"}

func methodRank(m string) int {
	if i := slices.Index(methods, strings.ToLower(m)); i >= 0 {
		return i
	}
	return len(methods)
}

type obj = map[string]any

type doc struct{ root obj }

// resolve follows a $ref into components/schemas.
func (d *doc) resolve(s obj) obj {
	ref, _ := s["$ref"].(string)
	if ref == "" {
		return s
	}
	name := strings.TrimPrefix(ref, "#/components/schemas/")
	comps, _ := d.root["components"].(obj)
	schemas, _ := comps["schemas"].(obj)
	t, _ := schemas[name].(obj)
	return t
}

// normalize unwraps what Aemeath puts around a schema: allOf with one
// member (a $ref with a description or nullable beside it), anyOf of a $ref
// and null (what it writes since v0.30.0 for one that may be null) and $ref. It
// returns the schema and whether it may be null.
func (d *doc) normalize(s obj) (obj, bool) {
	nullable, _ := s["nullable"].(bool)
	for {
		if all, ok := s["allOf"].([]any); ok && len(all) == 1 {
			inner, _ := all[0].(obj)
			if n, _ := inner["nullable"].(bool); n {
				nullable = true
			}
			s = inner
			continue
		}
		if choices, ok := s["anyOf"].([]any); ok && len(choices) == 2 && onlyNull(choices[1]) {
			s, _ = choices[0].(obj)
			nullable = true
			continue
		}
		break
	}
	r := d.resolve(s)
	if n, _ := r["nullable"].(bool); n {
		nullable = true
	}
	return r, nullable
}

type differ struct {
	a, b *doc
	out  []Change
}

func (d *differ) add(level Level, endpoint, format string, args ...any) {
	d.out = append(d.out, Change{level, endpoint, fmt.Sprintf(format, args...)})
}

func operations(root obj) map[string]obj {
	ops := map[string]obj{}
	paths, _ := root["paths"].(obj)
	for path, v := range paths {
		item, _ := v.(obj)
		for _, m := range methods {
			if op, ok := item[m].(obj); ok {
				ops[strings.ToUpper(m)+" "+path] = op
			}
		}
	}
	return ops
}

func (d *differ) compare() {
	before, after := operations(d.a.root), operations(d.b.root)
	for ep, op := range before {
		if _, ok := after[ep]; !ok {
			if dep, _ := op["deprecated"].(bool); dep {
				d.add(Breaking, ep, "removed (it was deprecated)")
			} else {
				d.add(Breaking, ep, "removed")
			}
		}
	}
	for ep, op := range after {
		old, ok := before[ep]
		if !ok {
			msg := "new endpoint"
			if secured(op) {
				msg += ", requires login"
			}
			d.add(Info, ep, "%s", msg)
			continue
		}
		d.operation(ep, old, op)
	}
}

func secured(op obj) bool {
	s, _ := op["security"].([]any)
	return len(s) > 0
}

func (d *differ) operation(ep string, a, b obj) {
	switch sa, sb := secured(a), secured(b); {
	case sa && !sb:
		d.add(Security, ep, "no longer requires login (RequireAuth was removed)")
	case !sa && sb:
		d.add(Breaking, ep, "now requires login: callers without a token get 401")
	}
	da, _ := a["deprecated"].(bool)
	db, _ := b["deprecated"].(bool)
	if !da && db {
		d.add(Info, ep, "now deprecated")
	}
	d.parameters(ep, a, b)
	d.body(ep, a, b)
	d.responses(ep, a, b)
}

func params(op obj) map[string]obj {
	out := map[string]obj{}
	list, _ := op["parameters"].([]any)
	for _, p := range list {
		po, _ := p.(obj)
		in, _ := po["in"].(string)
		name, _ := po["name"].(string)
		out[in+" parameter\x00"+name] = po
	}
	return out
}

func (d *differ) parameters(ep string, a, b obj) {
	pa, pb := params(a), params(b)
	for _, k := range sortedKeys(pa) {
		if _, ok := pb[k]; !ok {
			in, _ := pa[k]["in"].(string)
			if in == "path" {
				continue // the path itself changed, which is a removed endpoint
			}
			d.add(Warning, ep, "%s removed: the server now ignores it", paramLoc(k))
		}
	}
	for _, k := range sortedKeys(pb) {
		q := pb[k]
		p, ok := pa[k]
		reqB, _ := q["required"].(bool)
		if !ok {
			if reqB {
				d.add(Breaking, ep, "new required %s: requests without it get 422", paramLoc(k))
			} else {
				d.add(Info, ep, "new optional %s", paramLoc(k))
			}
			continue
		}
		reqA, _ := p["required"].(bool)
		switch {
		case !reqA && reqB:
			d.add(Breaking, ep, "%s is now required", paramLoc(k))
		case reqA && !reqB:
			d.add(Info, ep, "%s is now optional", paramLoc(k))
		}
		sa, _ := p["schema"].(obj)
		sb, _ := q["schema"].(obj)
		d.schema(ep, paramLoc(k), sa, sb, request, visits{})
	}
}

func paramLoc(k string) loc {
	kind, name, _ := strings.Cut(k, "\x00")
	return loc{kind, name}
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// bodySchema returns the request body's media type, schema and whether the
// body is required.
func bodySchema(op obj) (string, obj, bool) {
	rb, _ := op["requestBody"].(obj)
	if rb == nil {
		return "", nil, false
	}
	req, _ := rb["required"].(bool)
	content, _ := rb["content"].(obj)
	for _, ct := range sortedKeys(content) {
		mt, _ := content[ct].(obj)
		s, _ := mt["schema"].(obj)
		return ct, s, req
	}
	return "", nil, req
}

func (d *differ) body(ep string, a, b obj) {
	cta, sa, ra := bodySchema(a)
	ctb, sb, rb := bodySchema(b)
	switch {
	case cta == "" && ctb == "":
		return
	case cta == "":
		if rb {
			d.add(Breaking, ep, "now requires a request body (%s)", ctb)
		} else {
			d.add(Info, ep, "now accepts a request body (%s)", ctb)
		}
		return
	case ctb == "":
		d.add(Warning, ep, "no longer reads the request body: the server now ignores it")
		return
	case cta != ctb:
		d.add(Breaking, ep, "the request body is now %s instead of %s", ctb, cta)
		return
	}
	if !ra && rb {
		d.add(Breaking, ep, "the request body is now required")
	}
	d.schema(ep, loc{kind: "request body"}, sa, sb, request, visits{})
}

// success returns the first 2xx response code with its JSON schema (nil
// for a response without a body).
func success(op obj) (string, obj) {
	resps, _ := op["responses"].(obj)
	for _, code := range sortedKeys(resps) {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		r, _ := resps[code].(obj)
		content, _ := r["content"].(obj)
		for _, ct := range sortedKeys(content) {
			mt, _ := content[ct].(obj)
			s, _ := mt["schema"].(obj)
			return code, s
		}
		return code, nil
	}
	return "", nil
}

func (d *differ) responses(ep string, a, b obj) {
	ca, sa := success(a)
	cb, sb := success(b)
	if ca != cb && ca != "" && cb != "" {
		d.add(Info, ep, "answers %s instead of %s", cb, ca)
	}
	switch {
	case sa != nil && sb == nil:
		d.add(Breaking, ep, "the response no longer has a body")
	case sa == nil && sb != nil:
		d.add(Info, ep, "the response now has a body")
	case sa != nil:
		d.schema(ep, loc{kind: "response"}, sa, sb, response, visits{})
	}
}

// loc names a value in a message: a parameter, the body, or a field at a
// path inside them ("items[].name").
type loc struct {
	kind string // "query parameter", "request body", "request field", "response field", ...
	path string
}

func (l loc) String() string {
	if l.path == "" {
		return l.kind
	}
	return l.kind + " " + strconv.Quote(l.path)
}

func (l loc) child(name string, dir direction) loc {
	kind := l.kind
	if kind == "request body" || kind == "response" {
		kind = map[direction]string{request: "request field", response: "response field"}[dir]
	}
	if l.path == "" {
		return loc{kind, name}
	}
	return loc{kind, l.path + "." + name}
}

func (l loc) suffix(s string) loc {
	if l.path == "" {
		kind := l.kind
		if kind == "request body" || kind == "response" {
			return loc{kind, s}
		}
	}
	return loc{l.kind, l.path + s}
}

type direction int

const (
	request  direction = iota // the client sends it: stricter breaks
	response                  // the server sends it: less breaks
)

func typeOf(s obj) string {
	t, _ := s["type"].(string)
	if t == "" {
		if _, ok := s["properties"]; ok {
			return "object"
		}
	}
	if f, _ := s["format"].(string); f != "" && t == "string" {
		return t + " (" + f + ")"
	}
	return t
}

// schema compares one value (a field, a parameter, a body) seen from
// either side.
func (d *differ) schema(ep string, where loc, a, b obj, dir direction, seen visits) {
	a, na := d.a.normalize(a)
	b, nb := d.b.normalize(b)
	if a == nil || b == nil {
		return
	}
	ta, tb := typeOf(a), typeOf(b)
	// integer → number accepts more in a request; number → integer sends
	// a narrower value in a response. Neither breaks a client.
	widened := ta == "integer" && tb == "number" && dir == request
	narrowed := ta == "number" && tb == "integer" && dir == response
	if ta != tb && !widened && !narrowed {
		d.add(Breaking, ep, "%s: the type changed from %s to %s", where, describe(ta), describe(tb))
		return
	}
	switch {
	case !na && nb && dir == response:
		d.add(Breaking, ep, "%s: may now be null", where)
	case na && !nb && dir == request:
		d.add(Breaking, ep, "%s: null is no longer accepted", where)
	}
	d.enum(ep, where, a, b, dir)
	if dir == request {
		d.constraints(ep, where, a, b)
	}
	kind, _, _ := strings.Cut(ta, " ")
	if kind != "object" && kind != "array" {
		return
	}
	both := pair{reflect.ValueOf(a).Pointer(), reflect.ValueOf(b).Pointer()}
	if seen[both] < 0 || seen[both] == maxPlaces {
		return
	}
	places := seen[both] + 1
	seen[both] = -1
	if kind == "object" {
		d.object(ep, where, a, b, dir, seen)
	} else {
		ia, _ := a["items"].(obj)
		ib, _ := b["items"].(obj)
		d.schema(ep, where.suffix("[]"), ia, ib, dir, seen)
	}
	seen[both] = places
}

// visits says how often two objects or lists were compared below one body or
// parameter: a type can contain itself, and types that refer to each other
// are reached along very many paths. It is -1 while they are being compared.
// They themselves are the key, not their names: a type that was renamed
// has two.
type visits map[pair]int

type pair struct{ a, b uintptr }

// maxPlaces is in how many places of one body the same change is reported.
const maxPlaces = 10

func describe(t string) string {
	if t == "" {
		return "any"
	}
	return t
}

func required(s obj) map[string]bool {
	out := map[string]bool{}
	list, _ := s["required"].([]any)
	for _, r := range list {
		if n, ok := r.(string); ok {
			out[n] = true
		}
	}
	return out
}

func (d *differ) object(ep string, where loc, a, b obj, dir direction, seen visits) {
	pa, _ := a["properties"].(obj)
	pb, _ := b["properties"].(obj)
	ra, rb := required(a), required(b)
	for _, name := range sortedKeys(pa) {
		if _, ok := pb[name]; ok {
			continue
		}
		f := where.child(name, dir)
		switch {
		case dir == request:
			d.add(Warning, ep, "%s removed: the server now ignores it", f)
		case ra[name]:
			d.add(Breaking, ep, "%s removed", f)
		default:
			// It was optional (omitempty or a pointer): clients already had to
			// cope without it.
			d.add(Warning, ep, "%s removed (it was optional)", f)
		}
	}
	for _, name := range sortedKeys(pb) {
		f := where.child(name, dir)
		sb, _ := pb[name].(obj)
		sa, ok := pa[name].(obj)
		if !ok {
			switch {
			case dir == request && rb[name]:
				d.add(Breaking, ep, "new required %s: requests without it get 422", f)
			case dir == request:
				d.add(Info, ep, "new optional %s", f)
			default:
				d.add(Info, ep, "new %s", f)
			}
			continue
		}
		switch {
		case dir == request && !ra[name] && rb[name]:
			d.add(Breaking, ep, "%s is now required", f)
		case dir == request && ra[name] && !rb[name]:
			d.add(Info, ep, "%s is now optional", f)
		case dir == response && ra[name] && !rb[name]:
			d.add(Breaking, ep, "%s may now be missing", f)
		}
		d.schema(ep, f, sa, sb, dir, seen)
	}
	// A map: compare its values.
	aa, okA := a["additionalProperties"].(obj)
	ab, okB := b["additionalProperties"].(obj)
	if okA && okB {
		d.schema(ep, where.suffix("{}"), aa, ab, dir, seen)
	}
}

// onlyNull reports whether the schema allows null and nothing else.
func onlyNull(schema any) bool {
	s, _ := schema.(obj)
	enum, _ := s["enum"].([]any)
	return len(enum) == 1 && enum[0] == nil
}

// enumValues lists the values of an enum. A null among them is left out: it
// goes with "nullable", which is compared by itself.
func enumValues(s obj) []string {
	list, _ := s["enum"].([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v == nil {
			continue
		}
		b, _ := json.Marshal(v)
		out = append(out, string(b))
	}
	return out
}

func (d *differ) enum(ep string, where loc, a, b obj, dir direction) {
	ea, eb := enumValues(a), enumValues(b)
	if len(ea) == 0 && len(eb) == 0 {
		return
	}
	if len(ea) > 0 && len(eb) == 0 {
		if dir == response {
			d.add(Warning, ep, "%s: may now hold any value, not only %s", where, strings.Join(ea, ", "))
		} else {
			d.add(Info, ep, "%s: any value is now accepted, not only %s", where, strings.Join(ea, ", "))
		}
		return
	}
	if len(ea) == 0 {
		if dir == request {
			d.add(Breaking, ep, "%s: now only accepts %s", where, strings.Join(eb, ", "))
		}
		return
	}
	var gone, added []string
	for _, v := range ea {
		if !slices.Contains(eb, v) {
			gone = append(gone, v)
		}
	}
	for _, v := range eb {
		if !slices.Contains(ea, v) {
			added = append(added, v)
		}
	}
	if len(gone) > 0 {
		if dir == request {
			d.add(Breaking, ep, "%s: no longer accepts %s", where, strings.Join(gone, ", "))
		} else {
			d.add(Info, ep, "%s: no longer returns %s", where, strings.Join(gone, ", "))
		}
	}
	if len(added) > 0 {
		if dir == request {
			d.add(Info, ep, "%s: now also accepts %s", where, strings.Join(added, ", "))
		} else {
			d.add(Warning, ep, "%s: may now also be %s", where, strings.Join(added, ", "))
		}
	}
}

func num(s obj, key string) (float64, bool) {
	v, ok := s[key].(float64)
	return v, ok
}

func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'g', -1, 64)
}

// constraints compares the validation rules of a request value: a
// stricter rule refuses requests that were accepted.
func (d *differ) constraints(ep string, where loc, a, b obj) {
	type bound struct {
		key, label string
		lower      bool // a lower bound: raising it is stricter
	}
	for _, c := range []bound{
		{"minimum", "minimum", true}, {"maximum", "maximum", false},
		{"minLength", "min length", true}, {"maxLength", "max length", false},
		{"minItems", "min items", true}, {"maxItems", "max items", false},
		{"minProperties", "min entries", true}, {"maxProperties", "max entries", false},
	} {
		va, okA := num(a, c.key)
		vb, okB := num(b, c.key)
		switch {
		case okA && okB && va == vb:
			continue
		case !okA && !okB:
			continue
		case !okA:
			d.add(Breaking, ep, "%s: new %s %s", where, c.label, fmtNum(vb))
		case !okB:
			d.add(Info, ep, "%s: no %s any more (was %s)", where, c.label, fmtNum(va))
		case (vb > va) == c.lower:
			d.add(Breaking, ep, "%s: %s %s → %s", where, c.label, fmtNum(va), fmtNum(vb))
		default:
			d.add(Info, ep, "%s: %s %s → %s", where, c.label, fmtNum(va), fmtNum(vb))
		}
	}
	for _, key := range []string{"exclusiveMinimum", "exclusiveMaximum"} {
		xa, _ := a[key].(bool)
		xb, _ := b[key].(bool)
		if !xa && xb {
			d.add(Breaking, ep, "%s: the %s is now excluded", where, strings.TrimPrefix(strings.ToLower(key), "exclusive"))
		}
	}
	pa, _ := a["pattern"].(string)
	pb, _ := b["pattern"].(string)
	switch {
	case pa == pb:
	case pb == "":
		d.add(Info, ep, "%s: no pattern any more", where)
	default:
		d.add(Breaking, ep, "%s: the pattern changed to %s", where, pb)
	}
	xa, _ := a["x-accept"].([]any)
	xb, _ := b["x-accept"].([]any)
	if len(xb) > 0 && !reflect.DeepEqual(xa, xb) {
		d.add(Breaking, ep, "%s: accepted file types changed to %v", where, xb)
	}
}

var icons = map[Level]string{Security: "🔓", Breaking: "❌", Warning: "⚠️ ", Info: "➕"}

// Summary formats changes for the terminal, at most max lines of changes
// (0: all), followed by a count per level. It returns "" when there are
// none.
func Summary(changes []Change, max int) string {
	if len(changes) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("📋 API changes since the last build:\n")
	shown := changes
	if max > 0 && len(shown) > max {
		shown = shown[:max]
	}
	for _, c := range shown {
		b.WriteString("   ")
		b.WriteString(icons[c.Level])
		b.WriteString(" ")
		b.WriteString(c.String())
		b.WriteByte('\n')
	}
	if rest := len(changes) - len(shown); rest > 0 {
		fmt.Fprintf(&b, "   ... and %d more (aemeath routes lists the API as it is now)\n", rest)
	}
	count := map[Level]int{}
	for _, c := range changes {
		count[c.Level]++
	}
	var parts []string
	for _, l := range []struct {
		level Level
		name  string
	}{{Security, "security"}, {Breaking, "breaking"}, {Warning, "to check"}, {Info, "new or relaxed"}} {
		if n := count[l.level]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", n, l.name))
		}
	}
	fmt.Fprintf(&b, "   (%s)\n", strings.Join(parts, ", "))
	return b.String()
}
