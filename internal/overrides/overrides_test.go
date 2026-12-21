package overrides

import (
	"errors"
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/date"
)

const validThree = `{
  "1448-04-01": {"date": "2026-09-13", "sources": ["https://a.example/1"]},
  "1448-05-01": {"date": "2026-10-13", "sources": ["https://b.example/2"]},
  "1448-06-01": {"date": "2026-11-12", "sources": ["https://c.example/3"]}
}`

func TestParseValid(t *testing.T) {
	s, err := Parse([]byte(validThree))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if s.Len() != 3 {
		t.Fatalf("Len = %d, want 3", s.Len())
	}
	first, ok := s.First()
	if !ok || first.Hijri != (HijriMonth{Year: 1448, Month: 4}) {
		t.Errorf("First = %+v, want 1448-04", first)
	}
	last, ok := s.Latest()
	if !ok || last.Start != (date.Date{Year: 2026, Month: 11, Day: 12}) {
		t.Errorf("Latest = %+v, want 2026-11-12", last)
	}
	got, ok := s.Lookup(1448, 5)
	if !ok || got.Start != (date.Date{Year: 2026, Month: 10, Day: 13}) {
		t.Errorf("Lookup(1448, 5) = %+v, %v", got, ok)
	}
}

func TestEntriesReturnsDeepCopy(t *testing.T) {
	s, err := Parse([]byte(validThree))
	if err != nil {
		t.Fatal(err)
	}
	entries := s.Entries()
	entries[1].Sources[0] = "https://evil.example/"
	entries[1].Start = date.Date{Year: 2030, Month: 1, Day: 1}

	got, ok := s.Lookup(1448, 5)
	if !ok || got.Sources[0] != "https://b.example/2" || got.Start.String() != "2026-10-13" {
		t.Errorf("Lookup after mutating Entries = %+v, want the set unchanged", got)
	}
}

func TestParseRejects(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantSub string // substring that must appear in the error
	}{
		{
			name:    "malformed json",
			input:   `{`,
			wantSub: "parsing overrides",
		},
		{
			name:    "bad key shape",
			input:   `{"1448-06": {"date": "2026-11-12", "sources": ["https://a"]}}`,
			wantSub: "key must be YYYY-MM-01",
		},
		{
			name:    "bad month in key",
			input:   `{"1448-13-01": {"date": "2026-11-12", "sources": ["https://a"]}}`,
			wantSub: "invalid month",
		},
		{
			name:    "day not 01",
			input:   `{"1448-06-15": {"date": "2026-11-12", "sources": ["https://a"]}}`,
			wantSub: "day must be 01",
		},
		{
			name:    "invalid date",
			input:   `{"1448-06-01": {"date": "2026-02-30", "sources": ["https://a"]}}`,
			wantSub: "invalid date",
		},
		{
			name:    "missing sources",
			input:   `{"1448-06-01": {"date": "2026-11-12", "sources": []}}`,
			wantSub: "at least one source",
		},
		{
			name:    "non-https source",
			input:   `{"1448-06-01": {"date": "2026-11-12", "sources": ["http://a"]}}`,
			wantSub: "must be https",
		},
		{
			name:    "missing host",
			input:   `{"1448-06-01": {"date": "2026-11-12", "sources": ["https://"]}}`,
			wantSub: "missing host",
		},
		{
			name:    "unpadded month",
			input:   `{"1448-6-01": {"date": "2026-11-12", "sources": ["https://a"]}}`,
			wantSub: "invalid month",
		},
		{
			name:    "unpadded year",
			input:   `{"448-06-01": {"date": "2026-11-12", "sources": ["https://a"]}}`,
			wantSub: "invalid year",
		},
		{
			name: "non-monotonic",
			input: `{
				"1448-06-01": {"date": "2026-11-12", "sources": ["https://a"]},
				"1448-05-01": {"date": "2026-12-13", "sources": ["https://b"]}
			}`,
			wantSub: "non-monotonic",
		},
		{
			name: "31-day gap",
			input: `{
				"1448-06-01": {"date": "2026-11-12", "sources": ["https://a"]},
				"1448-07-01": {"date": "2026-12-13", "sources": ["https://b"]}
			}`,
			wantSub: "expected 29–30",
		},
		{
			name: "28-day gap",
			input: `{
				"1448-06-01": {"date": "2026-11-12", "sources": ["https://a"]},
				"1448-07-01": {"date": "2026-12-10", "sources": ["https://b"]}
			}`,
			wantSub: "expected 29–30",
		},
		{
			name: "missing month",
			input: `{
				"1448-06-01": {"date": "2026-11-12", "sources": ["https://a"]},
				"1448-08-01": {"date": "2027-01-10", "sources": ["https://b"]}
			}`,
			wantSub: "missing",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.input))
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !strings.Contains(err.Error(), c.wantSub) {
				t.Errorf("error %q does not contain %q", err.Error(), c.wantSub)
			}
			var ve *ValidationError
			if !errors.As(err, &ve) && c.name != "malformed json" {
				t.Errorf("error is not *ValidationError (got %T)", err)
			}
		})
	}
}

