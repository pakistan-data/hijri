package audit

import (
	"strings"
	"testing"

	"github.com/pakistan-data/hijri/internal/overrides"
)

func TestCheck(t *testing.T) {
	s, err := overrides.Parse([]byte(`{
		"1448-05-01": {"date": "2026-10-13", "sources": ["https://news.google.com/rss/articles/x", "https://b.example/2"]},
		"1448-06-01": {"date": "2026-11-12", "sources": ["https://www.a.example/1", "https://a.example/2"]}
	}`))
	if err != nil {
		t.Fatal(err)
	}

	errs := Check(s)
	if len(errs) != 2 {
		t.Fatalf("Check() = %v, want 2 problems", errs)
	}
	if !strings.Contains(errs[0].Error(), "Google News redirect") ||
		!strings.Contains(errs[1].Error(), "duplicates host") {
		t.Errorf("Check() = %v, want a Google redirect problem then a duplicate-host problem", errs)
	}
}

func TestCheckNeedsTwoSources(t *testing.T) {
	s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": ["https://a.example/1"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(s); len(errs) != 1 || !strings.Contains(errs[0].Error(), "at least 2") {
		t.Errorf("Check() = %v, want one 'at least 2' problem", errs)
	}
}

// A trailing dot in one URL ("dawn.com.") must not make one outlet look like
// two independent sources, nor hide it from the Google-redirect check.
func TestCheckTrailingDotIsSameOutlet(t *testing.T) {
	s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": [
		"https://www.dawn.com/a",
		"https://www.dawn.com./b"
	]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(s); len(errs) == 0 {
		t.Error("Check() = no problems, want a duplicate-host error for the trailing-dot URL")
	}
}

// Outlets with one owner republish each other's copy, so two of them are not
// two independent sources.
func TestCheckNeedsIndependentOwners(t *testing.T) {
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
		s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13", "sources": [` + tc.sources + `]}}`))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		errs := Check(s)
		if len(errs) != tc.want {
			t.Errorf("%s: Check() = %v, want %d problem(s)", name, errs, tc.want)
			continue
		}
		if tc.want == 1 && !strings.Contains(errs[0].Error(), "share one owner") {
			t.Errorf("%s: Check() = %v, want a shared-owner problem", name, errs)
		}
	}
}

// thenews.pk and thenews.com.pk are the same outlet.
func TestCheckResolvesHostAliases(t *testing.T) {
	s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://www.thenews.pk/story/1", "https://www.thenews.com.pk/latest/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(s); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Check() = %v, want one duplicate-host problem", errs)
	}
}

// Subdomains of a known outlet are the same outlet.
func TestCheckResolvesSubdomains(t *testing.T) {
	s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://en.dailypakistan.com.pk/1", "https://dailypakistan.com.pk/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(s); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Check() = %v, want one duplicate-host problem", errs)
	}
}

// Subdomains of an outlet that is not in the alias map are still one outlet.
func TestCheckResolvesUnknownSubdomains(t *testing.T) {
	s, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://en.newoutlet.com.pk/1", "https://newoutlet.com.pk/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(s); len(errs) != 1 || !strings.Contains(errs[0].Error(), "duplicates host") {
		t.Errorf("Check() = %v, want one duplicate-host problem", errs)
	}
}

// Sister outlets are distinct hosts but one family: with an independent
// third source the entry passes, and with only the sisters it does not.
func TestCheckSisterOutletsAreOneFamily(t *testing.T) {
	withIndependent, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://www.dawn.com/1", "https://dawnnews.tv/2", "https://www.nation.com.pk/3"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(withIndependent); len(errs) != 0 {
		t.Errorf("Check() = %v, want no problems", errs)
	}
	sistersOnly, err := overrides.Parse([]byte(`{"1448-05-01": {"date": "2026-10-13",
		"sources": ["https://www.dawn.com/1", "https://dawnnews.tv/2"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	if errs := Check(sistersOnly); len(errs) != 1 || !strings.Contains(errs[0].Error(), "all sources share one owner") {
		t.Errorf("Check() = %v, want one shared-owner problem", errs)
	}
}
