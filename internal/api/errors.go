package api

import (
	"encoding/json"
	"net/http"
)

// errorEnvelope is the shape of every non-2xx JSON response.
type errorEnvelope struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Field   string `json:"field,omitempty"`
}

// 500 messages: a panic is never echoed to the client (recoverMiddleware).
// Everything else is reported verbatim, because the only errors that reach a
// handler are derived from the data, never from the request.
func writeError(w http.ResponseWriter, status int, code, message, field string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorEnvelope{Error: errorBody{
		Code: code, Message: message, Field: field,
	}})
}