func FuzzParseNoPanic(f *testing.F) {
	f.Add([]byte(`{}`))
	f.Add([]byte(`{"1448-06-01":{"date":"2026-11-12","sources":["https://a"]}}`))
	f.Add([]byte(`not json`))
	f.Add([]byte(`{"1448-06-01":{"date":"2026-11-12","sources":[]}}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		// The parser must not panic on any input.
		_, _ = Parse(data)
	})
}

func FuzzParseInvariants(f *testing.F) {
	f.Add([]byte(validThree))
	f.Add([]byte(`{}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Parse(data)
		if err != nil {
			return
		}
		entries := s.Entries()
		for i := 1; i < len(entries); i++ {
			if entries[i].Start.Less(entries[i-1].Start) {
				t.Fatalf("entries not sorted by Start")
			}
			months := (entries[i].Hijri.Year*12 + entries[i].Hijri.Month) -
				(entries[i-1].Hijri.Year*12 + entries[i-1].Hijri.Month)
			days := entries[i].Start.ToJDN() - entries[i-1].Start.ToJDN()
			if days < 29*months || days > 30*months {
				t.Fatalf("invalid continuity: %d days over %d months", days, months)
			}
		}
	})
}

func TestParseStrict(t *testing.T) {
	cases := []struct{ name, input, wantSub string }{
		{"duplicate key", `{"1448-06-01":{"date":"2026-11-12","sources":["https://a"]},"1448-06-01":{"date":"2026-11-13","sources":["https://a"]}}`, "duplicate key"},
		{"duplicate field", `{"1448-06-01":{"date":"2026-11-12","date":"2026-11-13","sources":["https://a"]}}`, "duplicate field"},
		{"duplicate field, other case", `{"1448-06-01":{"date":"2026-11-12","Date":"2026-11-13","sources":["https://a"]}}`, "duplicate field"},
		{"wrong-case field", `{"1448-06-01":{"Date":"2026-11-12","sources":["https://a"]}}`, "unknown field"},
		{"unknown field", `{"1448-06-01":{"date":"2026-11-12","sources":["https://a"],"note":"x"}}`, "unknown field"},
		{"trailing data", `{} {}`, "after top-level"},
		{"lowest bad key reported", `{"1448-07-01":{"date":"x","sources":["https://a"]},"1448-06-15":{"date":"2026-11-12","sources":["https://a"]}}`, "1448-06-15"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Parse([]byte(c.input))
			if err == nil || !strings.Contains(err.Error(), c.wantSub) {
				t.Errorf("err = %v, want it to contain %q", err, c.wantSub)
			}
		})
	}
}

