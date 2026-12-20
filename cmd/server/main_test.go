package main

import (
	"net/http"
	"strings"
	"testing"
)

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

// OVERRIDES_URL and OVERRIDES_TOKEN are trimmed before use.
func TestOverridesFromEnvTrims(t *testing.T) {
	e, err := overridesFromEnv(envOf(map[string]string{
		"OVERRIDES_URL":   "  https://api.github.com/repos/o/r/contents/f?ref=main\n",
		"OVERRIDES_TOKEN": "\ttok \n",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if e.URL != "https://api.github.com/repos/o/r/contents/f?ref=main" || e.Token != "tok" || e.Warn != "" {
		t.Errorf("got %+v", e)
	}
}

// A non-https or malformed URL is fatal, and the error never carries the query
// (it may hold a credential).
func TestOverridesFromEnvRejectsBadURL(t *testing.T) {
	for _, u := range []string{
		"http://example.test/x?token=SECRET",
		"https:///x?token=SECRET",
		"https://user:pass@example.test/x?token=SECRET",
	} {
		_, err := overridesFromEnv(envOf(map[string]string{"OVERRIDES_URL": u}))
		if err == nil || !strings.Contains(err.Error(), "https") {
			t.Fatalf("OVERRIDES_URL=%q: err = %v, want an https error", u, err)
		}
		if strings.Contains(err.Error(), "SECRET") || strings.Contains(err.Error(), "pass") {
			t.Errorf("OVERRIDES_URL=%q: error leaks the URL: %v", u, err)
		}
	}
}

// A token without a URL is ignored loudly, not silently.
func TestOverridesFromEnvWarnsOnTokenWithoutURL(t *testing.T) {
	e, err := overridesFromEnv(envOf(map[string]string{"OVERRIDES_TOKEN": "tok"}))
	if err != nil {
		t.Fatal(err)
	}
	if e.URL != "" || e.Token != "" || !strings.Contains(e.Warn, "OVERRIDES_TOKEN") {
		t.Errorf("got %+v, want no refresh and a warning naming OVERRIDES_TOKEN", e)
	}
	if e, _ := overridesFromEnv(envOf(nil)); e.Warn != "" || e.URL != "" {
		t.Errorf("nothing set: got %+v, want a silent no-op", e)
	}
	if e, _ := overridesFromEnv(envOf(map[string]string{"OVERRIDES_URL": "   "})); e.URL != "" {
		t.Errorf("a blank URL must mean disabled, got %+v", e)
	}
}

func TestMaxHeaderBytesIsBounded(t *testing.T) {
	if maxHeaderBytes <= 0 || maxHeaderBytes >= http.DefaultMaxHeaderBytes {
		t.Errorf("maxHeaderBytes = %d, want a cap below net/http's default %d", maxHeaderBytes, http.DefaultMaxHeaderBytes)
	}
}

func TestListenAddr(t *testing.T) {
	for in, want := range map[string]string{"": ":8080", "  ": ":8080", "8080": ":8080", " 9090\n": ":9090"} {
		if got := listenAddr(envOf(map[string]string{"PORT": in})); got != want {
			t.Errorf("PORT=%q: got %q, want %q", in, got, want)
		}
	}
}

func TestBuildVersion(t *testing.T) {
	for _, tc := range []struct{ built, sha, want string }{
		{"dev", "", "dev"},
		{"dev", "abc", "dev"},
		{"dev", "0123456789abcdef", "0123456"},
		{"v0.1.0", "0123456789abcdef", "v0.1.0"},
	} {
		got := buildVersion(tc.built, func(string) string { return tc.sha })
		if got != tc.want {
			t.Errorf("buildVersion(%q, %q) = %q, want %q", tc.built, tc.sha, got, tc.want)
		}
	}
}
