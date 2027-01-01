package publisher

import "testing"

func TestCanonical(t *testing.T) {
	for in, want := range map[string]string{
		"The News International":  "thenews.com.pk",
		"www.thenews.com.pk":      "thenews.com.pk",
		"thenews.pk":              "thenews.com.pk",
		"WWW.TheNews.pk":          "thenews.com.pk",
		"en.thenews.pk":           "thenews.com.pk",
		"urdu.thenews.pk":         "thenews.com.pk",
		"Dawn":                    "dawn.com",
		"dawnnews.tv":             "dawnnews.tv",
		"en.dawnnews.tv":          "dawnnews.tv",
		"dawn.com.":               "dawn.com",
		"www.dawn.com.":           "dawn.com",
		"DAWN.COM.":               "dawn.com",
		"news.google.com.":        "news.google.com",
		"Some New Outlet":         "some new outlet",
		"en.dailypakistan.com.pk": "dailypakistan.com.pk",
		"urdu.thenews.com.pk":     "thenews.com.pk",
		"m.dawn.com":              "dawn.com",
		"notdawn.com":             "notdawn.com",
		"en.newoutlet.com.pk":     "newoutlet.com.pk",
		"urdu.example.org":        "example.org",
		"news.arabnews.com.sa":    "arabnews.com.sa",
		"en.example.com.br":       "example.com.br",
		"192.168.1.1":             "192.168.1.1",
		"10.0.1.1":                "10.0.1.1",
		"www.app.com.pk":          "app.com.pk",
		"radio.gov.pk":            "radio.gov.pk",
		"news.google.com":         "news.google.com",
		"Pakistan Observer":       "pakobserver.net",
		"www.pakobserver.net":     "pakobserver.net",
		"PTV News":                "ptvnews.tv",
		"Pakistan Television":     "ptv.com.pk",
		"Express News":            "expressnews.tv",
		"Daily Jang":              "jang.com.pk",
		"Geo TV":                  "geo.tv",
		"The Nation (Pakistan )":  "nation.com.pk",
		"nawaiwaqt.com.pk":        "nawaiwaqt.com.pk",
		"www.nawaiwaqt.com.pk":    "nawaiwaqt.com.pk",
		"MM News":                 "mmnews.tv",
		"daily times":             "dailytimes.com.pk",
		"propakistani":            "propakistani.pk",
		"hum news":                "humenglish.com",
		"Hum News English":        "humenglish.com",
		"HUM English":             "humenglish.com",
		"Nawaiwaqt":               "nawaiwaqt.com.pk",
		"Nawa-i-Waqt":             "nawaiwaqt.com.pk",
		"GNN":                     "gnnhd.tv",
		"92 News HD":              "92newshd.tv",
		"Urdu Point":              "urdupoint.com",
		"The Current":             "thecurrent.pk",
		"humnews.pk":              "humnews.pk",
		"m.humnews.pk":            "humnews.pk",
		"aaj english tv":          "aaj.tv",
		"english.aaj.tv":          "aaj.tv",
		"aaj news":                "aaj.tv",
		"AAJ TV":                  "aaj.tv",
		"Daily Express":           "express.pk",
		"PTV World":               "ptv.com.pk",
		"Pakistan TV":             "ptv.com.pk",
		// Label variants: a leading "the" and unlisted spellings of the
		// same outlets must resolve, never count as a second family.
		"The Pakistan Connect":  "thepakistanconnect.com",
		"The Pakistan Observer": "pakobserver.net",
		"Geo Urdu":              "geo.tv",
		"Geo News English":      "geo.tv",
		"Tribune":               "tribune.com.pk",
		"The Express Tribune":   "tribune.com.pk",
		// Short Google News labels for outlets whose direct feed uses the
		// full name; each must resolve to the feed's domain, not fall
		// through to a distinct lower-cased identity.
		"Express":     "expressnews.tv",
		"The Express": "expressnews.tv",
		"ARY":         "arynews.tv",
		"The ARY":     "arynews.tv",
		"Dunya":       "dunyanews.tv",
		"The Dunya":   "dunyanews.tv",
		"24 News":     "24newshd.tv",
		"24News":      "24newshd.tv",
		"mmnews":      "mmnews.tv",
		"MMNews":      "mmnews.tv",
		// Dropping "the" must not invent a match where none exists.
		"The New Outlet": "the new outlet",
	} {
		if got := Canonical(in); got != want {
			t.Errorf("Canonical(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFamily(t *testing.T) {
	for in, want := range map[string]string{
		"app.com.pk":       "state-media",
		"radio.gov.pk":     "state-media",
		"ptv.com.pk":       "state-media",
		"ptvnews.tv":       "state-media",
		"thenews.com.pk":   "jang",
		"geo.tv":           "jang",
		"jang.com.pk":      "jang",
		"tribune.com.pk":   "express",
		"express.pk":       "express",
		"expressnews.tv":   "express",
		"brecorder.com":    "business-recorder",
		"aaj.tv":           "business-recorder",
		"dawn.com":         "dawn",
		"dawnnews.tv":      "dawn",
		"humenglish.com":   "hum",
		"humnews.pk":       "hum",
		"nation.com.pk":    "nawaiwaqt",
		"nawaiwaqt.com.pk": "nawaiwaqt",
	} {
		if got := Family(in); got != want {
			t.Errorf("Family(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFamilyOneOutletOneFamily(t *testing.T) {
	// The same outlet under its feed label and a Google News title label is
	// one family, so it can never stand in for two independent sources.
	for _, pair := range [][2]string{
		{"thepakistanconnect.com", "The Pakistan Connect"},
		{"pakobserver.net", "The Pakistan Observer"},
		{"geo.tv", "Geo Urdu"},
		{"geo.tv", "Geo News"},
		{"geo.tv", "Geo News English"},
		{"arynews.tv", "ARY"},
		{"dunyanews.tv", "Dunya"},
		{"24newshd.tv", "24 News"},
		{"mmnews.tv", "mmnews"},
		{"expressnews.tv", "Express"},
		{"tribune.com.pk", "Tribune"},
		{"tribune.com.pk", "The Express Tribune"},
		{"thenews.com.pk", "en.thenews.pk"},
		{"thenews.com.pk", "urdu.thenews.pk"},
		{"dawn.com", "dawnnews.tv"},
		{"humenglish.com", "humnews.pk"},
		{"nation.com.pk", "nawaiwaqt.com.pk"},
	} {
		a, b := Family(Canonical(pair[0])), Family(Canonical(pair[1]))
		if a != b {
			t.Errorf("Family(%q) = %q but Family(%q) = %q; want one family",
				pair[0], a, pair[1], b)
		}
	}
}
