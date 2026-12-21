package overrides

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"sort"
	"strings"

	"github.com/pakistan-data/hijri/internal/date"
	"github.com/pakistan-data/hijri/internal/httpsurl"
	"github.com/pakistan-data/hijri/internal/publisher"
)

// HijriMonth identifies a Hijri calendar month.
type HijriMonth struct {
	Year  int
	Month int
}

func (h HijriMonth) String() string {
	return fmt.Sprintf("%04d-%02d", h.Year, h.Month)
}

// Next returns the Hijri month that follows h, rolling the year at Dhul-Hijjah.
func (h HijriMonth) Next() HijriMonth {
	if h.Month == 12 {
		return HijriMonth{Year: h.Year + 1, Month: 1}
	}
	return HijriMonth{Year: h.Year, Month: h.Month + 1}
}

// Override is a single confirmed month start.
type Override struct {
	Hijri HijriMonth
	Start date.Date
	// Sources is shared with the immutable Set when returned by Lookup, First
	// or Latest; callers must not modify it. Entries returns a deep copy.
	Sources []string
}

// Set is an immutable, indexed collection of confirmed month starts. Safe
// for concurrent reads once returned by Parse.
type Set struct {
	entries []Override // sorted by Start ascending (which must match Hijri order)
	byKey   map[HijriMonth]Override
	raw     []byte // the JSON this set was parsed from
	hash    string // "sha256:<hex>" of raw
}

// ValidationError describes why a single override entry was rejected.
// Use errors.As to extract it.
type ValidationError struct {
	Key    string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("override %q: %s", e.Key, e.Reason)
}

// Parse parses and validates JSON-encoded override data.
//
// The expected schema is a JSON object keyed by "YYYY-MM-01" (Hijri, canonical
// zero-padded month, always day 01), each value carrying the Gregorian start
// date and one or more HTTPS sources. Parse accepts one source; Audit requires
// at least two independent publishers before data is served:
//
//	{
//	  "1448-06-01": {
//	    "date": "2026-11-12",
//	    "sources": ["https://..."]
//	  }
//	}
func Parse(raw []byte) (*Set, error) {
	doc, err := decodeStrict(raw)
	if err != nil {
		return nil, err
	}

	s := &Set{
		entries: make([]Override, 0, len(doc)),
		byKey:   make(map[HijriMonth]Override, len(doc)),
	}

	// Sorted so that, with several bad entries, the reported error is stable.
	keys := make([]string, 0, len(doc))
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, key := range keys {
		ov, err := parseEntry(key, doc[key])
		if err != nil {
			return nil, err
		}
		if existing, dup := s.byKey[ov.Hijri]; dup {
			// Unreachable from JSON: decodeStrict rejects duplicate keys and
			// parseHijriKey rejects non-canonical forms (e.g. "1448-6-01").
			// Kept as defense-in-depth for sets built programmatically.
			return nil, &ValidationError{
				Key: key,
				Reason: fmt.Sprintf(
					"duplicate Hijri month (also present as %s starting %s)",
					existing.Hijri, existing.Start),
			}
		}
		s.byKey[ov.Hijri] = ov
		s.entries = append(s.entries, ov)
	}

	sort.Slice(s.entries, func(i, j int) bool {
		return s.entries[i].Start.Less(s.entries[j].Start)
	})

	if err := validateContinuity(s.entries); err != nil {
		return nil, err
	}

	sum := sha256.Sum256(raw)
	s.raw = append([]byte(nil), raw...)
	s.hash = "sha256:" + hex.EncodeToString(sum[:])
	return s, nil
}

type rawEntry struct {
	Date    string   `json:"date"`
	Sources []string `json:"sources"`
}

func parseEntry(key string, r rawEntry) (Override, error) {
	hm, err := parseHijriKey(key)
	if err != nil {
		return Override{}, &ValidationError{Key: key, Reason: err.Error()}
	}

	start, err := parseISODate(r.Date)
	if err != nil {
		return Override{}, &ValidationError{Key: key, Reason: err.Error()}
	}

	if len(r.Sources) == 0 {
		return Override{}, &ValidationError{
			Key: key, Reason: "at least one source is required",
		}
	}
	for i, src := range r.Sources {
		if err := validateSource(src); err != nil {
			return Override{}, &ValidationError{
				Key:    key,
				Reason: fmt.Sprintf("source[%d]: %s", i, err),
			}
		}
	}

	return Override{Hijri: hm, Start: start, Sources: append([]string(nil), r.Sources...)}, nil
}

