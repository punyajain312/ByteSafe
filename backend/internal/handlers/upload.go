package handlers

import (
	"errors"
	"net/http"
	"path/filepath"

	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/services"
)

type UploadHandler struct {
	Service  *services.UploadService
	MaxBytes int64
}

func NewUploadHandler(service *services.UploadService, maxBytes int64) *UploadHandler {
	return &UploadHandler{Service: service, MaxBytes: maxBytes}
}

// POST /upload   multipart form, one or more parts named "files"
func (h *UploadHandler) UploadFile(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}

	// Hard cap on the whole request body. Without this a client can send an
	// arbitrarily large upload and fill the disk.
	r.Body = http.MaxBytesReader(w, r.Body, h.MaxBytes)
	// 8 MB of the form is kept in memory; anything larger spills to temp files.
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			http.Error(w, "upload too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid multipart form", http.StatusBadRequest)
		return
	}
	defer r.MultipartForm.RemoveAll()

	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 {
		http.Error(w, "no files uploaded", http.StatusBadRequest)
		return
	}

	uploaded := make([]models.UploadResult, 0, len(headers))
	for _, header := range headers {
		f, err := header.Open()
		if err != nil {
			writeError(w, "open upload", err)
			return
		}
		// filepath.Base drops any directory part a client put in the name.
		result, err := h.Service.UploadFile(userID, f, filepath.Base(header.Filename), header.Header.Get("Content-Type"))
		f.Close()
		if err != nil {
			writeError(w, "upload", err)
			return
		}
		uploaded = append(uploaded, result)
	}

	writeJSON(w, http.StatusCreated, map[string]interface{}{
		"message": "upload successful",
		"files":   uploaded,
	})
}
