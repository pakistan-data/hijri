package api

import (
	"bytes"
	_ "embed"
)

//go:embed openapi.json
var openAPI []byte

// OpenAPI returns the OpenAPI 3.1 description of the API, as JSON.
// TestOpenAPI checks it against the handlers, so it cannot drift from them.
func OpenAPI() []byte { return bytes.Clone(openAPI) }
