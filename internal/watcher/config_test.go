package watcher

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	write := func(body string) string {
		p := filepath.Join(t.TempDir(), "feeds.yaml")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	c, err := LoadConfig(write("feeds:\n" +
		"  - url: https://a.example/f\n    publisher: a.example\n" +

		"  - url: https://b.example/f\n    publisher: b.example\n    enabled: false\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.Feeds[0].Enabled {
		t.Error("enabled must default to true")
	}
	if c.Feeds[1].Enabled {
		t.Error("enabled: false must be honoured")
	}

	for name, body := range map[string]string{
		"empty":         "feeds: []\n",
		"no url":        "feeds:\n  - publisher: a\n",
		"no publisher":  "feeds:\n  - url: https://a.example/f\n",
		"http":          "feeds:\n  - url: http://a.example/f\n    publisher: a\n",
		"no host":       "feeds:\n  - url: https://\n    publisher: a\n",
		"credentials":   "feeds:\n  - url: https://user:pass@a.example/f\n    publisher: a\n",
		"unknown field": "feeds:\n  - url: https://a.example/f\n    publisher: a\n    enable: false\n",
	} {
		if _, err := LoadConfig(write(body)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
}

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "feeds.yaml")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

const oneFeed = "  - url: https://a.example/f\n    publisher: a.example\n"

func TestLoadConfigStrictTopLevel(t *testing.T) {
	for name, body := range map[string]string{
		"unknown top-level key": "feeds:\n" + oneFeed + "extra: 1\n",
		"typo for feeds":        "feed:\n" + oneFeed,
		"second document":       "feeds:\n" + oneFeed + "---\nfeeds:\n" + oneFeed,
		"empty file":            "",
	} {
		if _, err := LoadConfig(writeConfig(t, body)); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	if _, err := LoadConfig(writeConfig(t, "feeds:\n"+oneFeed)); err != nil {
		t.Errorf("a plain valid file must load: %v", err)
	}
}

func TestLoadConfigWarnsWhenAllFeedsDisabled(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	defer slog.SetDefault(prev)

	const warning = "every feed is disabled"

	if _, err := LoadConfig(writeConfig(t, "feeds:\n"+oneFeed+"    enabled: false\n")); err != nil {
		t.Fatalf("all-disabled is a warning, not an error: %v", err)
	}
	if !strings.Contains(buf.String(), warning) {
		t.Errorf("want a warning, log was %q", buf.String())
	}

	buf.Reset()
	if _, err := LoadConfig(writeConfig(t, "feeds:\n"+oneFeed)); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(buf.String(), warning) {
		t.Errorf("unexpected warning for an enabled feed: %q", buf.String())
	}
}
