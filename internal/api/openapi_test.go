package api_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/pakistan-data/hijri/internal/api"
)

// A small checker for the part of JSON Schema that openapi.json uses: $ref,
// allOf, oneOf, type, enum, pattern, required, properties, additionalProperties,
// items, minItems, minimum and maximum. It exists so that the spec is tested
// against what the handlers really return, without a dependency.
type specDoc struct{ root map[string]any }

func loadSpec(t *testing.T) specDoc {
	t.Helper()
	var root map[string]any
	if err := json.Unmarshal(api.OpenAPI(), &root); err != nil {
		t.Fatalf("openapi.json: %v", err)
	}
	if root["openapi"] != "3.1.0" {
		t.Fatalf("openapi = %v", root["openapi"])
	}
	return specDoc{root}
}

// resolve follows a "$ref" such as "#/components/schemas/Date".
func (d specDoc) resolve(t *testing.T, node map[string]any) map[string]any {
	t.Helper()
	for {
		r, ok := node["$ref"].(string)
		if !ok {
			return node
		}
		cur := any(d.root)
		for _, seg := range strings.Split(strings.TrimPrefix(r, "#/"), "/") {
			m, ok := cur.(map[string]any)
			if !ok || m[seg] == nil {
				t.Fatalf("unresolvable $ref %s", r)
			}
			cur = m[seg]
		}
		node, ok = cur.(map[string]any)
		if !ok {
			t.Fatalf("$ref %s is not an object", r)
		}
	}
}

func (d specDoc) allowedKeys(t *testing.T, s map[string]any) (keys map[string]bool, open bool) {
	t.Helper()
	s = d.resolve(t, s)
	keys = map[string]bool{}
	if _, ok := s["additionalProperties"]; ok {
		open = true
	}
	if props, ok := s["properties"].(map[string]any); ok {
		for k := range props {
			keys[k] = true
		}
	}
	if all, ok := s["allOf"].([]any); ok {
		for _, b := range all {
			k, o := d.allowedKeys(t, b.(map[string]any))
			for name := range k {
				keys[name] = true
			}
			open = open || o
		}
	}
	return keys, open
}

func (d specDoc) validate(t *testing.T, schema map[string]any, v any, at string, checkUnknown bool) []string {
	t.Helper()
	schema = d.resolve(t, schema)
	var errs []string
	bad := func(format string, args ...any) { errs = append(errs, at+": "+fmt.Sprintf(format, args...)) }

	if all, ok := schema["allOf"].([]any); ok {
		for _, b := range all {
			errs = append(errs, d.validate(t, b.(map[string]any), v, at, false)...)
		}
	}
	if one, ok := schema["oneOf"].([]any); ok {
		matched := 0
		for _, b := range one {
			if len(d.validate(t, b.(map[string]any), v, at, true)) == 0 {
				matched++
			}
		}
		if matched != 1 {
			bad("matches %d of the oneOf branches, want 1 (value %v)", matched, v)
		}
	}
	if ty, ok := schema["type"]; ok {
		var types []string
		switch x := ty.(type) {
		case string:
			types = []string{x}
		case []any:
			for _, e := range x {
				types = append(types, e.(string))
			}
		}
		okType := false
		for _, want := range types {
			if jsonTypeIs(v, want) {
				okType = true
			}
		}
		if !okType {
			bad("type %T, want %v", v, types)
			return errs
		}
	}
	if enum, ok := schema["enum"].([]any); ok {
		found := false
		for _, e := range enum {
			if e == v {
				found = true
			}
		}
		if !found {
			bad("%v is not one of %v", v, enum)
		}
	}
	switch x := v.(type) {
	case string:
		if p, ok := schema["pattern"].(string); ok && !regexp.MustCompile(p).MatchString(x) {
			bad("%q does not match %s", x, p)
		}
	case float64:
		if m, ok := schema["minimum"].(float64); ok && x < m {
			bad("%v is below %v", x, m)
		}
		if m, ok := schema["maximum"].(float64); ok && x > m {
			bad("%v is above %v", x, m)
		}
	case []any:
		if m, ok := schema["minItems"].(float64); ok && float64(len(x)) < m {
			bad("%d items, want at least %v", len(x), m)
		}
		if items, ok := schema["items"].(map[string]any); ok {
			for i, e := range x {
				errs = append(errs, d.validate(t, items, e, at+"["+strconv.Itoa(i)+"]", true)...)
			}
		}
	case map[string]any:
		if req, ok := schema["required"].([]any); ok {
			for _, r := range req {
				if _, present := x[r.(string)]; !present {
					bad("missing required %q", r)
				}
			}
		}
		props, _ := schema["properties"].(map[string]any)
		extra, _ := schema["additionalProperties"].(map[string]any)
		for k, val := range x {
			switch {
			case props[k] != nil:
				errs = append(errs, d.validate(t, props[k].(map[string]any), val, at+"."+k, true)...)
			case extra != nil:
				errs = append(errs, d.validate(t, extra, val, at+"."+k, true)...)
			}
		}
		_, hasProps := schema["properties"]
		_, hasAll := schema["allOf"]
		if checkUnknown && (hasProps || hasAll) {
			keys, open := d.allowedKeys(t, schema)
			if !open {
				for k := range x {
					if !keys[k] {
						bad("undocumented property %q", k)
					}
				}
			}
		}
	}
	return errs
}

