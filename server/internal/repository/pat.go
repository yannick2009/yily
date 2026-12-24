package repository

import (
	"context"
	"errors"
	"time"

	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"gorm.io/gorm"
)

var (
	ErrPATNotFound = errors.New("personal access token not found") // ErrPATNotFound is returned when no PAT matches the given ID or SHA-256 token hash.
)

// PATRepository defines the interface for Personal Access Token persistence.
type PATRepository interface {
	Create(ctx context.Context, pat *model.PersonalAccessToken) error                                                         // Create persists a new PAT storing only its SHA-256 hash.
	GetByTokenHash(ctx context.Context, tokenHash string) (*model.PersonalAccessToken, error)                                 // GetByTokenHash retrieves a PAT by its SHA-256 hash during Bearer authentication.
	GetByID(ctx context.Context, id id.ID) (*model.PersonalAccessToken, error)                                                // GetByID retrieves a PAT by its ID.
	GetAllByUserID(ctx context.Context, userID id.ID) ([]model.PersonalAccessToken, error)                                    // GetAllByUserID retrieves all PAT metadata belonging to a user.
	CountByUserID(ctx context.Context, userID id.ID) (int64, error)                                                           // CountByUserID counts the PATs belonging to a user.
	CountActiveByUserID(ctx context.Context, userID id.ID) (int64, error)                                                     // CountActiveByUserID counts the non-revoked PATs belonging to a user.
	RevokeByID(ctx context.Context, id id.ID, userID id.ID, revokedAt time.Time) error                                        // RevokeByID marks a user's PAT as revoked by its ID.
	Rotate(ctx context.Context, oldID id.ID, userID id.ID, revokedAt time.Time, replacement *model.PersonalAccessToken) error // Rotate atomically revokes the old PAT and persists its replacement so neither write is applied if the other fails.
	TouchLastUsed(ctx context.Context, id id.ID, lastUsedAt time.Time) error                                                  // TouchLastUsed updates the LastUsedAt timestamp of a PAT after a successful authentication.
}

// patRepository implements PATRepository.
type patRepository struct {
	DB *gorm.DB
}

// NewPATRepository creates a new PATRepository.
func NewPATRepository(db *gorm.DB) PATRepository {
	return &patRepository{DB: db}
}

// Create persists a new PAT record in the database.
func (r *patRepository) Create(ctx context.Context, pat *model.PersonalAccessToken) error {
	return gorm.G[model.PersonalAccessToken](r.DB).Create(ctx, pat)
}

// GetByTokenHash retrieves a PAT by its SHA-256 token hash to verify incoming Bearer tokens.
func (r *patRepository) GetByTokenHash(ctx context.Context, tokenHash string) (*model.PersonalAccessToken, error) {
	pat := new(model.PersonalAccessToken)
	if err := r.DB.WithContext(ctx).Where("token_hash = ?", tokenHash).First(pat).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPATNotFound
		}
		return nil, err
	}
	return pat, nil
}

// GetByID retrieves a PAT by its ID.
func (r *patRepository) GetByID(ctx context.Context, id id.ID) (*model.PersonalAccessToken, error) {
	pat := new(model.PersonalAccessToken)
	if err := r.DB.WithContext(ctx).Where("id = ?", id).First(pat).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPATNotFound
		}
		return nil, err
	}
	return pat, nil
}

// GetAllByUserID retrieves all PATs belonging to a user ordered by creation date descending.
func (r *patRepository) GetAllByUserID(ctx context.Context, userID id.ID) ([]model.PersonalAccessToken, error) {
	return gorm.G[model.PersonalAccessToken](r.DB).Where("user_id = ?", userID).Order("created_at DESC").Find(ctx)
}

// CountByUserID counts the PATs belonging to a user.
func (r *patRepository) CountByUserID(ctx context.Context, userID id.ID) (int64, error) {
	var count int64
	if err := r.DB.WithContext(ctx).Model(&model.PersonalAccessToken{}).Where("user_id = ?", userID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountActiveByUserID counts the non-revoked PATs belonging to a user.
func (r *patRepository) CountActiveByUserID(ctx context.Context, userID id.ID) (int64, error) {
	var count int64
	if err := r.DB.WithContext(ctx).Model(&model.PersonalAccessToken{}).Where("user_id = ? AND revoked_at IS NULL", userID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// TouchLastUsed records a successful authentication by setting last_used_at on the PAT.
func (r *patRepository) TouchLastUsed(ctx context.Context, id id.ID, lastUsedAt time.Time) error {
	return r.DB.WithContext(ctx).
		Model(&model.PersonalAccessToken{}).
		Where("id = ?", id).
		Update("last_used_at", lastUsedAt).Error
}

// RevokeByID sets revoked_at on an active PAT owned by the user, or returns ErrPATNotFound if the ID does not belong to them.
func (r *patRepository) RevokeByID(ctx context.Context, id id.ID, userID id.ID, revokedAt time.Time) error {
	res := r.DB.WithContext(ctx).
		Model(&model.PersonalAccessToken{}).
		Where("id = ? AND user_id = ? AND revoked_at IS NULL", id, userID).
		Update("revoked_at", revokedAt)
	if res.Error != nil {
		return res.Error
	}
	// If no active row was updated, check whether the PAT does not exist for this user or was already revoked (idempotent).
	if res.RowsAffected == 0 {
		var count int64
		if err := r.DB.WithContext(ctx).Model(&model.PersonalAccessToken{}).Where("id = ? AND user_id = ?", id, userID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrPATNotFound
		}
	}
	return nil
}

// Rotate revokes the old PAT and creates its replacement in one transaction, so a failure rolls back both writes.
func (r *patRepository) Rotate(ctx context.Context, oldID id.ID, userID id.ID, revokedAt time.Time, replacement *model.PersonalAccessToken) error {
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		res := tx.Model(&model.PersonalAccessToken{}).
			Where("id = ? AND user_id = ? AND revoked_at IS NULL", oldID, userID).
			Update("revoked_at", revokedAt)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return ErrPATNotFound
		}

		return gorm.G[model.PersonalAccessToken](tx).Create(ctx, replacement)
	})
}
