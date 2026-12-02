package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
	"github.com/punyajain312/bytesafe/backend/internal/storage"
	"github.com/punyajain312/bytesafe/backend/internal/store"
)

const (
	maxPageSize     = 100
	defaultPageSize = 20
	maxBulkFiles    = 200
)

type Files struct {
	store  *store.Store
	blobs  *storage.Local
	appURL string
	// maxAccountBytes is the most one account may hold; 0 means no limit.
	maxAccountBytes int64
}

func NewFiles(st *store.Store, blobs *storage.Local, appURL string, maxAccountBytes int64) *Files {
	return &Files{store: st, blobs: blobs, appURL: appURL, maxAccountBytes: maxAccountBytes}
}

// ErrStorageFull means the upload would take the account past its limit.
var ErrStorageFull = apperr.New(apperr.KindTooLarge, "storage_full",
	"This account's storage is full. Delete some files to make room.")

// Paging turns a 1-based page number and page size into safe limit/offset values.
func Paging(page, pageSize int) (limit, offset, cleanPage int) {
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}
	if page < 1 {
		page = 1
	}
	return pageSize, (page - 1) * pageSize, page
}

func (f *Files) List(ctx context.Context, userID string, flt models.FileFilter, page, pageSize int) (models.Page[models.File], error) {
	switch flt.Visibility {
	case "", models.VisibilityPrivate, models.VisibilityPublic, models.VisibilityShared:
	default:
		return models.Page[models.File]{}, apperr.Invalid("Unknown visibility filter")
	}
	switch flt.Kind {
	case "", "image", "video", "audio", "document", "archive", "other":
	default:
		return models.Page[models.File]{}, apperr.Invalid("Unknown file type filter")
	}

	var p int
	flt.Limit, flt.Offset, p = Paging(page, pageSize)
	items, total, err := f.store.ListFiles(ctx, userID, flt)
	return models.Page[models.File]{Items: items, Total: total, Page: p, PageSize: flt.Limit}, err
}

// Upload stores one file for a user. With public set, the file gets a public
// link straight away, in the same request.
func (f *Files) Upload(ctx context.Context, userID string, content io.Reader, filename, declaredType string, public bool) (models.UploadResult, error) {
	filename, err := cleanFilename(filename)
	if err != nil {
		return models.UploadResult{}, err
	}

	staged, err := f.blobs.Stage(content)
	if err != nil {
		return models.UploadResult{}, err
	}

	// The size is only known once the upload has been read, so the limit is
	// checked here, before anything is recorded. Each account is charged the
	// full size of its files, whether or not the bytes are shared with others.
	if f.maxAccountBytes > 0 {
		stats, err := f.store.Stats(ctx, userID)
		if err != nil {
			f.blobs.Discard(staged)
			return models.UploadResult{}, err
		}
		if stats.LogicalBytes+staged.Size > f.maxAccountBytes {
			f.blobs.Discard(staged)
			return models.UploadResult{}, ErrStorageFull
		}
	}

	mimeType := detectMimeType(filename, declaredType, staged.Head)
	fileID, isNew, err := f.store.SaveUpload(ctx, userID, staged.Hash, staged.Size, filename, mimeType,
		func(isNew bool) error {
			// Keep the bytes when the content is new, and also when the
			// database knows this content but the disk no longer has it
			// (a host that wipes its disk on restart). Uploading the file
			// again then repairs every copy that points at it.
			if isNew || !f.blobs.Exists(staged.Hash) {
				return f.blobs.Commit(staged)
			}
			f.blobs.Discard(staged) // identical bytes are already stored
			return nil
		})
	if err != nil {
		f.blobs.Discard(staged)
		return models.UploadResult{}, err
	}

	result := models.UploadResult{
		ID: fileID, Filename: filename, Size: staged.Size, Deduplicated: !isNew,
		Visibility: models.VisibilityPrivate,
	}
	if public {
		shareID, link, err := f.Publish(ctx, userID, fileID)
		if err != nil {
			return models.UploadResult{}, err
		}
		result.Visibility, result.ShareID, result.URL = models.VisibilityPublic, &shareID, &link
	}
	return result, nil
}

