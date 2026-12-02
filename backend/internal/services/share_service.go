package services

import (
	"os"

	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/repo"
	"balkanid-capstone/internal/storage"
)

type ShareService struct {
	Repo  *repo.ShareRepo
	Store *storage.Local
}

func NewShareService(r *repo.ShareRepo, store *storage.Local) *ShareService {
	return &ShareService{Repo: r, Store: store}
}

func (s *ShareService) ListShares() ([]models.PublicFile, error) {
	return s.Repo.ListShares()
}

func (s *ShareService) GetShareByID(id string) (*models.PublicFile, error) {
	return s.Repo.GetShareByID(id)
}

// OpenPublic opens a publicly shared file for download and counts the download.
func (s *ShareService) OpenPublic(shareID string) (models.Download, *os.File, error) {
	d, err := s.Repo.TakeDownload(shareID)
	if err != nil {
		return d, nil, err
	}
	f, err := s.Store.Open(d.Hash)
	return d, f, err
}
