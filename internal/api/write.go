package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

// Cache-Control policies.
const (
	// cacheStable is for answers that depend only on months that can no longer be corrected.
	cacheStable = "public, max-age=86400, s-maxage=86400, stale-while-revalidate=86400"
	// cacheShort is for everything else, including /v1/overrides.
	cacheShort = "public, max-age=300, s-maxage=300, stale-while-revalidate=60"
)

// payload is what a handler produces.
type payload struct {
	body         any
	allConfirmed bool
	cacheControl string
}

// writePayload marshals body, derives an ETag from the response bytes, and
// writes the response with appropriate caching headers.
func (s *Server) writePayload(w http.ResponseWriter, r *http.Request, p payload) {
	buf, err := json.Marshal(p.body)
	if err != nil {
		internalError(w, r, err)
		return
	}
	buf = append(buf, '\n')

	cacheControl := p.cacheControl
	if cacheControl == "" {
		if p.allConfirmed {
			// Confirmed data is human-sourced; keep it correctable.
			cacheControl = cacheStable
		} else {
			cacheControl = cacheShort
		}
	}
	writeJSONBytes(w, r, buf, cacheControl)
}

// writeJSONBytes writes a JSON response with an ETag, the given Cache-Control
// and the shared 304 handling. Raw JSON bodies and marshalled payloads use it
// so their caching behaviour cannot drift apart.
func writeJSONBytes(w http.ResponseWriter, r *http.Request, body []byte, cacheControl string) {
	writeBytes(w, r, body, "application/json; charset=utf-8", cacheControl)
}

// writeBytes is writeJSONBytes for any content type: the landing page and the
// icons share the ETag and 304 handling of the JSON answers.
func writeBytes(w http.ResponseWriter, r *http.Request, body []byte, contentType, cacheControl string) {
	etag := computeBodyETag(body)
	w.Header().Set("ETag", etag)

	// Cache-Control is set before the 304 check. RFC 7232 §4.1 requires the
	// same cache headers on 304 as on 200.
	w.Header().Set("Cache-Control", cacheControl)

	if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

func computeBodyETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

func etagMatches(header, etag string) bool {
	for _, tok := range strings.Split(header, ",") {
		tok = strings.TrimSpace(tok)
		tok = strings.TrimPrefix(tok, "W/")
		if tok == etag || tok == "*" {
			return true
		}
	}
	return false
}
