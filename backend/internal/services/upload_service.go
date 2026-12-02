package services

import (
	"io"

	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/repo"
	"balkanid-capstone/internal/storage"
)

type UploadService struct {
	Repo  *repo.UploadRepo
	Store *storage.Local
}

func NewUploadService(r *repo.UploadRepo, store *storage.Local) *UploadService {
	return &UploadService{Repo: r, Store: store}
}

func (s *UploadService) UploadFile(userID string, file io.Reader, filename, mimeType string) (models.UploadResult, error) {
	staged, err := s.Store.Stage(file)
	if err != nil {
		return models.UploadResult{}, err
	}

	isNew, err := s.Repo.SaveUpload(userID, staged.Hash, staged.Size, filename, mimeType,
		func(isNew bool) error {
			if isNew {
				return s.Store.Commit(staged)
			}
			s.Store.Discard(staged) // identical bytes are already stored
			return nil
		})
	if err != nil {
		s.Store.Discard(staged)
		return models.UploadResult{}, err
	}

	return models.UploadResult{Hash: staged.Hash, Filename: filename, Deduplicated: !isNew}, nil
}
