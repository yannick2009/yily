package repository

import (
	"context"
	"errors"
	"strings"

	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"gorm.io/gorm"
)

var (
	ErrVariableNotFound          = errors.New("variable not found")                               // ErrVariableNotFound is returned when a variable is not found in the database.
	ErrVariableNameAlreadyExists = errors.New("variable name already exists in this environment") // ErrVariableNameAlreadyExists is returned when a variable name already exists in the environment.
)

// VariableRepository defines the interface for interacting with variable data in the database.
type VariableRepository interface {
	Create(ctx context.Context, variable *model.Variable) error                                         // Create creates a new variable in the database.
	SetName(ctx context.Context, variableID id.ID, name string) error                                   // SetName updates the name of an existing variable in the database.
	Delete(ctx context.Context, variableID id.ID) error                                                 // Delete deletes a variable from the database by its ID.
	GetByID(ctx context.Context, variableID id.ID) (*model.Variable, error)                             // GetByID retrieves a variable from the database by its ID.
	GetByNames(ctx context.Context, environmentID id.ID, names []string) ([]model.Variable, error)      // GetByNames retrieves variables by their names in an environment.
	List(ctx context.Context, environmentID id.ID, filter VariableListFilter) ([]model.Variable, error) // List retrieves all variables of an environment matching the given filter.
	CountByProjectID(ctx context.Context, projectID id.ID) (int64, error)                               // CountByProjectID counts the variables across all environments of a project.
	CountByEnvironmentID(ctx context.Context, environmentID id.ID) (int64, error)                       // CountByEnvironmentID counts the variables of an environment.
	SetTags(ctx context.Context, variableID id.ID, tagIDs []id.ID) error                                // SetTags replaces the set of tags associated with a variable.
}

// VariableSortField identifies a supported sort column for variable listing.
type VariableSortField string

const (
	VariableSortByName      VariableSortField = "name"       // VariableSortByName sorts variables alphabetically by name.
	VariableSortByCreatedAt VariableSortField = "created_at" // VariableSortByCreatedAt sorts variables by creation date.
)

// VariableSortOrder identifies a sort direction for variable listing.
type VariableSortOrder string

const (
	VariableSortAsc  VariableSortOrder = "asc"  // VariableSortAsc orders results in ascending order.
	VariableSortDesc VariableSortOrder = "desc" // VariableSortDesc orders results in descending order.
)

// VariableListFilter filters the variable listing of an environment.
type VariableListFilter struct {
	Search string            // Search matches variable names case-insensitively (empty for no filter).
	TagIDs []id.ID           // TagIDs filters to variables that have at least one of these tags (empty for no filter).
	Sort   VariableSortField // Sort column; defaults to name when empty.
	Order  VariableSortOrder // Order direction; defaults to ascending when empty.
}

// variableRepository is a struct that implements the VariableRepository interface.
type variableRepository struct {
	DB *gorm.DB
}

// NewVariableRepository creates a new instance of variableRepository with the provided GORM database connection.
func NewVariableRepository(db *gorm.DB) VariableRepository {
	return &variableRepository{DB: db}
}

// Create creates a new variable in the database.
func (r *variableRepository) Create(ctx context.Context, variable *model.Variable) error {
	if err := gorm.G[model.Variable](r.DB).Create(ctx, variable); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrVariableNameAlreadyExists
		}
		return err
	}
	return nil
}

// SetName updates the name of an existing variable in the database.
func (r *variableRepository) SetName(ctx context.Context, variableID id.ID, name string) error {
	affected, err := gorm.G[model.Variable](r.DB).Where("id = ?", variableID).Update(ctx, "name", name)
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return ErrVariableNameAlreadyExists
		}
		return err
	}
	if affected == 0 {
		return ErrVariableNotFound
	}
	return nil
}

// Delete deletes a variable from the database by its ID.
func (r *variableRepository) Delete(ctx context.Context, variableID id.ID) error {
	affected, err := gorm.G[model.Variable](r.DB).Where("id = ?", variableID).Delete(ctx)
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrVariableNotFound
	}
	return nil
}

// GetByID retrieves a variable from the database by its ID, including its tags.
func (r *variableRepository) GetByID(ctx context.Context, variableID id.ID) (*model.Variable, error) {
	variable := new(model.Variable)
	if err := r.DB.WithContext(ctx).Preload("Tags", orderTags).Where("id = ?", variableID).First(variable).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrVariableNotFound
		}
		return nil, err
	}
	return variable, nil
}

// GetByNames retrieves variables with exact names from the given environment.
func (r *variableRepository) GetByNames(ctx context.Context, environmentID id.ID, names []string) ([]model.Variable, error) {
	if len(names) == 0 {
		return []model.Variable{}, nil
	}

	variables, err := gorm.G[model.Variable](r.DB).
		Where("environment_id = ? AND name IN ?", environmentID, names).
		Find(ctx)
	if err != nil {
		return nil, err
	}
	return variables, nil
}