func jsonTypeIs(v any, want string) bool {
	switch want {
	case "null":
		return v == nil
	case "string":
		_, ok := v.(string)
		return ok
	case "boolean":
		_, ok := v.(bool)
		return ok
	case "array":
		_, ok := v.([]any)
		return ok
	case "object":
		_, ok := v.(map[string]any)
		return ok
	case "number":
		_, ok := v.(float64)
		return ok
	case "integer":
		f, ok := v.(float64)
		return ok && f == float64(int64(f))
	}
	return false
}

// exampleURL fills in a path template and the query parameters that have an
// example, taking each value from the spec.
func (d specDoc) exampleURL(t *testing.T, tmpl string, op map[string]any) string {
	t.Helper()
	path := tmpl
	var query []string
	params, _ := op["parameters"].([]any)
	for _, p := range params {
		p := d.resolve(t, p.(map[string]any))
		name, _ := p["name"].(string)
		ex, ok := p["example"].(string)
		if !ok {
			t.Fatalf("%s: parameter %s has no example", tmpl, name)
		}
		switch p["in"] {
		case "path":
			path = strings.ReplaceAll(path, "{"+name+"}", ex)
		case "query":
			// Use the API's canonical query spelling: parameters in the
			// order the spec lists them, and "/" left literal.
			query = append(query, name+"="+strings.ReplaceAll(url.QueryEscape(ex), "%2F", "/"))
		}
	}
	if strings.Contains(path, "{") {
		t.Fatalf("%s: path parameter without a definition: %s", tmpl, path)
	}
	if len(query) > 0 {
		path += "?" + strings.Join(query, "&")
	}
	return path
}

