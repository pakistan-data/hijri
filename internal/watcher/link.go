package watcher

import (
	"net/url"
	"strings"
)

// isGoogleLink reports whether link points at news.google.com. Matching the
// parsed hostname, not a substring, keeps a direct publisher link whose path
// or query happens to mention news.google.com from being mistaken for a
// Google News redirect.
func isGoogleLink(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Hostname(), "news.google.com")
}
