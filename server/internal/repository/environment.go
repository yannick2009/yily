package repository

import (
	"context"
	"errors"

	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"gorm.io/gorm"
)

var (
	ErrEnvironmentNotFound = errors.New("environment not found") // ErrNotFound is returned when a record is not found in the database.
)

// EnvironmentRepository defines the interface for interacting with environment data in the database.
type EnvironmentRepository interface {
	Create(ctx context.Context, environment *model.Environment) error                  // Create creates a new environment in the database.
	SetName(ctx context.Context, environmentID id.ID, name string) error               // SetName updates the name of an existing environment in the database.
	SetDescription(ctx context.Context, environmentID id.ID, description string) error // SetDescription updates the description of an existing environment in the database.
	Delete(ctx context.Context, environmentID id.ID) error                             // Delete deletes an environment from the database by its ID.
	GetByID(ctx context.Context, environmentID id.ID) (*model.Environment, error)      // GetByID retrieves an environment from the database by its ID.
	GetAll(ctx context.Context, projectID id.ID) ([]model.Environment, error)          // GetAll retrieves all environments from the database.
	CountByProjectID(ctx context.Context, projectID id.ID) (int64, error)              // CountByProjectID counts the environments of a project.
}

// environmentRepository is a struct that implements the EnvironmentRepository interface.
type environmentRepository struct {
	DB *gorm.DB
}

// NewEnvironmentRepository creates a new instance of environmentRepository with the provided GORM database connection.
func NewEnvironmentRepository(db *gorm.DB) EnvironmentRepository {
	return &environmentRepository{DB: db}
}

// Create creates a new environment in the database.
func (r *environmentRepository) Create(ctx context.Context, environment *model.Environment) error {
	return gorm.G[model.Environment](r.DB).Create(ctx, environment)
}

// SetName updates the name of an existing environment in the database.
func (r *environmentRepository) SetName(ctx context.Context, environmentID id.ID, name string) error {
	affected, err := gorm.G[model.Environment](r.DB).Where("id = ?", environmentID).Update(ctx, "name", name)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEnvironmentNotFound
	}
	return nil
}

// SetDescription updates the description of an existing environment in the database.
func (r *environmentRepository) SetDescription(ctx context.Context, environmentID id.ID, description string) error {
	affected, err := gorm.G[model.Environment](r.DB).Where("id = ?", environmentID).Update(ctx, "description", description)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEnvironmentNotFound
	}
	return nil
}

// Delete deletes an environment from the database by its ID.
func (r *environmentRepository) Delete(ctx context.Context, environmentID id.ID) error {
	affected, err := gorm.G[model.Environment](r.DB).Where("id = ?", environmentID).Delete(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrEnvironmentNotFound
	}
	return nil
}

// GetByID retrieves an environment from the database by its ID.
func (r *environmentRepository) GetByID(ctx context.Context, environmentID id.ID) (*model.Environment, error) {
	environment := new(model.Environment)
	if err := r.DB.WithContext(ctx).Where("id = ?", environmentID).First(environment).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrEnvironmentNotFound
		}
		return nil, err
	}
	return environment, nil
}

// GetAll retrieves all environments from the database, including their variables.
func (r *environmentRepository) GetAll(ctx context.Context, projectID id.ID) ([]model.Environment, error) {
	var environments []model.Environment
	if err := r.DB.WithContext(ctx).Preload("Variables").Where("project_id = ?", projectID).Order("created_at DESC").Find(&environments).Error; err != nil {
		return nil, err
	}
	return environments, nil
}

// CountByProjectID counts the environments of a project.
func (r *environmentRepository) CountByProjectID(ctx context.Context, projectID id.ID) (int64, error) {
	var count int64
	if err := r.DB.WithContext(ctx).Model(&model.Environment{}).Where("project_id = ?", projectID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}