func parseHijriKey(key string) (HijriMonth, error) {
	parts := strings.Split(key, "-")
	if len(parts) != 3 {
		return HijriMonth{}, fmt.Errorf("key must be YYYY-MM-01")
	}
	y, err := parsePositiveInt(parts[0])
	if len(parts[0]) != 4 || err != nil || y < 1 {
		return HijriMonth{}, fmt.Errorf("invalid year %q", parts[0])
	}
	m, err := parsePositiveInt(parts[1])
	if len(parts[1]) != 2 || err != nil || m < 1 || m > 12 {
		return HijriMonth{}, fmt.Errorf("invalid month %q (use two digits)", parts[1])
	}
	if parts[2] != "01" {
		return HijriMonth{}, fmt.Errorf("day must be 01, got %q", parts[2])
	}
	return HijriMonth{Year: y, Month: m}, nil
}

func parseISODate(s string) (date.Date, error) { return date.Parse(s) }

func parsePositiveInt(s string) (int, error) {
	if s == "" {
		return 0, fmt.Errorf("empty")
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("non-digit")
		}
		n = n*10 + int(c-'0')
	}
	return n, nil
}

func validateSource(s string) error {
	return httpsurl.Validate(s)
}

// validateContinuity ensures that consecutive entries (in Gregorian order)
// move forward in Hijri time, and that the day delta matches the number of
// months skipped.
func validateContinuity(entries []Override) error {
	for i := 1; i < len(entries); i++ {
		prev := entries[i-1]
		cur := entries[i]
		monthsApart := (cur.Hijri.Year*12 + cur.Hijri.Month) -
			(prev.Hijri.Year*12 + prev.Hijri.Month)
		if monthsApart <= 0 {
			return &ValidationError{
				Key: cur.Hijri.String(),
				Reason: fmt.Sprintf(
					"non-monotonic: %s starts on %s, which follows %s starting %s",
					cur.Hijri, cur.Start, prev.Hijri, prev.Start),
			}
		}
		if monthsApart > 1 {
			return &ValidationError{
				Key: cur.Hijri.String(),
				Reason: fmt.Sprintf("gap: %d month(s) missing between %s and %s",
					monthsApart-1, prev.Hijri, cur.Hijri),
			}
		}
		days := cur.Start.ToJDN() - prev.Start.ToJDN()
		minDays := 29 * monthsApart
		maxDays := 30 * monthsApart
		if days < minDays || days > maxDays {
			return &ValidationError{
				Key: cur.Hijri.String(),
				Reason: fmt.Sprintf(
					"%d days after %s; expected %d–%d for %d month(s)",
					days, prev.Hijri, minDays, maxDays, monthsApart),
			}
		}
	}
	return nil
}

// Raw returns the JSON the set was parsed from. Callers must not modify it.
// Keeping it on the Set means the data, its hash and the bytes served by
// /v1/overrides always come from one immutable snapshot.
func (s *Set) Raw() []byte { return s.raw }

// Hash returns "sha256:<hex>" of Raw.
func (s *Set) Hash() string { return s.hash }

// Len returns the number of overrides in the set.
func (s *Set) Len() int { return len(s.entries) }

// Entries returns the overrides in ascending Gregorian order. The returned
// slice and each Sources slice are copies, so the caller may modify them
// without changing the set.
func (s *Set) Entries() []Override {
	out := make([]Override, len(s.entries))
	for i, e := range s.entries {
		out[i] = e
		out[i].Sources = append([]string(nil), e.Sources...)
	}
	return out
}

// Lookup returns the override for the given Hijri month, if present.
func (s *Set) Lookup(year, month int) (Override, bool) {
	ov, ok := s.byKey[HijriMonth{Year: year, Month: month}]
	return ov, ok
}

// First returns the earliest override.
func (s *Set) First() (Override, bool) {
	if len(s.entries) == 0 {
		return Override{}, false
	}
	return s.entries[0], true
}

// Latest returns the most recent override.
func (s *Set) Latest() (Override, bool) {
	if len(s.entries) == 0 {
		return Override{}, false
	}
	return s.entries[len(s.entries)-1], true
}

