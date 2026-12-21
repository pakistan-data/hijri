// Package site renders a static JSON copy of the API, to be hosted apart from
// the live server and used when that is unavailable.
//
// Each file is the body the API handler returns for the same path, plus
// ".json", so the two cannot differ in shape or, given the same data, in dates.
// /v1/today, /v1/convert and /v1/hijri/{yyyy}/{mm}/{dd} depend on the request
// and have no static form. The one file with no live counterpart is
// v1/openapi.json, the description of the API, which is not listed in the index.
package site

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"

	"github.com/pakistan-data/hijri/internal/api"
	"github.com/pakistan-data/hijri/internal/audit"
	"github.com/pakistan-data/hijri/internal/hijri"
	"github.com/pakistan-data/hijri/internal/overrides"
)

// index lists what the copy holds. The live API has no such route.
type index struct {
	DataHash       string   `json:"data_hash"`
	From           string   `json:"from"`
	To             string   `json:"to"`
	HijriYears     []int    `json:"hijri_years"`
	GregorianYears []int    `json:"gregorian_years"`
	Files          []string `json:"files"`
}

const indexHTML = `<!doctype html>
<meta charset="utf-8">
<title>hijri static JSON</title>
<p>Static copy of the hijri API. See <a href="v1/index.json">v1/index.json</a> for the files
and <a href="v1/openapi.json">v1/openapi.json</a> for the OpenAPI description.</p>
`

// Build writes the static copy of set into dir. It replaces dir/v1 and
// dir/index.html and leaves anything else in dir alone. Data that fails the
// audit is not published.
func Build(set *overrides.Set, dir, version string) error {
	if errs := audit.Check(set); len(errs) > 0 {
		return fmt.Errorf("overrides fail audit: %v", errs)
	}
	resolver := hijri.NewResolver(set, hijri.TabularPredictor{})
	sum, ok := resolver.Summary()
	if !ok {
		return fmt.Errorf("no confirmed months in the data")
	}
	first, err := resolver.Resolve(sum.From)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", sum.From, err)
	}
	last, err := resolver.Resolve(sum.To)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", sum.To, err)
	}

	if err := os.RemoveAll(filepath.Join(dir, "v1")); err != nil {
		return err
	}
	w := writer{handler: api.New(resolver, api.WithVersion(version)).Handler(), dir: dir}
	idx := index{DataHash: sum.Hash, From: sum.From.String(), To: sum.To.String()}

	for _, route := range []string{"/v1/meta", "/v1/overrides"} {
		if _, err := w.route(route, false); err != nil {
			return err
		}
	}
	for y := first.Hijri.Year; y <= last.Hijri.Year; y++ {
		found, err := w.route(fmt.Sprintf("/v1/hijri/%04d", y), true)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		idx.HijriYears = append(idx.HijriYears, y)
		for m := 1; m <= 12; m++ {
			if _, err := w.route(fmt.Sprintf("/v1/hijri/%04d/%02d", y, m), true); err != nil {
				return err
			}
		}
	}
	for y := sum.From.Year; y <= sum.To.Year; y++ {
		year := strconv.Itoa(y)
		found, err := w.route("/v1/gregorian/"+year, true)
		if err != nil {
			return err
		}
		if !found {
			continue
		}
		idx.GregorianYears = append(idx.GregorianYears, y)
		for m := 1; m <= 12; m++ {
			if _, err := w.route(fmt.Sprintf("/v1/gregorian/%s/%02d", year, m), true); err != nil {
				return err
			}
		}
	}

	idx.Files = w.files
	body, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	if err := w.write("v1/index.json", append(body, '\n')); err != nil {
		return err
	}
	if err := w.write("v1/openapi.json", api.OpenAPI()); err != nil {
		return err
	}
	return w.write("index.html", []byte(indexHTML))
}

type writer struct {
	handler http.Handler
	dir     string
	files   []string
}

// route saves the API's answer for path. With optional set, a path outside the
// coverage range (422) is skipped; any other failure is an error.
func (w *writer) route(path string, optional bool) (bool, error) {
	rec := httptest.NewRecorder()
	w.handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	switch {
	case rec.Code == http.StatusOK:
	case optional && rec.Code == http.StatusUnprocessableEntity:
		return false, nil
	default:
		return false, fmt.Errorf("GET %s: status %d: %s", path, rec.Code, rec.Body)
	}
	name := path[1:] + ".json"
	w.files = append(w.files, name)
	return true, w.write(name, rec.Body.Bytes())
}

func (w *writer) write(name string, body []byte) error {
	full := filepath.Join(w.dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return err
	}
	return os.WriteFile(full, body, 0o644)
}
