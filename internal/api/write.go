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
	cacheStable = "public, max-age=86400, s-maxage=86400, stale-while-revalidate=604800"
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
		writeError(w, http.StatusInternalServerError, "internal",
			"failed to encode response: "+err.Error(), "")
		return
	}
	buf = append(buf, '\n')

	etag := computeBodyETag(buf)
	w.Header().Set("ETag", etag)

	// Cache-Control is set before the 304 check. RFC 7232 §4.1 requires the
	// same cache headers on 304 as on 200.
	switch {
	case p.cacheControl != "":
		w.Header().Set("Cache-Control", p.cacheControl)
	case p.allConfirmed:
		// Confirmed data is human-sourced; keep it correctable.
		w.Header().Set("Cache-Control", cacheStable)
	default:
		w.Header().Set("Cache-Control", cacheShort)
	}

	if match := r.Header.Get("If-None-Match"); match != "" && etagMatches(match, etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf)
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
