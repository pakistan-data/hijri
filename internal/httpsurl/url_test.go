package httpsurl

import (
	"strings"
	"testing"
)

func TestValidate(t *testing.T) {
	for _, raw := range []string{
		"https://api.github.com/repos/o/r/contents/f?ref=main",
		"https://example.com/feed",
		"https://127.0.0.1:8443/feed",
	} {
		if err := Validate(raw); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", raw, err)
		}
	}

	cases := map[string]string{
		"http://example.com/feed":           "must be https",
		"https://":                          "missing host",
		"https:///feed":                     "missing host",
		"https://user:pass@example.com/f":   "credentials",
		"https://example.com:notaport/feed": "unparseable URL",
		"not a url":                         "must be https",
	}
	for raw, want := range cases {
		err := Validate(raw)
		if err == nil {
			t.Errorf("Validate(%q) = nil, want error containing %q", raw, want)
			continue
		}
		if !strings.Contains(err.Error(), want) {
			t.Errorf("Validate(%q) = %v, want error containing %q", raw, err, want)
		}
		if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "pass") {
			t.Errorf("Validate(%q) error leaks input: %v", raw, err)
		}
	}

	secretErr := Validate("https://user:SECRET@example.com/feed")
	if secretErr == nil || strings.Contains(secretErr.Error(), "SECRET") {
		t.Errorf("credentials error = %v, must not leak the URL", secretErr)
	}
}
