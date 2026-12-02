package httpapi

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"os"
	"time"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
)

// GET /files?q=&kind=&visibility=&owned=true&sort=name|size|date&order=asc|desc&page=&page_size=
func (a *API) handleListFiles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, err := a.files.List(r.Context(), userID(r.Context()), models.FileFilter{
		Query:      q.Get("q"),
		Kind:       q.Get("kind"),
		Visibility: q.Get("visibility"),
		OwnedOnly:  q.Get("owned") == "true",
		Sort:       q.Get("sort"),
		Desc:       q.Get("order") != "asc",
	}, queryInt(r, "page"), queryInt(r, "page_size"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// POST /files?visibility=private|public   multipart form, parts named "files"
//
// visibility is a query parameter, not a form field, because the body is read
// as a stream: the server has to know it before the first file arrives.
//
// The body is read as a stream: each file part goes straight to disk while it
// is hashed, so memory use stays flat however large the upload is.
func (a *API) handleUpload(w http.ResponseWriter, r *http.Request) {
	var public bool
	switch r.URL.Query().Get("visibility") {
	case "", models.VisibilityPrivate:
	case models.VisibilityPublic:
		public = true
	default:
		writeError(w, r, apperr.Invalid("visibility must be private or public"))
		return
	}

	// Hard cap on the whole request. Without it a client could send an
	// endless body and fill the disk.
	r.Body = http.MaxBytesReader(w, r.Body, a.cfg.MaxUploadBytes)
	reader, err := r.MultipartReader()
	if err != nil {
		writeError(w, r, apperr.Invalid("Send files as multipart/form-data"))
		return
	}

	uploaded := []models.UploadResult{}
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeError(w, r, uploadError(err))
			return
		}
		if part.FormName() != "files" || part.FileName() == "" {
			continue
		}
		result, err := a.files.Upload(r.Context(), userID(r.Context()), part, part.FileName(), part.Header.Get("Content-Type"), public)
		if err != nil {
			writeError(w, r, uploadError(err))
			return
		}
		uploaded = append(uploaded, result)
	}

	if len(uploaded) == 0 {
		writeError(w, r, apperr.Invalid("No files were uploaded"))
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"files": uploaded})
}

// uploadError keeps "too large" as it is and treats any other failure while
// reading the body as a bad request, unless the service raised it on purpose.
func uploadError(err error) error {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return err
	}
	if _, ok := apperr.As(err); ok {
		return err
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return apperr.Invalid("The upload was cut off before it finished")
	}
	return err
}

func (a *API) handleRenameFile(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Filename string `json:"filename"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.files.Rename(r.Context(), userID(r.Context()), r.PathValue("id"), req.Filename); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	if err := a.files.Delete(r.Context(), userID(r.Context()), r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /files/bulk   {"ids": [...], "action": "delete" | "publish" | "unpublish"}
func (a *API) handleBulk(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs    []string `json:"ids"`
		Action string   `json:"action"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	affected, err := a.files.Bulk(r.Context(), userID(r.Context()), req.IDs, req.Action)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"affected": affected})
}

func (a *API) handleDownload(w http.ResponseWriter, r *http.Request) {
	blob, file, err := a.files.Open(r.Context(), userID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	serveBlob(w, r, blob, file)
}

func (a *API) handleThumbnail(w http.ResponseWriter, r *http.Request) {
	file, err := a.files.Thumbnail(r.Context(), userID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	serveThumbnail(w, r, file, "private, max-age=86400")
}

func (a *API) handlePublicThumbnail(w http.ResponseWriter, r *http.Request) {
	file, err := a.files.PublicThumbnail(r.Context(), r.PathValue("shareID"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	serveThumbnail(w, r, file, "public, max-age=3600")
}

// serveThumbnail sends a preview. A file's content never changes (a new
// upload is a new file), so the browser may keep previews for a while.
func serveThumbnail(w http.ResponseWriter, r *http.Request, file *os.File, cacheControl string) {
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", cacheControl)
	http.ServeContent(w, r, "", time.Time{}, file)
}

// serveBlob sends a stored file as an attachment.
func serveBlob(w http.ResponseWriter, r *http.Request, blob models.Blob, file *os.File) {
	contentType := blob.MimeType
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	h := w.Header()
	h.Set("Content-Type", contentType)
	// "attachment" (plus nosniff, set globally) stops the browser from
	// rendering an uploaded HTML or SVG file as a page on our origin.
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": blob.Filename}))
	h.Set("Cache-Control", "private, no-store")
	// ServeContent handles Range requests, so large downloads can resume.
	http.ServeContent(w, r, "", time.Time{}, file)
}

// ---- sharing ----

func (a *API) handlePublish(w http.ResponseWriter, r *http.Request) {
	shareID, link, err := a.files.Publish(r.Context(), userID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"share_id": shareID, "url": link})
}

func (a *API) handleUnpublish(w http.ResponseWriter, r *http.Request) {
	if err := a.files.Unpublish(r.Context(), userID(r.Context()), r.PathValue("id")); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) handleListRecipients(w http.ResponseWriter, r *http.Request) {
	recipients, err := a.files.Recipients(r.Context(), userID(r.Context()), r.PathValue("id"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": recipients})
}

func (a *API) handleShareWithUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, r, err)
		return
	}
	if err := a.files.ShareWithUser(r.Context(), userID(r.Context()), r.PathValue("id"), req.Email); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// DELETE /files/{id}/shares?email=
func (a *API) handleUnshare(w http.ResponseWriter, r *http.Request) {
	email := r.URL.Query().Get("email")
	if email == "" {
		writeError(w, r, apperr.Invalid("email is required"))
		return
	}
	if err := a.files.Unshare(r.Context(), userID(r.Context()), r.PathValue("id"), email); err != nil {
		writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- public files ----

func (a *API) handleListPublic(w http.ResponseWriter, r *http.Request) {
	page, err := a.files.ListPublic(r.Context(), r.URL.Query().Get("q"), queryInt(r, "page"), queryInt(r, "page_size"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (a *API) handleGetPublic(w http.ResponseWriter, r *http.Request) {
	file, err := a.files.Public(r.Context(), r.PathValue("shareID"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, file)
}

func (a *API) handlePublicDownload(w http.ResponseWriter, r *http.Request) {
	blob, file, err := a.files.OpenPublic(r.Context(), r.PathValue("shareID"))
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer file.Close()
	serveBlob(w, r, blob, file)
}
