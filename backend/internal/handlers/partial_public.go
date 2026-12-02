package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"balkanid-capstone/internal/repo"
	"balkanid-capstone/internal/services"
)

type PartialPublicHandler struct {
	service *services.PartialPublicService
}

func NewPartialPublicHandler(service *services.PartialPublicService) *PartialPublicHandler {
	return &PartialPublicHandler{service: service}
}

type shareBody struct {
	FileID string `json:"file_id"`
	Email  string `json:"email"`
}

// POST /partial-public/share  (also served at POST /share/user)
func (h *PartialPublicHandler) ShareFile(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var body shareBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.FileID == "" || body.Email == "" {
		http.Error(w, "file_id and email are required", http.StatusBadRequest)
		return
	}

	err := h.service.ShareFile(userID, body.FileID, body.Email)
	if errors.Is(err, repo.ErrRecipientNotFound) {
		http.Error(w, "no user with that email", http.StatusNotFound)
		return
	}
	if err != nil {
		writeError(w, "share with user", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "file shared"})
}

// DELETE /partial-public/unshare
func (h *PartialPublicHandler) UnshareFile(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var body shareBody
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.FileID == "" || body.Email == "" {
		http.Error(w, "file_id and email are required", http.StatusBadRequest)
		return
	}
	if err := h.service.UnshareFile(userID, body.FileID, body.Email); err != nil {
		writeError(w, "unshare with user", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"message": "file unshared"})
}

// GET /partial-public/file?id=<fileID>   who is this file shared with (owner only)
func (h *PartialPublicHandler) GetFileShares(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	shares, err := h.service.GetFileShares(userID, r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, "list file shares", err)
		return
	}
	writeJSON(w, http.StatusOK, shares)
}

// GET /partial-public/user   shares addressed to the caller
func (h *PartialPublicHandler) GetFilesForUser(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	shares, err := h.service.GetSharedWithMe(userID)
	if err != nil {
		writeError(w, "list shared with me", err)
		return
	}
	writeJSON(w, http.StatusOK, shares)
}
