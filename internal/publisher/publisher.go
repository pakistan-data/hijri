// Package publisher canonicalizes news outlet names and hostnames so that the
// same outlet is never counted as two independent sources.
package publisher

import (
	"regexp"
	"strings"
)

// aliases maps lower-case outlet names and hostnames to one canonical domain.
var aliases = map[string]string{
	"dawn":                         "dawn.com",
	"dawn news":                    "dawn.com",
	"the news":                     "thenews.com.pk",
	"the news pakistan":            "thenews.com.pk",
	"the news international":       "thenews.com.pk",
	"thenews.pk":                   "thenews.com.pk",
	"business recorder":            "brecorder.com",
	"brecorder":                    "brecorder.com",
	"associated press of pakistan": "app.com.pk",
	"app":                          "app.com.pk",
	"the nation":                   "nation.com.pk",
	"nation":                       "nation.com.pk",
	"the nation (pakistan )":       "nation.com.pk",
	"the nation (pakistan)":        "nation.com.pk",
	"mm news":                      "mmnews.tv",
	"daily times":                  "dailytimes.com.pk",
	"propakistani":                 "propakistani.pk",
	"hum news":                     "humenglish.com",
	"hum news english":             "humenglish.com",
	"aaj english tv":               "aaj.tv",
	"aaj news":                     "aaj.tv",
	"dunya news":                   "dunyanews.tv",
	"geo":                          "geo.tv",
	"geo news":                     "geo.tv",
	"geo tv":                       "geo.tv",
	"jang":                         "jang.com.pk",
	"daily jang":                   "jang.com.pk",
	"express news":                 "expressnews.tv",
	"the express tribune":          "tribune.com.pk",
	"express tribune":              "tribune.com.pk",
	"arab news pk":                 "arabnews.pk",
	"arab news":                    "arabnews.pk",
	"samaa tv":                     "samaa.tv",
	"samaa":                        "samaa.tv",
	"daily pakistan":               "dailypakistan.com.pk",
	"daily pakistan global":        "dailypakistan.com.pk",
	"pakistan today":               "pakistantoday.com.pk",
	"radio pakistan":               "radio.gov.pk",
	"ptv news":                     "ptvnews.tv",
	"ptv":                          "ptv.com.pk",
	"pakistan television":          "ptv.com.pk",
	"ary news":                     "arynews.tv",
	"24newshd":                     "24newshd.tv",
	"24 news hd":                   "24newshd.tv",
	"daily ausaf":                  "dailyausaf.com",
	"bol news":                     "bolnews.com",
	"pakistan observer":            "pakobserver.net",
	"minute mirror":                "minutemirror.com.pk",
	"pakistan connect":             "thepakistanconnect.com",
	"khyber news":                  "khybernews.tv",
	// Must stay as its own identity: overrides.Audit detects Google News
	// redirects by this canonical host.
	"news.google.com": "news.google.com",
}

// canonicalSet is the set of canonical domains named by aliases.
var canonicalSet = func() map[string]struct{} {
	m := make(map[string]struct{}, len(aliases))
	for _, v := range aliases {
		m[v] = struct{}{}
	}
	return m
}()

var hostRe = regexp.MustCompile(`^[a-z0-9-]+(?:\.[a-z0-9-]+)+$`)

// multiLabelSuffixes are public suffixes with two labels, so en.example.com.pk
// reduces to example.com.pk rather than com.pk.
var multiLabelSuffixes = map[string]bool{
	"com.pk": true, "org.pk": true, "net.pk": true, "gov.pk": true, "edu.pk": true,
	"co.uk": true, "com.au": true, "co.in": true,
}

// registrableDomain reduces a hostname to its registrable domain.
func registrableDomain(host string) string {
	parts := strings.Split(host, ".")
	if len(parts) <= 2 {
		return host
	}
	if multiLabelSuffixes[strings.Join(parts[len(parts)-2:], ".")] {
		return strings.Join(parts[len(parts)-3:], ".")
	}
	return strings.Join(parts[len(parts)-2:], ".")
}

// Canonical returns the canonical identity of an outlet name or hostname:
// lower-cased, without a trailing dot or a leading "www.", with known aliases
// resolved, and with any subdomain of a known canonical outlet (en., urdu.,
// m., ...) collapsed onto that outlet.
func Canonical(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	// A trailing dot is a root-label artifact ("dawn.com."); without this it
	// survives every branch below, so one outlet would canonicalize as two
	// identities and overrides.Audit would count it as independent sources.
	n = strings.TrimRight(n, ".")
	n = strings.TrimPrefix(n, "www.")
	if c, ok := aliases[n]; ok {
		return c
	}
	best := ""
	for c := range canonicalSet {
		if strings.HasSuffix(n, "."+c) && len(c) > len(best) {
			best = c
		}
	}
	if best != "" {
		return best
	}
	if hostRe.MatchString(n) {
		return registrableDomain(n)
	}
	return n
}

// families maps canonical outlets to an ownership family. Outlets of one
// family republish each other's copy, so they count once for the two-source
// rule: state media (APP is the wire that Radio Pakistan and PTV draw on), the
// Jang group and the Express group. Extend only after verifying ownership.
var families = map[string]string{
	"app.com.pk": "state-media", "radio.gov.pk": "state-media",
	"ptv.com.pk": "state-media", "ptvnews.tv": "state-media",
	"thenews.com.pk": "jang", "geo.tv": "jang", "jang.com.pk": "jang",
	"tribune.com.pk": "express", "express.pk": "express", "expressnews.tv": "express",
	"brecorder.com": "business-recorder", "aaj.tv": "business-recorder",
}

// Family returns the ownership family of a canonical outlet (see families).
// An outlet that is not listed there is its own family.
func Family(canonical string) string {
	if f, ok := families[canonical]; ok {
		return f
	}
	return canonical
}
