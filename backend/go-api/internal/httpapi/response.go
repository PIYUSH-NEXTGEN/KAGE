// Package httpapi implements the public HTTP API: routing, middleware and
// health handlers. Handlers stay thin; business logic belongs in other
// packages.
package httpapi

import (
	"encoding/json"
	"net/http"
)

// Error codes match docs/openapi.yaml. Add a code there before using it here.
const (
	codeRouteNotFound    = "ROUTE_NOT_FOUND"
	codeMethodNotAllowed = "METHOD_NOT_ALLOWED"
	codePayloadTooLarge  = "PAYLOAD_TOO_LARGE"
	codeInternalError    = "INTERNAL_ERROR"
)

// Safe public messages. They never contain submitted text or internal details.
const (
	messageRouteNotFound    = "The requested resource was not found."
	messageMethodNotAllowed = "The method is not allowed for this resource."
	messagePayloadTooLarge  = "The request body is too large."
	messageInternalError    = "The request could not be processed."
)

type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"request_id"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func writeError(w http.ResponseWriter, r *http.Request, status int, code, message string) {
	writeJSON(w, status, errorResponse{
		Error: errorBody{
			Code:      code,
			Message:   message,
			RequestID: requestIDFromContext(r.Context()),
		},
	})
}
