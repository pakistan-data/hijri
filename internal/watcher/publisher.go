package watcher

import (
	"strings"

	"github.com/pakistan-data/hijri/internal/publisher"
)

// CanonicalPublisher resolves an outlet name or domain to its canonical identity.
func CanonicalPublisher(name string) string { return publisher.Canonical(name) }

// isAggregator reports whether a canonical publisher is empty or a news
// aggregator (Google News) rather than an outlet in its own right. The
// configured Google News feeds use labels such as "google news (en)"; an
// outlet merely starting with the same words is not an aggregator.
func isAggregator(pub string) bool {
	return pub == "" || pub == "news.google.com" || pub == "google news" ||
		(strings.HasPrefix(pub, "google news (") && strings.HasSuffix(pub, ")"))
}

// PublisherFamily resolves an outlet name to its ownership family: state media
// (APP, Radio Pakistan, PTV), the Jang group, the Express group and Business
// Recorder/Aaj are one family each; every other outlet is its own.
func PublisherFamily(name string) string { return publisher.Family(publisher.Canonical(name)) }
