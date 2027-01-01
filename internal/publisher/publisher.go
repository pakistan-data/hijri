// Package publisher canonicalizes news outlet names and hostnames so that the
// same outlet is never counted as two independent sources.
package publisher

import (
	"net"
	"regexp"
	"strings"

	"golang.org/x/net/publicsuffix"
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
	"mmnews":                       "mmnews.tv",
	"daily times":                  "dailytimes.com.pk",
	"propakistani":                 "propakistani.pk",
	"hum news":                     "humenglish.com",
	"hum news english":             "humenglish.com",
	"hum english":                  "humenglish.com",
	"nawaiwaqt":                    "nawaiwaqt.com.pk",
	"nawa-i-waqt":                  "nawaiwaqt.com.pk",
	"gnn":                          "gnnhd.tv",
	"92 news hd":                   "92newshd.tv",
	"urdu point":                   "urdupoint.com",
	"the current":                  "thecurrent.pk",
	"aaj english tv":               "aaj.tv",
	"aaj news":                     "aaj.tv",
	"aaj tv":                       "aaj.tv",
	"dunya news":                   "dunyanews.tv",
	"dunya":                        "dunyanews.tv",
	"geo":                          "geo.tv",
	"geo news":                     "geo.tv",
	"geo news english":             "geo.tv",
	"geo tv":                       "geo.tv",
	"geo urdu":                     "geo.tv",
	"jang":                         "jang.com.pk",
	"daily jang":                   "jang.com.pk",
	"express news":                 "expressnews.tv",
	// Bare "Express" is ambiguous between Express News and Daily Express,
	// but both are the Express group, so resolving it to one of them is
	// fail-closed at the family level that the two-source rule counts.
	"express":               "expressnews.tv",
	"daily express":         "express.pk",
	"the express tribune":   "tribune.com.pk",
	"express tribune":       "tribune.com.pk",
	"tribune":               "tribune.com.pk",
	"arab news pk":          "arabnews.pk",
	"arab news":             "arabnews.pk",
	"samaa tv":              "samaa.tv",
	"samaa":                 "samaa.tv",
	"daily pakistan":        "dailypakistan.com.pk",
	"daily pakistan global": "dailypakistan.com.pk",
	"pakistan today":        "pakistantoday.com.pk",
	"radio pakistan":        "radio.gov.pk",
	"ptv news":              "ptvnews.tv",
	"ptv":                   "ptv.com.pk",
	"pakistan television":   "ptv.com.pk",
	"ptv world":             "ptv.com.pk",
	"pakistan tv":           "ptv.com.pk",
	"ary news":              "arynews.tv",
	"ary":                   "arynews.tv",
	"24newshd":              "24newshd.tv",
	"24 news hd":            "24newshd.tv",
	"24 news":               "24newshd.tv",
	"24news":                "24newshd.tv",
	"daily ausaf":           "dailyausaf.com",
	"bol news":              "bolnews.com",
	"pakistan observer":     "pakobserver.net",
	"the pakistan observer": "pakobserver.net",
	"minute mirror":         "minutemirror.com.pk",
	"pakistan connect":      "thepakistanconnect.com",
	"the pakistan connect":  "thepakistanconnect.com",
	"khyber news":           "khybernews.tv",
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

// registrableDomain reduces a hostname to its registrable domain using the
// public suffix list. IP literals are returned unchanged so different
// addresses never collapse into one outlet.
func registrableDomain(host string) string {
	if net.ParseIP(host) != nil {
		return host
	}
	domain, err := publicsuffix.EffectiveTLDPlusOne(host)
	if err != nil {
		return host
	}
	return domain
}

// Canonical returns the canonical identity of an outlet name or hostname:
// lower-cased, without a trailing dot or a leading "www.", with known aliases
// resolved (a leading "the" is dropped when that resolves one), and with any
// subdomain of a known canonical outlet (en., urdu., m., ...) collapsed onto
// that outlet.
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
	// A leading definite article is a label variant: Google News titles one
	// outlet "The Pakistan Connect" while its own feed says "Pakistan
	// Connect". Retry without it so one outlet never counts as two
	// independent sources.
	if t := strings.TrimPrefix(n, "the "); t != n && t != "" {
		if c, ok := aliases[t]; ok {
			return c
		}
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
		// Reducing a subdomain can land on an aliased host ("en.thenews.pk"
		// reduces to "thenews.pk"), so re-check aliases after reducing.
		if c, ok := aliases[registrableDomain(n)]; ok {
			return c
		}
		return registrableDomain(n)
	}
	return n
}

// families maps canonical outlets to an ownership family. Outlets of one
// family republish each other's copy, so they count once for the two-source
// rule: state media (APP is the wire that Radio Pakistan and PTV draw on), the
// Jang, Express, Business Recorder, Dawn, HUM and Nawaiwaqt groups. Sister
// outlets keep distinct canonical identities and are grouped here only.
// Extend only after verifying ownership.
var families = map[string]string{
	"app.com.pk": "state-media", "radio.gov.pk": "state-media",
	"ptv.com.pk": "state-media", "ptvnews.tv": "state-media",
	"thenews.com.pk": "jang", "geo.tv": "jang", "jang.com.pk": "jang",
	"tribune.com.pk": "express", "express.pk": "express", "expressnews.tv": "express",
	"brecorder.com": "business-recorder", "aaj.tv": "business-recorder",
	"dawn.com": "dawn", "dawnnews.tv": "dawn",
	"humenglish.com": "hum", "humnews.pk": "hum",
	"nation.com.pk": "nawaiwaqt", "nawaiwaqt.com.pk": "nawaiwaqt",
}

// Family returns the ownership family of a canonical outlet (see families).
// An outlet that is not listed there is its own family.
func Family(canonical string) string {
	if f, ok := families[canonical]; ok {
		return f
	}
	return canonical
}