func TestAudit(t *testing.T) {
	s, err := Parse([]byte(`{
		"1448-05-01": {"date": "2026-10-13", "sources": ["https://news.google.com/rss/articles/x", "https://b.example/2"]},
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://www.a.example/1", "https://a.example/2"]}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	errs := s.Audit()
	if len(errs) != 2 {
		t.Fatalf("Audit() = %v, want 2 problems", errs)
	}
	if !strings.Contains(errs[0].Error(), "Google News redirect") ||
		!strings.Contains(errs[1].Error(), "duplicates host") {
		t.Errorf("Audit() = %v, want a Google redirect problem then a duplicate-host problem", errs)
	}
}

func TestAuditNeedsTwoSources(t *testing.T) {
	s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.Audit(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "at least 2") {
		t.Errorf("Audit() = %v, want one 'at least 2' problem", errs)
	}
}

// A trailing dot in one URL ("dawn.com.") must not make one outlet look like
// two independent sources, nor hide it from the Google-redirect check.
func TestAuditTrailingDotIsSameOutlet(t *testing.T) {
	s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": [
		"https://www.dawn.com/a",
		"https://www.dawn.com./b"
	]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.Audit(); len(errs) == 0 {
		t.Error("Audit() = no problems, want a duplicate-host error for the trailing-dot URL")
	}
}

// Outlets with one owner republish each other's copy, so two of them are not
// two independent sources.
func TestAuditNeedsIndependentOwners(t *testing.T) {
	for name, tc := range map[string]struct {
		sources string
		want    int
	}{
		"state media":             {`"https://www.app.com.pk/a", "https://www.radio.gov.pk/b"`, 1},
		"Jang group":              {`"https://www.geo.tv/a", "https://www.thenews.com.pk/b", "https://jang.com.pk/c"`, 1},
		"Express group":           {`"https://tribune.com.pk/a", "https://www.expressnews.tv/b"`, 1},
		"one family plus another": {`"https://www.app.com.pk/a", "https://www.radio.gov.pk/b", "https://www.dawn.com/c"`, 0},
		"two unrelated outlets":   {`"https://www.dawn.com/a", "https://www.nation.com.pk/b"`, 0},
	} {
		s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": [` + tc.sources + `]}}`))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		errs := s.Audit()
		if len(errs) != tc.want {
			t.Errorf("%s: Audit() = %v, want %d problem(s)", name, errs, tc.want)
			continue
		}
		if tc.want == 1 && !strings.Contains(errs[0].Error(), "share one owner") {
			t.Errorf("%s: Audit() = %v, want a shared-owner problem", name, errs)
		}
	}
}

// thenews.pk and thenews.com.pk are the same outlet.
func TestAuditResolvesHostAliases(t *testing.T) {
	s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://www.thenews.pk/story/1", "https://www.thenews.com.pk/latest/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.Audit(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Audit() = %v, want one duplicate-host problem", errs)
	}
}

func TestSetRawAndHash(t *testing.T) {
	s, err := Parse([]byte(validThree))
	if err != nil {
		t.Fatal(err)
	}
	if string(s.Raw()) != validThree {
		t.Error("Raw() must return the parsed JSON")
	}
	if h := s.Hash(); !strings.HasPrefix(h, "sha256:") || len(h) != len("sha256:")+64 {
		t.Errorf("Hash() = %q", h)
	}
}

// Subdomains of a known outlet are the same outlet.
func TestAuditResolvesSubdomains(t *testing.T) {
	s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://en.dailypakistan.com.pk/1", "https://dailypakistan.com.pk/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.Audit(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Audit() = %v, want one duplicate-host problem", errs)
	}
}

// Subdomains of an outlet that is not in the alias map are still one outlet.
func TestAuditResolvesUnknownSubdomains(t *testing.T) {
	s, err := Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://en.newoutlet.com.pk/1", "https://newoutlet.com.pk/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := s.Audit(); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Audit() = %v, want one duplicate-host problem", errs)
	}
}
