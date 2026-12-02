package service

import (
	"context"
	"strings"

	"github.com/punyajain312/bytesafe/backend/internal/apperr"
	"github.com/punyajain312/bytesafe/backend/internal/models"
	"github.com/punyajain312/bytesafe/backend/internal/store"
)

type Admin struct {
	store *store.Store
	files *Files
}

func NewAdmin(st *store.Store, files *Files) *Admin {
	return &Admin{store: st, files: files}
}

func (a *Admin) Stats(ctx context.Context) (models.AdminStats, error) {
	return a.store.AdminStats(ctx)
}

func (a *Admin) Users(ctx context.Context, query string, page, pageSize int) (models.Page[models.AdminUser], error) {
	limit, offset, p := Paging(page, pageSize)
	items, total, err := a.store.AdminListUsers(ctx, strings.TrimSpace(query), limit, offset)
	return models.Page[models.AdminUser]{Items: items, Total: total, Page: p, PageSize: limit}, err
}

// SetRole changes another user's role. Admins cannot change their own role,
// so an admin cannot lock themselves out by accident.
func (a *Admin) SetRole(ctx context.Context, actorID, userID, role string) error {
	if role != models.RoleUser && role != models.RoleAdmin {
		return apperr.Invalid("Role must be user or admin")
	}
	if actorID == userID {
		return apperr.Invalid("You cannot change your own role")
	}
	if err := a.store.SetUserRole(ctx, userID, role); err != nil {
		return err
	}
	// The role is also inside the user's access token. Ending their sessions
	// makes the change take effect when that short-lived token expires.
	return a.store.RevokeAllUserTokens(ctx, userID)
}

func (a *Admin) DeleteUser(ctx context.Context, actorID, userID string) error {
	if actorID == userID {
		return apperr.Invalid("You cannot delete your own account here")
	}
	hashes, err := a.store.DeleteUser(ctx, userID)
	if err != nil {
		return err
	}
	for _, h := range hashes {
		a.files.removeBlob(h)
	}
	return nil
}

func (a *Admin) Files(ctx context.Context, query string, page, pageSize int) (models.Page[models.AdminFile], error) {
	limit, offset, p := Paging(page, pageSize)
	items, total, err := a.store.AdminListFiles(ctx, strings.TrimSpace(query), limit, offset)
	return models.Page[models.AdminFile]{Items: items, Total: total, Page: p, PageSize: limit}, err
}

func (a *Admin) DeleteFile(ctx context.Context, fileID string) error {
	hash, err := a.store.AdminDeleteFile(ctx, fileID)
	if err != nil {
		return err
	}
	a.files.removeBlob(hash)
	return nil
}

func (a *Admin) Unpublish(ctx context.Context, fileID string) error {
	return a.store.AdminUnpublish(ctx, fileID)
}
