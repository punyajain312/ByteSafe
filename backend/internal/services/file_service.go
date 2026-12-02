package services

import (
	"log"
	"os"

	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/repo"
	"balkanid-capstone/internal/storage"
)

type FileService struct {
	Repo  *repo.FileRepo
	Store *storage.Local
}

func NewFileService(r *repo.FileRepo, store *storage.Local) *FileService {
	return &FileService{Repo: r, Store: store}
}

func (s *FileService) ListFiles(userID string) ([]models.File, error) {
	return s.Repo.ListFiles(userID)
}

func (s *FileService) DeleteFile(userID, fileID string) error {
	hash, blobUnused, err := s.Repo.DeleteFile(userID, fileID)
	if err != nil {
		return err
	}
	// Remove the bytes only after the database commit. If this fails we leak
	// a file on disk, which is harmless; the other order could delete bytes
	// that a rolled-back transaction still points at.
	if blobUnused {
		if err := s.Store.Remove(hash); err != nil && !os.IsNotExist(err) {
			log.Printf("delete blob %s from storage: %v", hash, err)
		}
	}
	return nil
}

func (s *FileService) BulkDelete(userID string, fileIDs []string) error {
	for _, fileID := range fileIDs {
		if err := s.DeleteFile(userID, fileID); err != nil {
			return err
		}
	}
	return nil
}

// SetVisibility makes files the caller owns public or private.
// It fails with ErrNotFound when none of the ids belong to the caller.
func (s *FileService) SetVisibility(userID string, fileIDs []string, visibility string) error {
	changed, err := s.Repo.SetVisibility(userID, fileIDs, visibility)
	if err != nil {
		return err
	}
	if changed == 0 {
		return repo.ErrNotFound
	}
	return nil
}

// MakePublic makes one file public and returns its share id.
func (s *FileService) MakePublic(userID, fileID string) (string, error) {
	if err := s.SetVisibility(userID, []string{fileID}, "public"); err != nil {
		return "", err
	}
	return s.Repo.GetPublicShareID(userID, fileID)
}

// OpenOwned opens a file the caller owns (their own upload, or a copy that
// was shared with them) for download.
func (s *FileService) OpenOwned(userID, fileID string) (models.Download, *os.File, error) {
	d, err := s.Repo.GetOwnedBlob(userID, fileID)
	if err != nil {
		return d, nil, err
	}
	f, err := s.Store.Open(d.Hash)
	return d, f, err
}