// CountByProjectID counts the variables across all environments of a project.
func (r *variableRepository) CountByProjectID(ctx context.Context, projectID id.ID) (int64, error) {
	var count int64
	if err := r.DB.WithContext(ctx).
		Model(&model.Variable{}).
		Joins("JOIN environments ON environments.id = variables.environment_id").
		Where("environments.project_id = ?", projectID).
		Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// CountByEnvironmentID counts the variables of an environment.
func (r *variableRepository) CountByEnvironmentID(ctx context.Context, environmentID id.ID) (int64, error) {
	var count int64
	if err := r.DB.WithContext(ctx).Model(&model.Variable{}).Where("environment_id = ?", environmentID).Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// List retrieves all variables of the given environment matching the filter,
// including their tags and active-value status. Variable names are stored
// uppercase, so the search term is normalized to match them.
func (r *variableRepository) List(ctx context.Context, environmentID id.ID, filter VariableListFilter) ([]model.Variable, error) {
	query := r.DB.WithContext(ctx).Preload("Tags", orderTags).Where("environment_id = ?", environmentID).Order(variableSortClause(filter.Sort, filter.Order))

	if search := strings.ToUpper(strings.TrimSpace(filter.Search)); search != "" {
		query = query.Where("name LIKE ?", "%"+search+"%")
	}
	if len(filter.TagIDs) > 0 {
		query = query.Where("EXISTS (SELECT 1 FROM variable_tags WHERE variable_tags.variable_id = variables.id AND variable_tags.tag_id IN ?)", filter.TagIDs)
	}

	var variables []model.Variable
	if err := query.Find(&variables).Error; err != nil {
		return nil, err
	}

	if err := r.markActive(ctx, variables); err != nil {
		return nil, err
	}

	return variables, nil
}

// markActive sets each variable's Active flag to whether it has an active
// version, using a single query for the whole batch (without loading the
// encrypted version values).
func (r *variableRepository) markActive(ctx context.Context, variables []model.Variable) error {
	if len(variables) == 0 {
		return nil
	}

	ids := make([]id.ID, 0, len(variables))
	for _, v := range variables {
		ids = append(ids, v.ID)
	}

	var activeIDs []id.ID
	if err := r.DB.WithContext(ctx).
		Model(&model.VariableVersion{}).
		Where("variable_id IN ? AND active = ?", ids, true).
		Distinct("variable_id").
		Pluck("variable_id", &activeIDs).Error; err != nil {
		return err
	}

	active := make(map[id.ID]bool, len(activeIDs))
	for _, id := range activeIDs {
		active[id] = true
	}
	for i := range variables {
		variables[i].Active = active[variables[i].ID]
	}

	return nil
}

// SetTags replaces the set of tags associated with a variable.
func (r *variableRepository) SetTags(ctx context.Context, variableID id.ID, tagIDs []id.ID) error {
	// Resolve the variable's project via its environment to scope the tags.
	v, err := gorm.G[model.Variable](r.DB).Where("id = ?", variableID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrVariableNotFound
		}
		return err
	}

	variable := model.Variable{ID: variableID}

	// No tags means "remove them all".
	if len(tagIDs) == 0 {
		return r.DB.Model(&variable).Association("Tags").Clear()
	}

	env, err := gorm.G[model.Environment](r.DB).Where("id = ?", v.EnvironmentID).First(ctx)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrEnvironmentNotFound
		}
		return err
	}

	// Fetch the tag models (the generic API does not expose Association, hence plain r.DB below).
	tags, err := gorm.G[model.Tag](r.DB).Where("id IN ?", tagIDs).Find(ctx)
	if err != nil {
		return err
	}
	for _, tag := range tags {
		if tag.ProjectID != env.ProjectID {
			return ErrTagNotInProject
		}
	}

	return r.DB.Model(&variable).Association("Tags").Replace(tags)
}

// orderTags sorts preloaded tags alphabetically (case-insensitive, then by ID as
// a deterministic tiebreaker) so every API response exposes the same stable order.
func orderTags(db *gorm.DB) *gorm.DB {
	return db.Order("LOWER(tags.name) ASC, tags.id ASC")
}

// variableSortClause maps a sort field + order to a SQL ORDER BY clause. Unknown values fall back to name ascending to keep listings deterministic.
func variableSortClause(sort VariableSortField, order VariableSortOrder) string {
	column := "name"
	if sort == VariableSortByCreatedAt {
		column = "created_at"
	}
	direction := "ASC"
	if order == VariableSortDesc {
		direction = "DESC"
	}
	return column + " " + direction
}
