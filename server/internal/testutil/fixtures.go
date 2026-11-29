package testutil

import (
	"context"
	"strings"
	"testing"

	"github.com/yannick2009/yily/internal/crypto"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"gorm.io/gorm"
)

// DefaultEnvironmentName is the environment created alongside every project by
// the production ProjectService.
const DefaultEnvironmentName = "default"

// TestMasterKey is a deterministic 32-byte AES key used by fixtures to encrypt
// variable versions. Pass Fixtures.MasterKey to the services under test.
const TestMasterKey = "0123456789abcdef0123456789abcdef"

// Fixtures persists valid model graphs through the real repositories, so tests
// exercise the same constraints and cascades as production.
type Fixtures struct {
	t  *testing.T
	DB *gorm.DB

	MasterKey []byte

	Users        repository.UserRepository
	Projects     repository.ProjectRepository
	Environments repository.EnvironmentRepository
	Variables    repository.VariableRepository
	Versions     repository.VariableVersionRepository
	Tags         repository.TagRepository
}

// NewFixtures creates fixtures bound to an isolated database (usually from
// NewDB) and exposes the repositories used to build the graph.
func NewFixtures(t *testing.T, db *gorm.DB) *Fixtures {
	t.Helper()
	return &Fixtures{
		t:            t,
		DB:           db,
		MasterKey:    []byte(TestMasterKey),
		Users:        repository.NewUserRepository(db),
		Projects:     repository.NewProjectRepository(db),
		Environments: repository.NewEnvironmentRepository(db),
		Variables:    repository.NewVariableRepository(db),
		Versions:     repository.NewVariableVersionRepository(db),
		Tags:         repository.NewTagRepository(db),
	}
}

// User persists the single Super Admin account.
func (f *Fixtures) User() *model.User {
	f.t.Helper()
	user := &model.User{Name: "Admin", Email: "admin@example.com", PasswordHash: "hash"}
	if err := f.Users.Create(context.Background(), user); err != nil {
		f.t.Fatalf("fixture user: %v", err)
	}
	return user
}

// Project persists a project named "project" with its default environment,
// which is also appended to the returned project's Environments slice.
func (f *Fixtures) Project() *model.Project {
	return f.ProjectNamed("project")
}

// ProjectNamed persists a project with the given name and its default
// environment, appended to the returned Environments slice.
func (f *Fixtures) ProjectNamed(name string) *model.Project {
	f.t.Helper()
	project := &model.Project{Name: name}
	if err := f.Projects.Create(context.Background(), project); err != nil {
		f.t.Fatalf("fixture project: %v", err)
	}
	env := f.Environment(project.ID, DefaultEnvironmentName)
	project.Environments = append(project.Environments, *env)
	return project
}

// Environment persists an environment in the given project.
func (f *Fixtures) Environment(projectID id.ID, name string) *model.Environment {
	f.t.Helper()
	env := &model.Environment{ProjectID: projectID, Name: name}
	if err := f.Environments.Create(context.Background(), env); err != nil {
		f.t.Fatalf("fixture environment: %v", err)
	}
	return env
}

// Variable persists a variable in the given environment. When value is not
// whitespace-only, it also creates the first active version with the value
// encrypted exactly as the production service does.
func (f *Fixtures) Variable(environmentID id.ID, name, value string) *model.Variable {
	f.t.Helper()
	variable := &model.Variable{Name: name, EnvironmentID: environmentID}
	if err := f.Variables.Create(context.Background(), variable); err != nil {
		f.t.Fatalf("fixture variable: %v", err)
	}
	if strings.TrimSpace(value) != "" {
		f.Version(variable.ID, value)
	}
	return variable
}

// Version persists a new active version of the given variable. The value is
// encrypted with the fixture master key and the production AAD (variable ID +
// version number), so services can decrypt it.
func (f *Fixtures) Version(variableID id.ID, value string) *model.VariableVersion {
	f.t.Helper()
	next, err := f.Versions.GetNextVersion(context.Background(), variableID)
	if err != nil {
		f.t.Fatalf("fixture version number: %v", err)
	}
	encrypted, err := crypto.Encrypt(value, f.MasterKey, variableID, next)
	if err != nil {
		f.t.Fatalf("fixture encrypt version: %v", err)
	}
	version := &model.VariableVersion{
		VariableID: variableID,
		Version:    next,
		Value:      encrypted,
		Active:     true,
	}
	if err := f.Versions.Create(context.Background(), version); err != nil {
		f.t.Fatalf("fixture version: %v", err)
	}
	return version
}

// Tag persists a tag in the given project.
func (f *Fixtures) Tag(projectID id.ID, name string) *model.Tag {
	f.t.Helper()
	tag := &model.Tag{ProjectID: projectID, Name: name}
	if err := f.Tags.Create(context.Background(), tag); err != nil {
		f.t.Fatalf("fixture tag: %v", err)
	}
	return tag
}
