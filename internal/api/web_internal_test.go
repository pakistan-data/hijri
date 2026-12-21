package api

import "testing"

func TestPrefersHTML(t *testing.T) {
	for _, tc := range []struct {
		accept string
		want   bool
	}{
		{"", false},
		{"*/*", false},
		{"application/json", false},
		{"text/html", true},
		{"TEXT/HTML", true},
		{"text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8", true}, // a browser
		{"text/*", false},
		{"text/html;q=0", false},
		{"text/html;q=abc", false},
		{"text/html;q=2", false},
		{"text/html; q=0.5", true},
		{"application/json, text/html", false}, // tie goes to JSON
		{"application/json;q=0.9, text/html", true},
		{"text/html;q=0.5, application/json", false},
		{"text/html;q=0.5, application/json;q=0.1", true},
		{"text/html;level=1;q=0.7", true},
	} {
		if got := prefersHTML(tc.accept); got != tc.want {
			t.Errorf("prefersHTML(%q) = %v, want %v", tc.accept, got, tc.want)
		}
	}
}