func specPaths(root map[string]any) []string {
	var out []string
	for p := range root["paths"].(map[string]any) {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// The spec and the index endpoint must list the same paths.
func TestOpenAPIPathsMatchIndex(t *testing.T) {
	d := loadSpec(t)
	ts := newServer(t)
	defer ts.Close()

	resp := get(t, ts, "/", nil)
	var idx struct {
		Endpoints []string `json:"endpoints"`
	}
	decode(t, resp, &idx)
	want := append([]string{"/"}, idx.Endpoints...)
	sort.Strings(want)
	got := specPaths(d.root)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("openapi.json paths:\n%s\nindex endpoints:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Request every documented path with the spec's own examples, and check that
// the status is documented and the body matches the documented schema.
func TestOpenAPIResponsesMatchHandlers(t *testing.T) {
	d := loadSpec(t)
	ts := newServerAt(t, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	defer ts.Close()

	for _, tmpl := range specPaths(d.root) {
		op := d.root["paths"].(map[string]any)[tmpl].(map[string]any)["get"].(map[string]any)
		target := d.exampleURL(t, tmpl, op)
		t.Run(tmpl, func(t *testing.T) {
			resp := get(t, ts, target, nil)
			body, err := io.ReadAll(resp.Body)
			closeBody(t, resp)
			if err != nil {
				t.Fatal(err)
			}
			responses := op["responses"].(map[string]any)
			status := strconv.Itoa(resp.StatusCode)
			if responses[status] == nil {
				t.Fatalf("GET %s: status %s is not documented", target, status)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s: status %s, want 200 for the documented example", target, status)
			}
			content := d.resolve(t, responses["200"].(map[string]any))["content"].(map[string]any)
			if strings.HasPrefix(resp.Header.Get("Content-Type"), "text/plain") {
				if content["text/plain"] == nil || strings.TrimSpace(string(body)) != "ok" {
					t.Errorf("GET %s: body %q", target, body)
				}
				return
			}
			schema := content["application/json"].(map[string]any)["schema"].(map[string]any)
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				t.Fatalf("GET %s: %v", target, err)
			}
			for _, e := range d.validate(t, schema, v, "$", true) {
				t.Errorf("GET %s: %s", target, e)
			}
			// ETag and Cache-Control are documented on every JSON 200.
			for _, h := range []string{"ETag", "Cache-Control"} {
				if resp.Header.Get(h) == "" {
					t.Errorf("GET %s: no %s header", target, h)
				}
			}
		})
	}
}

func requestMethod(t *testing.T, ts *httptest.Server, method, path string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, ts.URL+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// Every documented path has a head and an options operation, and the
// handlers answer those methods as documented, with no body.
func TestOpenAPIHeadAndOptionsMatchHandlers(t *testing.T) {
	d := loadSpec(t)
	ts := newServerAt(t, time.Date(2026, 12, 18, 12, 0, 0, 0, time.UTC))
	defer ts.Close()

	for _, tmpl := range specPaths(d.root) {
		item := d.root["paths"].(map[string]any)[tmpl].(map[string]any)
		getOp := item["get"].(map[string]any)
		for _, method := range []string{"get", "head"} {
			if op, ok := item[method].(map[string]any); ok {
				if responses := op["responses"].(map[string]any); responses["500"] == nil {
					t.Errorf("%s %s: 500 is not documented", strings.ToUpper(method), tmpl)
				}
			}
		}
		headOp, ok := item["head"].(map[string]any)
		if !ok {
			t.Errorf("%s: no head operation", tmpl)
			continue
		}
		optionsOp, ok := item["options"].(map[string]any)
		if !ok {
			t.Errorf("%s: no options operation", tmpl)
			continue
		}
		target := d.exampleURL(t, tmpl, getOp)
		for _, tc := range []struct {
			method string
			op     map[string]any
		}{
			{"HEAD", headOp},
			{"OPTIONS", optionsOp},
		} {
			t.Run(tmpl+"/"+tc.method, func(t *testing.T) {
				resp := requestMethod(t, ts, tc.method, target)
				body, err := io.ReadAll(resp.Body)
				closeBody(t, resp)
				if err != nil {
					t.Fatal(err)
				}
				if responses := tc.op["responses"].(map[string]any); responses[strconv.Itoa(resp.StatusCode)] == nil {
					t.Errorf("%s %s: status %d is not documented", tc.method, target, resp.StatusCode)
				}
				if len(body) != 0 {
					t.Errorf("%s %s: body %q, want empty", tc.method, target, body)
				}
			})
		}
	}
}

// The HTML variant of "/" is documented alongside the JSON one.
func TestOpenAPIIndexHTMLVariant(t *testing.T) {
	d := loadSpec(t)
	ts := newServer(t)
	defer ts.Close()

	op := d.root["paths"].(map[string]any)["/"].(map[string]any)["get"].(map[string]any)
	content := d.resolve(t, op["responses"].(map[string]any)["200"].(map[string]any))["content"].(map[string]any)
	if content["text/html"] == nil {
		t.Fatal("GET /: 200 does not document a text/html variant")
	}
	resp := get(t, ts, "/", map[string]string{"Accept": "text/html"})
	body, err := io.ReadAll(resp.Body)
	closeBody(t, resp)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET / (text/html): status %d", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("GET / (text/html): Content-Type %q", ct)
	}
	if !strings.HasPrefix(string(body), "<!doctype html>") {
		t.Errorf("GET / (text/html): body %q", string(body[:min(40, len(body))]))
	}
}

// Predicted days are schema-checked like confirmed ones: the spec examples
// are all confirmed, so a predicted shape (day 30 of the newest confirmed
// month, the first predicted month) must be exercised explicitly.
func TestOpenAPIHijriDayPredictedShapes(t *testing.T) {
	d := loadSpec(t)
	// The real data moves: the next confirmed month turns these predicted
	// shapes into confirmed ones. The fixed fixture keeps them true.
	ts := newServerWithFixtures(t)
	defer ts.Close()
	daySchema := map[string]any{"$ref": "#/components/schemas/HijriDay"}

	cases := []struct {
		path       string
		confidence string
		hops       int
	}{
		{"/v1/hijri/1448/07/01", "confirmed", 0},
		{"/v1/hijri/1448/07/29", "confirmed", 0},
		// Day 30 of the newest confirmed month: predicted, yet 0 hops.
		{"/v1/hijri/1448/07/30", "predicted", 0},
		{"/v1/hijri/1448/08/01", "predicted", 1},
		{"/v1/hijri/1448/08/15", "predicted", 1},
	}
	for _, c := range cases {
		t.Run(c.path, func(t *testing.T) {
			resp := get(t, ts, c.path, nil)
			body, err := io.ReadAll(resp.Body)
			closeBody(t, resp)
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("GET %s: status %d", c.path, resp.StatusCode)
			}
			var v any
			if err := json.Unmarshal(body, &v); err != nil {
				t.Fatalf("GET %s: %v", c.path, err)
			}
			for _, e := range d.validate(t, daySchema, v, "$", true) {
				t.Errorf("GET %s: %s", c.path, e)
			}
			m := v.(map[string]any)
			if m["confidence"] != c.confidence || int(m["prediction_hops"].(float64)) != c.hops {
				t.Errorf("GET %s: confidence %v, prediction_hops %v; want %q, %d",
					c.path, m["confidence"], m["prediction_hops"], c.confidence, c.hops)
			}
		})
	}
}

// Errors carry the documented envelope and one of the documented codes, and
// the status is documented for the route the probe hits.
func TestOpenAPIErrorsMatchHandlers(t *testing.T) {
	d := loadSpec(t)
	ts := newServer(t)
	defer ts.Close()
	errSchema := map[string]any{"$ref": "#/components/schemas/Error"}

	probes := []struct {
		path   string
		status int
	}{
		{"/v1/nope", http.StatusNotFound},
		{"/v1/hijri/14", http.StatusBadRequest},
		{"/v1/hijri/1446/13", http.StatusBadRequest},
		{"/v1/hijri/1446/01", http.StatusUnprocessableEntity},
		{"/v1/hijri/1448/06/30", http.StatusUnprocessableEntity},
		{"/v1/convert", http.StatusBadRequest},
		{"/v1/convert?from=julian&date=2026-01-01", http.StatusBadRequest},
		{"/v1/today?tz=Nope/Zone", http.StatusBadRequest},
		{"/v1/today?x=1", http.StatusBadRequest},
		{"/v1/meta?x=1", http.StatusBadRequest},
		{"/v1/overrides?x=1", http.StatusBadRequest},
	}
	for _, p := range probes {
		resp := get(t, ts, p.path, nil)
		body, _ := io.ReadAll(resp.Body)
		closeBody(t, resp)
		if resp.StatusCode != p.status {
			t.Errorf("GET %s: status %d, want %d (%s)", p.path, resp.StatusCode, p.status, body)
			continue
		}
		// The returned status must also be documented for the route, on
		// GET and HEAD: the rest of the suite only checks that returned
		// statuses are documented, never the reverse, so without this a
		// probe passes even if the declaration is removed. "/v1/nope"
		// has no route to check against.
		route := strings.SplitN(p.path, "?", 2)[0]
		if item, ok := d.root["paths"].(map[string]any)[route].(map[string]any); ok {
			for _, method := range []string{"get", "head"} {
				op, ok := item[method].(map[string]any)
				if !ok {
					continue
				}
				if op["responses"].(map[string]any)[strconv.Itoa(p.status)] == nil {
					t.Errorf("%s %s: status %d is not documented", strings.ToUpper(method), route, p.status)
				}
			}
		}
		var v any
		if err := json.Unmarshal(body, &v); err != nil {
			t.Errorf("GET %s: %v", p.path, err)
			continue
		}
		for _, e := range d.validate(t, errSchema, v, "$", true) {
			t.Errorf("GET %s: %s", p.path, e)
		}
	}

	// HEAD rejects a query on the three no-query routes too. The
	// declarations are already checked above (GET and HEAD); this pins
	// the behaviour, with an empty body as HEAD requires.
	for _, path := range []string{"/v1/today?x=1", "/v1/meta?x=1", "/v1/overrides?x=1"} {
		resp := requestMethod(t, ts, http.MethodHead, path)
		body, err := io.ReadAll(resp.Body)
		closeBody(t, resp)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("HEAD %s: status %d, want %d", path, resp.StatusCode, http.StatusBadRequest)
		}
		if len(body) != 0 {
			t.Errorf("HEAD %s: body %q, want empty", path, body)
		}
	}

	resp, err := http.Post(ts.URL+"/v1/meta", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	closeBody(t, resp)
	var v any
	_ = json.Unmarshal(body, &v)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("POST: status %d", resp.StatusCode)
	}
	for _, e := range d.validate(t, errSchema, v, "$", true) {
		t.Errorf("POST: %s", e)
	}
}
