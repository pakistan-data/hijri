package site

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/api"
	"github.com/pakistan-data/hijri/internal/data"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

func TestBuildMatchesTheAPI(t *testing.T) {
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	stale := filepath.Join(dir, "v1", "stale.json")
	if err := os.MkdirAll(filepath.Dir(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Build(set, dir, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("stale file survived: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(dir, "v1", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var idx index
	if err := json.Unmarshal(raw, &idx); err != nil {
		t.Fatal(err)
	}
	if idx.DataHash != set.Hash() || len(idx.HijriYears) == 0 || len(idx.GregorianYears) == 0 {
		t.Fatalf("index = %+v", idx)
	}

	h := api.New(hijri.NewResolver(set, hijri.TabularPredictor{}), api.WithVersion("test")).Handler()
	for _, name := range idx.Files {
		got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		route := "/" + strings.TrimSuffix(name, ".json")
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, route, nil))
		if rec.Code != http.StatusOK || !bytes.Equal(got, rec.Body.Bytes()) {
			t.Errorf("%s differs from GET %s (status %d)", name, route, rec.Code)
		}
	}
}

// Every month in coverage must be in the copy, including the first and last.
func TestBuildCoversEveryGregorianMonth(t *testing.T) {
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Build(set, dir, "test"); err != nil {
		t.Fatal(err)
	}
	from, to, ok := hijri.NewResolver(set, hijri.TabularPredictor{}).Coverage()
	if !ok {
		t.Fatal("no coverage")
	}
	for d := from; !to.Less(d); d = d.AddDays(1) {
		if d.Day != 1 && d != from {
			continue
		}
		name := filepath.Join(dir, "v1", "gregorian", d.String()[:4], d.String()[5:7]+".json")
		if _, err := os.Stat(name); err != nil {
			t.Error(err)
		}
	}
}

// The OpenAPI description is published beside the data but is not an API route,
// so it stays out of the index that TestBuildMatchesTheAPI compares with the API.
func TestBuildWritesOpenAPI(t *testing.T) {
	set, err := overrides.Parse(data.OverridesJSON())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := Build(set, dir, "test"); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "v1", "openapi.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, api.OpenAPI()) || !json.Valid(got) {
		t.Error("v1/openapi.json is not the API's OpenAPI description")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "v1", "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "openapi") {
		t.Error("openapi.json must not be listed in index.json files")
	}
}
