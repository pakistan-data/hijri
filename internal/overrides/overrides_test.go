package overrides

import (
	"errors"
	"strings"
	"testing"
	"time"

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

func TestCheckAnnounced(t *testing.T) {
	pkt := time.FixedZone("PKT", 5*3600)
	at := func(y, m, day, hour, minute int) time.Time {
		return time.Date(y, time.Month(m), day, hour, minute, 0, 0, pkt)
	}
	// validThree's last month (2026-11-12) follows 2026-10-13, so the
	// committee met on day 29 of the previous month: 2026-11-10, at 17:00.
	s, err := Parse([]byte(validThree))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAnnounced(at(2026, 11, 9, 20, 0)); err == nil || !strings.Contains(err.Error(), "cannot be announced before") {
		t.Errorf("day before the meeting: err = %v, want a refusal", err)
	}
	if err := s.CheckAnnounced(at(2026, 11, 10, 16, 59)); err == nil {
		t.Error("before the meeting hour on day 29: want a refusal")
	}
	if err := s.CheckAnnounced(at(2026, 11, 10, 17, 0)); err != nil {
		t.Errorf("at the meeting hour: err = %v, want nil", err)
	}
	// The same instant in UTC (12:00 UTC is 17:00 PKT) must be accepted,
	// pinning the zone handling rather than the wall-clock reading.
	if err := s.CheckAnnounced(time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)); err != nil {
		t.Errorf("17:00 PKT expressed in UTC: err = %v, want nil", err)
	}

	// A lone month has no predecessor to date the meeting from, so the
	// longest possible notice (two days) is assumed.
	single, err := Parse([]byte(`{
		"1448-07-01": {"date": "2026-12-11", "sources": ["https://a.example/1"]}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := single.CheckAnnounced(at(2026, 12, 8, 20, 0)); err == nil {
		t.Error("three days before a lone month's start: want a refusal")
	}
	if err := single.CheckAnnounced(at(2026, 12, 9, 16, 59)); err == nil {
		t.Error("before the meeting hour, two days before a lone month's start: want a refusal")
	}
	if err := single.CheckAnnounced(at(2026, 12, 9, 17, 0)); err != nil {
		t.Errorf("at the meeting hour, two days before a lone month's start: err = %v, want nil", err)
	}

	empty, err := Parse([]byte(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if err := empty.CheckAnnounced(at(2027, 1, 1, 0, 0)); err != nil {
		t.Errorf("empty set: err = %v, want nil", err)
	}
}
