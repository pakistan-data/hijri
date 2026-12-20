package watcher

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"

	"go.yaml.in/yaml/v3"

	"github.com/pakistan-data/hijri/internal/httpsurl"
)

// Feed is one configured news source.
type Feed struct {
	URL       string `yaml:"url"`
	Publisher string `yaml:"publisher"`
	Enabled   bool   `yaml:"enabled"`
}

// UnmarshalYAML makes `enabled` default to true when the key is omitted.
func (f *Feed) UnmarshalYAML(n *yaml.Node) error {
	// Node.Decode is lenient even under KnownFields, so check the keys here.
	if n.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(n.Content); i += 2 {
			switch k := n.Content[i].Value; k {
			case "url", "publisher", "enabled":
			default:
				return fmt.Errorf("line %d: unknown feed field %q (want url, publisher, enabled)", n.Content[i].Line, k)
			}
		}
	}
	type plain Feed
	p := plain{Enabled: true}
	if err := n.Decode(&p); err != nil {
		return err
	}
	*f = Feed(p)
	return nil
}

// Config is the parsed feeds.yaml.
type Config struct {
	// GoogleNews turns the built-in Google News searches on or off; omitted
	// means on. They use an unofficial RSS endpoint that can change or be
	// withdrawn, and their results link through news.google.com.
	GoogleNews *bool  `yaml:"google_news"`
	Feeds      []Feed `yaml:"feeds"`
}

// UsesGoogleNews reports whether the Google News searches are on.
func (c *Config) UsesGoogleNews() bool { return c.GoogleNews == nil || *c.GoogleNews }

// LoadConfig reads and validates a feeds.yaml file.
func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}

	// KnownFields rejects unknown top-level keys (a stray "foo:" or a typo such
	// as "feed:"). Unknown keys inside a feed are rejected by Feed.UnmarshalYAML,
	// because Node.Decode ignores KnownFields.
	var c Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	// A second document would be silently ignored otherwise.
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse config: unexpected second YAML document")
	}

	if len(c.Feeds) == 0 {
		return nil, fmt.Errorf("config: no feeds configured")
	}
	enabled := 0
	for i, f := range c.Feeds {
		if f.URL == "" {
			return nil, fmt.Errorf("config: feed[%d]: missing url", i)
		}
		if err := httpsurl.Validate(f.URL); err != nil {
			return nil, fmt.Errorf("config: feed[%d]: %w", i, err)
		}
		if f.Publisher == "" {
			return nil, fmt.Errorf("config: feed[%d]: missing publisher", i)
		}
		if f.Enabled {
			enabled++
		}
	}
	if enabled == 0 {
		if !c.UsesGoogleNews() {
			return nil, fmt.Errorf("config: nothing to read: every feed is disabled and google_news is false")
		}
		// Legal (the Google News queries are built in), but almost always a
		// mistake: the run would depend on Google News alone.
		slog.Warn("config: every feed is disabled; the watcher will rely on Google News alone", "path", path)
	}
	return &c, nil
}
