package handlers

import (
	"encoding/json"
	"mime"
	"net/http"
	"os"
	"time"

	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/services"
)

type FileHandler struct {
	Service *services.FileService
}

func NewFileHandler(service *services.FileService) *FileHandler {
	return &FileHandler{Service: service}
}

// GET /files
func (h *FileHandler) ListFiles(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	files, err := h.Service.ListFiles(userID)
	if err != nil {
		writeError(w, "list files", err)
		return
	}
	writeJSON(w, http.StatusOK, files)
}

// GET /files/download?id=<fileID>
func (h *FileHandler) Download(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	d, f, err := h.Service.OpenOwned(userID, r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, "download", err)
		return
	}
	defer f.Close()
	serveDownload(w, r, d, f)
}

// DELETE /delete?id=<fileID>
func (h *FileHandler) DeleteFile(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	if err := h.Service.DeleteFile(userID, r.URL.Query().Get("id")); err != nil {
		writeError(w, "delete file", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /files/visibility?id=<fileID>   body: {"visibility": "public" | "private"}
func (h *FileHandler) UpdateVisibility(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var req struct {
		Visibility string `json:"visibility"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	fileID := r.URL.Query().Get("id")
	if err := h.Service.SetVisibility(userID, []string{fileID}, req.Visibility); err != nil {
		writeError(w, "update visibility", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

// POST /files/bulk   body: {"file_ids": [...], "action": "delete" | "public" | "private"}
func (h *FileHandler) BulkAction(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	var req models.BulkActionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid request", http.StatusBadRequest)
		return
	}
	if len(req.FileIDs) == 0 {
		http.Error(w, "no files selected", http.StatusBadRequest)
		return
	}

	var err error
	switch req.Action {
	case "public", "private":
		err = h.Service.SetVisibility(userID, req.FileIDs, req.Action)
	case "delete":
		err = h.Service.BulkDelete(userID, req.FileIDs)
	default:
		http.Error(w, "invalid action", http.StatusBadRequest)
		return
	}
	if err != nil {
		writeError(w, "bulk action", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "success"})
}

// serveDownload sends a stored file as an attachment.
func serveDownload(w http.ResponseWriter, r *http.Request, d models.Download, f *os.File) {
	contentType := d.MimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	// "attachment" plus nosniff stops the browser from rendering an uploaded
	// HTML or SVG file as a page on our origin.
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": d.Filename}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// ServeContent handles Range requests, so large downloads can resume.
	http.ServeContent(w, r, "", time.Time{}, f)
}
