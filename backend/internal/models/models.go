// Package models holds the data shapes shared by the store, service and HTTP layers.
package models

import "time"

const (
	RoleUser  = "user"
	RoleAdmin = "admin"

	VisibilityPrivate = "private"
	VisibilityPublic  = "public"
	VisibilityShared  = "shared" // a copy another user shared with you

	// DemoEmail is the sample account visitors can sign in to when demo data
	// is enabled. Its name and password cannot be changed.
	DemoEmail = "demo@demo.bytesafe.app"
)

type User struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	Role         string    `json:"role"`
	CreatedAt    time.Time `json:"created_at"`
	PasswordHash string    `json:"-"` // never serialised
}

type File struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	MimeType   string    `json:"mime_type"`
	Size       int64     `json:"size"`
	Visibility string    `json:"visibility"`
	CreatedAt  time.Time `json:"created_at"`
	// ShareID is set when the file is public; it is the id used in the public link.
	ShareID       *string `json:"share_id"`
	DownloadCount int     `json:"download_count"`
	// SharedBy is set on copies that another user shared with the caller.
	SharedBy *string `json:"shared_by"`
	// SharedWithCount is how many users the owner has shared this file with.
	SharedWithCount int `json:"shared_with_count"`
}

type FileFilter struct {
	Query      string // matches part of the filename
	Kind       string // image | video | audio | document | archive | other
	Visibility string
	OwnedOnly  bool   // leave out copies other users shared with the caller
	Sort       string // name | size | date
	Desc       bool
	Limit      int
	Offset     int
}

type Page[T any] struct {
	Items    []T `json:"items"`
	Total    int `json:"total"`
	Page     int `json:"page"`
	PageSize int `json:"page_size"`
}

// Blob is what the server needs to send a stored file back to a client.
type Blob struct {
	Filename string
	MimeType string
	Hash     string
}

type UploadResult struct {
	ID           string `json:"id"`
	Filename     string `json:"filename"`
	Size         int64  `json:"size"`
	Deduplicated bool   `json:"deduplicated"` // identical content was already stored
	Visibility   string `json:"visibility"`
	// ShareID and URL are set when the file was uploaded as public.
	ShareID *string `json:"share_id"`
	URL     *string `json:"url"`
}

type Recipient struct {
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	SharedAt time.Time `json:"shared_at"`
}

type PublicFile struct {
	ShareID       string    `json:"share_id"`
	Filename      string    `json:"filename"`
	MimeType      string    `json:"mime_type"`
	Size          int64     `json:"size"`
	OwnerName     string    `json:"owner_name"`
	DownloadCount int       `json:"download_count"`
	SharedAt      time.Time `json:"shared_at"`
}

// StorageStats shows what deduplication saves.
// LogicalBytes is the sum of file sizes; PhysicalBytes counts each distinct
// blob once, which is what is actually kept on disk.
type StorageStats struct {
	FileCount     int   `json:"file_count"`
	LogicalBytes  int64 `json:"logical_bytes"`
	PhysicalBytes int64 `json:"physical_bytes"`
	SavedBytes    int64 `json:"saved_bytes"`
	PublicCount   int   `json:"public_count"`
	SharedCount   int   `json:"shared_with_me_count"`
}

type AdminUser struct {
	User
	FileCount    int   `json:"file_count"`
	StorageBytes int64 `json:"storage_bytes"`
}

type AdminFile struct {
	ID            string    `json:"id"`
	Filename      string    `json:"filename"`
	MimeType      string    `json:"mime_type"`
	Size          int64     `json:"size"`
	Visibility    string    `json:"visibility"`
	OwnerID       string    `json:"owner_id"`
	OwnerEmail    string    `json:"owner_email"`
	DownloadCount int       `json:"download_count"`
	CreatedAt     time.Time `json:"created_at"`
}

type DayCount struct {
	Day   string `json:"day"` // YYYY-MM-DD
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

type KindCount struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
	Bytes int64  `json:"bytes"`
}

type AdminStats struct {
	UserCount      int         `json:"user_count"`
	FileCount      int         `json:"file_count"`
	BlobCount      int         `json:"blob_count"`
	LogicalBytes   int64       `json:"logical_bytes"`
	PhysicalBytes  int64       `json:"physical_bytes"`
	SavedBytes     int64       `json:"saved_bytes"`
	PublicCount    int         `json:"public_count"`
	TotalDownloads int         `json:"total_downloads"`
	UploadsByDay   []DayCount  `json:"uploads_by_day"` // last 30 days, oldest first
	ByKind         []KindCount `json:"by_kind"`
	TopUsers       []AdminUser `json:"top_users"`    // five largest by storage
	RecentFiles    []AdminFile `json:"recent_files"` // eight newest uploads
}
