// Package httpapi is the HTTP layer: routing, middleware, and translating
// between JSON and the service layer.
package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
)

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeErrorBody(w http.ResponseWriter, status int, code, message string) {
	var body errorBody
	body.Error.Code, body.Error.Message = code, message
	writeJSON(w, status, body)
}

var statusByKind = map[apperr.Kind]int{
	apperr.KindInvalid:      http.StatusBadRequest,
	apperr.KindUnauthorized: http.StatusUnauthorized,
	apperr.KindForbidden:    http.StatusForbidden,
	apperr.KindNotFound:     http.StatusNotFound,
	apperr.KindConflict:     http.StatusConflict,
	apperr.KindTooLarge:     http.StatusRequestEntityTooLarge,
}

// writeError sends an error every handler can rely on having the same shape:
//
//	{"error": {"code": "not_found", "message": "Not found"}}
//
// Errors the service layer raised on purpose keep their message. Anything
// else (a database failure, a bug) is logged with the request id and the
// client only sees a generic message, so internals never leak.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	if e, ok := apperr.As(err); ok {
		writeErrorBody(w, statusByKind[e.Kind], e.Code, e.Message)
		return
	}
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErrorBody(w, http.StatusRequestEntityTooLarge, "too_large", "That upload is larger than the allowed size")
		return
	}
	slog.ErrorContext(r.Context(), "request failed",
		"request_id", requestID(r.Context()), "method", r.Method, "path", r.URL.Path, "error", err)
	writeErrorBody(w, http.StatusInternalServerError, "internal_error", "Something went wrong on our side")
}

// decodeJSON reads a JSON body of at most 1 MB into dst and rejects fields
// the handler does not know about, which catches client typos early.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return apperr.Invalid("Request body is not valid JSON for this endpoint")
	}
	return nil
}

func queryInt(r *http.Request, key string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(key))
	return n
}