// Open opens a file the caller owns (their upload, or a copy shared with them).
func (f *Files) Open(ctx context.Context, userID, fileID string) (models.Blob, *os.File, error) {
	blob, err := f.store.OwnedBlob(ctx, userID, fileID)
	if err != nil {
		return blob, nil, err
	}
	file, err := f.openBlob(blob.Hash)
	return blob, file, err
}

// ErrContentMissing means the file is listed but its bytes are gone from disk.
var ErrContentMissing = apperr.New(apperr.KindNotFound, "content_missing",
	"This file's contents are no longer on the server. Upload it again to restore it.")

// openBlob opens stored bytes, turning "not on disk" into an error the user
// can act on instead of an internal failure.
func (f *Files) openBlob(hash string) (*os.File, error) {
	file, err := f.blobs.Open(hash)
	if os.IsNotExist(err) {
		slog.Warn("blob missing from disk", "hash", hash)
		return nil, ErrContentMissing
	}
	return file, err
}

// Thumbnail opens a small preview of an image the caller owns.
func (f *Files) Thumbnail(ctx context.Context, userID, fileID string) (*os.File, error) {
	blob, err := f.store.OwnedBlob(ctx, userID, fileID)
	if err != nil {
		return nil, err
	}
	return f.thumbnail(blob)
}

// PublicThumbnail opens a preview of a public image. Unlike a download, it
// does not count as one.
func (f *Files) PublicThumbnail(ctx context.Context, shareID string) (*os.File, error) {
	blob, err := f.store.PublicBlob(ctx, shareID)
	if err != nil {
		return nil, err
	}
	return f.thumbnail(blob)
}

func (f *Files) thumbnail(blob models.Blob) (*os.File, error) {
	if !canThumbnail(blob.MimeType) {
		return nil, apperr.NotFound
	}
	file, err := f.blobs.Thumbnail(blob.Hash)
	if errors.Is(err, storage.ErrNoThumbnail) || os.IsNotExist(err) {
		return nil, apperr.NotFound
	}
	return file, err
}

// canThumbnail lists the image types the server can decode. SVG is left out
// on purpose: it is XML that can carry scripts, not a bitmap.
func canThumbnail(mimeType string) bool {
	switch mimeType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
}

func (f *Files) Rename(ctx context.Context, userID, fileID, filename string) error {
	filename, err := cleanFilename(filename)
	if err != nil {
		return err
	}
	return f.store.RenameFile(ctx, userID, fileID, filename)
}

func (f *Files) Delete(ctx context.Context, userID, fileID string) error {
	unusedHash, err := f.store.DeleteFile(ctx, userID, fileID)
	if err != nil {
		return err
	}
	f.removeBlob(unusedHash)
	return nil
}

// removeBlob deletes bytes nobody references any more. It runs after the
// database commit: if it fails we leak a file on disk, which is harmless.
// The other order could delete bytes a rolled-back transaction still needs.
func (f *Files) removeBlob(hash string) {
	if hash == "" {
		return
	}
	if err := f.blobs.Remove(hash); err != nil {
		slog.Error("remove unused blob", "hash", hash, "error", err)
	}
}

// Bulk applies one action to many files. It returns how many were affected.
func (f *Files) Bulk(ctx context.Context, userID string, fileIDs []string, action string) (int, error) {
	if len(fileIDs) == 0 {
		return 0, apperr.Invalid("Select at least one file")
	}
	if len(fileIDs) > maxBulkFiles {
		return 0, apperr.Invalid("Too many files selected at once")
	}

	switch action {
	case "publish", "unpublish":
		n, err := f.store.SetVisibility(ctx, userID, fileIDs, action == "publish")
		return int(n), err
	case "delete":
		done := 0
		for _, id := range fileIDs {
			err := f.Delete(ctx, userID, id)
			if errors.Is(err, apperr.NotFound) {
				continue // not the caller's file: skip it, same as the SQL filter would
			}
			if err != nil {
				return done, err
			}
			done++
		}
		return done, nil
	default:
		return 0, apperr.Invalid("Unknown action")
	}
}

// Publish makes a file public and returns its share id and link.
func (f *Files) Publish(ctx context.Context, userID, fileID string) (shareID, link string, err error) {
	if _, err := f.store.SetVisibility(ctx, userID, []string{fileID}, true); err != nil {
		return "", "", err
	}
	// If the file is not the caller's (or is a shared copy), nothing was
	// published and this lookup returns NotFound.
	shareID, err = f.store.PublicShareID(ctx, userID, fileID)
	if err != nil {
		return "", "", err
	}
	return shareID, f.ShareLink(shareID), nil
}

