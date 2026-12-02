package handlers

import (
	"balkanid-capstone/internal/services"
	"net/http"
)

type AdminDashHandler struct {
	service services.AdminDashService
}

func NewAdminDashHandler(s services.AdminDashService) *AdminDashHandler {
	return &AdminDashHandler{service: s}
}

// GET /admin/users
func (h *AdminDashHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := h.service.ListUsers()
	if err != nil {
		writeError(w, "admin", err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// GET /admin/files
func (h *AdminDashHandler) ListAllFiles(w http.ResponseWriter, r *http.Request) {
	files, err := h.service.ListAllFiles()
	if err != nil {
		writeError(w, "admin", err)
		return
	}
	writeJSON(w, http.StatusOK, files)
}

// GET /admin/stats
func (h *AdminDashHandler) SystemStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.service.SystemStats()
	if err != nil {
		writeError(w, "admin", err)
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
