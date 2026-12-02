package handlers

import (
	"net/http"

	"balkanid-capstone/internal/services"
)

type ShareHandler struct {
	Files   *services.FileService
	Shares  *services.ShareService
	BaseURL string // public base URL of this API, used to build share links
}

func NewShareHandler(files *services.FileService, shares *services.ShareService, baseURL string) *ShareHandler {
	return &ShareHandler{Files: files, Shares: shares, BaseURL: baseURL}
}

// POST /share?id=<fileID>   make a file public and return its share link
func (h *ShareHandler) CreateShare(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	shareID, err := h.Files.MakePublic(userID, r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, "create share", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"share_id": shareID,
		"link":     h.BaseURL + "/public/download?id=" + shareID,
	})
}

// POST /unshare?id=<fileID>   make a file private again
func (h *ShareHandler) UnshareFile(w http.ResponseWriter, r *http.Request) {
	userID, ok := callerID(w, r)
	if !ok {
		return
	}
	if err := h.Files.SetVisibility(userID, []string{r.URL.Query().Get("id")}, "private"); err != nil {
		writeError(w, "unshare", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": "File unshared successfully"})
}

// GET /public/list   no login needed
func (h *ShareHandler) ListShares(w http.ResponseWriter, r *http.Request) {
	shares, err := h.Shares.ListShares()
	if err != nil {
		writeError(w, "list shares", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"files": shares})
}

// GET /public/file?id=<shareID>   details of one public file, no login needed
func (h *ShareHandler) AccessShare(w http.ResponseWriter, r *http.Request) {
	share, err := h.Shares.GetShareByID(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, "get share", err)
		return
	}
	writeJSON(w, http.StatusOK, share)
}

// GET /public/download?id=<shareID>   the file itself, no login needed
func (h *ShareHandler) Download(w http.ResponseWriter, r *http.Request) {
	d, f, err := h.Shares.OpenPublic(r.URL.Query().Get("id"))
	if err != nil {
		writeError(w, "public download", err)
		return
	}
	defer f.Close()
	serveDownload(w, r, d, f)
}
