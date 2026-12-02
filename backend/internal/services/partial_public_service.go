package services

import (
	"balkanid-capstone/internal/models"
	"balkanid-capstone/internal/repo"
)

type PartialPublicService struct {
	repo  *repo.PartialPublicRepo
	users *repo.UserRepo
}

func NewPartialPublicService(r *repo.PartialPublicRepo, users *repo.UserRepo) *PartialPublicService {
	return &PartialPublicService{repo: r, users: users}
}

func (s *PartialPublicService) ShareFile(ownerID, fileID, email string) error {
	return s.repo.Share(ownerID, fileID, normalizeEmail(email))
}

func (s *PartialPublicService) UnshareFile(ownerID, fileID, email string) error {
	return s.repo.Unshare(ownerID, fileID, normalizeEmail(email))
}

func (s *PartialPublicService) GetFileShares(ownerID, fileID string) ([]models.PartialPublic, error) {
	return s.repo.ListForFile(ownerID, fileID)
}

// GetSharedWithMe lists shares addressed to the caller. The email is looked up
// from the caller's own account, never taken from the request, so one user
// cannot list what was shared with another.
func (s *PartialPublicService) GetSharedWithMe(userID string) ([]models.PartialPublic, error) {
	email, err := s.users.GetEmailByID(userID)
	if err != nil {
		return nil, err
	}
	return s.repo.ListForEmail(email)
}