// decodeStrict decodes the top-level object rejecting duplicate keys (at the
// top level and, case-insensitively, inside each entry), unknown fields
// (matching the schema's additionalProperties: false) and trailing data.
func decodeStrict(raw []byte) (map[string]rawEntry, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))

	tok, err := dec.Token()
	if err != nil {
		return nil, fmt.Errorf("parsing overrides: %w", err)
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, fmt.Errorf("parsing overrides: top level must be a JSON object")
	}

	doc := make(map[string]rawEntry)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, fmt.Errorf("parsing overrides: %w", err)
		}
		key, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("parsing overrides: unexpected token %v", tok)
		}
		if _, dup := doc[key]; dup {
			return nil, &ValidationError{Key: key, Reason: "duplicate key"}
		}
		var val json.RawMessage
		if err := dec.Decode(&val); err != nil {
			return nil, &ValidationError{Key: key, Reason: err.Error()}
		}
		if err := checkNoDuplicateFields(val); err != nil {
			return nil, &ValidationError{Key: key, Reason: err.Error()}
		}
		var e rawEntry
		entryDec := json.NewDecoder(bytes.NewReader(val))
		entryDec.DisallowUnknownFields()
		if err := entryDec.Decode(&e); err != nil {
			return nil, &ValidationError{Key: key, Reason: err.Error()}
		}
		doc[key] = e
	}
	if _, err := dec.Token(); err != nil { // closing brace
		return nil, fmt.Errorf("parsing overrides: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parsing overrides: unexpected data after top-level object")
	}
	return doc, nil
}

// checkNoDuplicateFields rejects an object that repeats a field name.
// encoding/json keeps the last one silently, and it matches names
// case-insensitively, so "date" and "Date" count as the same field.
// Values that are not objects are left for the typed decode to reject.
func checkNoDuplicateFields(raw json.RawMessage) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil
	}
	seen := make(map[string]bool)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := tok.(string)
		if !ok {
			return fmt.Errorf("unexpected token %v", tok)
		}
		folded := strings.ToLower(key)
		if seen[folded] {
			return fmt.Errorf("duplicate field %q", key)
		}
		seen[folded] = true
		// encoding/json matches field names case-insensitively, so {"Date": ...}
		// would decode while overrides_schema.json rejects it. Names are exact.
		if key != "date" && key != "sources" {
			return fmt.Errorf("unknown field %q (field names are case-sensitive)", key)
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return err
		}
	}
	return nil
}

// Prev returns the Hijri month before h.
func (h HijriMonth) Prev() HijriMonth {
	if h.Month == 1 {
		return HijriMonth{Year: h.Year - 1, Month: 12}
	}
	return HijriMonth{Year: h.Year, Month: h.Month - 1}
}

// Audit reports problems that leave a set parseable but unfit to serve:
// fewer than two sources, Google News redirects instead of publisher URLs,
// a repeated outlet within one entry (hosts are compared after alias
// resolution, so thenews.pk and thenews.com.pk are the same outlet), and
// sources that all belong to one ownership family (publisher.Family), which
// republish each other's copy and so count once.
func (s *Set) Audit() []error {
	var errs []error
	for _, e := range s.entries {
		if len(e.Sources) < 2 {
			errs = append(errs, &ValidationError{Key: e.Hijri.String(),
				Reason: fmt.Sprintf("%d source(s); need at least 2 independent publishers", len(e.Sources))})
		}
		seen := make(map[string]bool)
		families := make(map[string]bool)
		for i, src := range e.Sources {
			u, err := url.Parse(src)
			if err != nil {
				continue // Parse already rejected unparseable URLs
			}
			host := publisher.Canonical(u.Hostname())
			if host == "news.google.com" {
				errs = append(errs, &ValidationError{Key: e.Hijri.String(),
					Reason: fmt.Sprintf("source[%d] is a Google News redirect; use the publisher URL", i)})
			}
			if seen[host] {
				errs = append(errs, &ValidationError{Key: e.Hijri.String(),
					Reason: fmt.Sprintf("source[%d] duplicates host %q; sources must be independent", i, host)})
			}
			seen[host] = true
			families[publisher.Family(host)] = true
		}
		// Only with two or more distinct outlets: a lone or repeated source
		// has already been reported above.
		if len(seen) >= 2 && len(families) < 2 {
			errs = append(errs, &ValidationError{Key: e.Hijri.String(),
				Reason: "all sources share one owner (for example APP and Radio Pakistan); add an independent outlet"})
		}
	}
	return errs
}
