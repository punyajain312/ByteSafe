package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"balkanid-capstone/internal/repo"
)

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// writeError maps internal errors to HTTP responses. Database details are
// logged on the server and never sent to the client.
func writeError(w http.ResponseWriter, op string, err error) {
	switch {
	case errors.Is(err, repo.ErrNotFound):
		// Also returned when the file exists but belongs to someone else,
		// so a caller cannot probe which file ids are real.
		http.Error(w, "not found", http.StatusNotFound)
	case errors.Is(err, repo.ErrInvalidInput):
		http.Error(w, err.Error(), http.StatusBadRequest)
	default:
		log.Printf("%s: %v", op, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
	}
}

// callerID returns the authenticated user's id set by the auth middleware.
func callerID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID, ok := r.Context().Value("user_id").(string)
	if !ok || userID == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return "", false
	}
	return userID, true
}
