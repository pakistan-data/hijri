// Package data embeds the confirmed Hijri override data.
package data

import "embed"

//go:embed overrides.json source_reviews.json
var dataFS embed.FS

// OverridesJSON returns the raw embedded overrides JSON.
func OverridesJSON() []byte {
	return embedded("overrides.json")
}

// SourceReviewsJSON returns the raw embedded source_reviews.json.
func SourceReviewsJSON() []byte {
	return embedded("source_reviews.json")
}

func embedded(name string) []byte {
	raw, err := dataFS.ReadFile(name)
	if err != nil {
		panic("internal/data: embedded " + name + " missing: " + err.Error())
	}
	return raw
}