func (f *Files) Unpublish(ctx context.Context, userID, fileID string) error {
	n, err := f.store.SetVisibility(ctx, userID, []string{fileID}, false)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFound
	}
	return nil
}

func (f *Files) ShareLink(shareID string) string {
	return f.appURL + "/s/" + shareID
}

func (f *Files) ShareWithUser(ctx context.Context, ownerID, fileID, email string) error {
	email = normalizeEmail(email)
	if !validEmail(email) {
		return apperr.Invalid("Enter a valid email address")
	}
	return f.store.ShareWithUser(ctx, ownerID, fileID, email)
}

func (f *Files) Unshare(ctx context.Context, ownerID, fileID, email string) error {
	return f.store.Unshare(ctx, ownerID, fileID, normalizeEmail(email))
}

func (f *Files) Recipients(ctx context.Context, ownerID, fileID string) ([]models.Recipient, error) {
	return f.store.Recipients(ctx, ownerID, fileID)
}

func (f *Files) Stats(ctx context.Context, userID string) (models.StorageStats, error) {
	return f.store.Stats(ctx, userID)
}

// ---- public files ----

func (f *Files) ListPublic(ctx context.Context, query string, page, pageSize int) (models.Page[models.PublicFile], error) {
	limit, offset, p := Paging(page, pageSize)
	items, total, err := f.store.ListPublic(ctx, strings.TrimSpace(query), limit, offset)
	return models.Page[models.PublicFile]{Items: items, Total: total, Page: p, PageSize: limit}, err
}

func (f *Files) Public(ctx context.Context, shareID string) (*models.PublicFile, error) {
	return f.store.PublicByShareID(ctx, shareID)
}

// OpenPublic opens a public file for download and counts the download.
func (f *Files) OpenPublic(ctx context.Context, shareID string) (models.Blob, *os.File, error) {
	blob, err := f.store.TakePublicDownload(ctx, shareID)
	if err != nil {
		return blob, nil, err
	}
	file, err := f.openBlob(blob.Hash)
	return blob, file, err
}

// cleanFilename keeps only the last path element and rejects empty or
// oversized names. Browsers normally send a bare name, but a hand-written
// request can send "../../etc/passwd".
func cleanFilename(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimSpace(filepath.Base(name))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1 // drop control characters
		}
		return r
	}, name)
	if name == "" || name == "." || name == "/" {
		return "", apperr.Invalid("File name is required")
	}
	if utf8.RuneCountInString(name) > 255 {
		return "", apperr.Invalid("File name must be at most 255 characters")
	}
	return name, nil
}

// detectMimeType decides a file's type. The Content-Type a client sends is
// just a claim, so prefer the extension, then the client's claim, then
// sniffing the first bytes.
func detectMimeType(filename, declared string, head []byte) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if known, ok := typeByExtension[ext]; ok {
		return known
	}
	if byExt := mime.TypeByExtension(ext); byExt != "" {
		return baseType(byExt)
	}
	if declared = baseType(declared); declared != "" && declared != "application/octet-stream" {
		return declared
	}
	return baseType(http.DetectContentType(head))
}

// typeByExtension covers the common extensions explicitly. Go's
// mime.TypeByExtension also reads the operating system's tables, which differ
// between machines; listing these keeps the result the same everywhere.
var typeByExtension = map[string]string{
	".txt": "text/plain", ".md": "text/markdown", ".csv": "text/csv",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".js": "text/javascript",
	".json": "application/json", ".xml": "application/xml", ".pdf": "application/pdf",
	".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif",
	".webp": "image/webp", ".svg": "image/svg+xml",
	".mp4": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg",
	".zip": "application/zip", ".gz": "application/gzip", ".tar": "application/x-tar",
	".7z": "application/x-7z-compressed", ".rar": "application/vnd.rar",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
}

// baseType strips parameters: "text/plain; charset=utf-8" -> "text/plain".
func baseType(v string) string {
	t, _, err := mime.ParseMediaType(v)
	if err != nil {
		return ""
	}
	return t
}
