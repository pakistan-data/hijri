// Package data embeds the confirmed Hijri override data.
package data

import "embed"

//go:embed overrides.json
var overridesFS embed.FS

// OverridesJSON returns the raw embedded overrides JSON.
func OverridesJSON() []byte {
	raw, err := overridesFS.ReadFile("overrides.json")
	if err != nil {
		panic("internal/data: embedded overrides.json missing: " + err.Error())
	}
	return raw
}
