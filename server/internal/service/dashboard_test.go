package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/yannick2009/yily/internal/domain/model"
	"github.com/yannick2009/yily/internal/domain/types"
	"github.com/yannick2009/yily/internal/id"
	"github.com/yannick2009/yily/internal/repository"
	"github.com/yannick2009/yily/internal/service"
	"github.com/yannick2009/yily/internal/testutil"
)

// newDashboardService wires the real project, environment, variable, PAT and
// audit repositories against an isolated database.
func newDashboardService(t *testing.T) (*testutil.Fixtures, service.DashboardService, repository.PATRepository) {
	t.Helper()

	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	pats := repository.NewPATRepository(fx.DB)
	audit := service.NewAuditService(repository.NewAuditRepository(fx.DB))
	svc := service.NewDashboardService(fx.Projects, fx.Environments, fx.Variables, pats, audit)
	return fx, svc, pats
}

// stubAuditService is an AuditService whose List always fails.
type stubAuditService struct {
	service.AuditService
	listErr error
}

func (s *stubAuditService) List(_ context.Context, _ service.AuditFilter) (*service.AuditList, error) {
	return nil, s.listErr
}

// stubEnvCountRepo is an EnvironmentRepository whose CountByProjectID fails.
type stubEnvCountRepo struct {
	repository.EnvironmentRepository
	countErr error
}

func (s *stubEnvCountRepo) CountByProjectID(_ context.Context, _ id.ID) (int64, error) {
	return 0, s.countErr
}

func Test_DashboardService_GetDashboard_Stats(t *testing.T) {
	ctx := context.Background()
	fx, svc, pats := newDashboardService(t)
	user := fx.User()

	// An empty instance reports zeros.
	dash, err := svc.GetDashboard(ctx, user.ID)
	require.NoError(t, err)
	require.Zero(t, dash.Stats.Projects)
	require.Zero(t, dash.Stats.Environments)
	require.Zero(t, dash.Stats.Variables)
	require.Zero(t, dash.Stats.Tokens)

	// Two projects: the first gets an extra environment, each gets a variable.
	p1 := fx.Project()
	p2 := fx.ProjectNamed("two")
	staging := fx.Environment(p1.ID, "staging")
	fx.Variable(staging.ID, "A", "1")
	fx.Variable(p2.Environments[0].ID, "B", "2")

	for i := 0; i < 3; i++ {
		require.NoError(t, pats.Create(ctx, &model.PersonalAccessToken{
			UserID:    user.ID,
			Name:      fmt.Sprintf("t%d", i),
			Scope:     types.PATScopeRead,
			TokenHash: fmt.Sprintf("hash%d", i),
		}))
	}

	// A revoked token must not be counted by the dashboard.
	revokedAt := time.Now()
	require.NoError(t, pats.Create(ctx, &model.PersonalAccessToken{
		UserID:    user.ID,
		Name:      "revoked",
		Scope:     types.PATScopeRead,
		TokenHash: "hash-revoked",
		RevokedAt: &revokedAt,
	}))

	dash, err = svc.GetDashboard(ctx, user.ID)
	require.NoError(t, err)
	require.Equal(t, 2, dash.Stats.Projects)
	require.Equal(t, 3, dash.Stats.Environments, "default p1 + staging + default p2")
	require.Equal(t, 2, dash.Stats.Variables)
	require.Equal(t, 3, dash.Stats.Tokens, "only non-revoked tokens are counted")
}

func Test_DashboardService_GetDashboard_RecentActivityCapped(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newDashboardService(t)
	user := fx.User()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < 12; i++ {
		require.NoError(t, fx.DB.Create(&model.AuditEvent{
			Action:    fmt.Sprintf("a%02d", i),
			CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}).Error)
	}

	dash, err := svc.GetDashboard(ctx, user.ID)
	require.NoError(t, err)
	require.Len(t, dash.RecentActivity, 10, "recent activity is capped at 10")
	require.Equal(t, "a11", dash.RecentActivity[0].Action, "newest first")
	require.Equal(t, "a02", dash.RecentActivity[9].Action)
}

func Test_DashboardService_GetDashboard_ProjectSummaries(t *testing.T) {
	ctx := context.Background()
	fx, svc, _ := newDashboardService(t)
	user := fx.User()

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var projects []*model.Project
	for i := 0; i < 12; i++ {
		projects = append(projects, fx.ProjectNamed(fmt.Sprintf("p%02d", i)))
	}
	require.Len(t, projects, 12)

	// Give the newest project an extra environment and a variable.
	extraEnv := fx.Environment(projects[11].ID, "staging")
	fx.Variable(extraEnv.ID, "A", "1")

	// Distinct UpdatedAt so the newest-first sort is deterministic.
	for i, p := range projects {
		require.NoError(t, fx.DB.Model(&model.Project{}).Where("id = ?", p.ID).
			Update("updated_at", base.Add(time.Duration(i)*time.Hour)).Error)
	}

	dash, err := svc.GetDashboard(ctx, user.ID)
	require.NoError(t, err)

	// Summaries are capped at 10 and sorted newest first…
	require.Len(t, dash.Projects, 10)
	require.Equal(t, "p11", dash.Projects[0].Name, "newest UpdatedAt first")
	require.Equal(t, "p02", dash.Projects[9].Name)
	require.Equal(t, 2, dash.Projects[0].EnvironmentCount, "default + staging")
	require.Equal(t, 1, dash.Projects[0].VariableCount)

	// …while the totals still include all 12 projects.
	require.Equal(t, 12, dash.Stats.Projects)
	require.Equal(t, 13, dash.Stats.Environments, "12 defaults + 1 staging")
	require.Equal(t, 1, dash.Stats.Variables)
}

func Test_DashboardService_GetDashboard_Errors(t *testing.T) {
	ctx := context.Background()
	fx := testutil.NewFixtures(t, testutil.NewDB(t))
	fx.Project()
	boom := errors.New("boom")

	t.Run("audit error", func(t *testing.T) {
		pats := repository.NewPATRepository(fx.DB)
		svc := service.NewDashboardService(fx.Projects, fx.Environments, fx.Variables, pats, &stubAuditService{listErr: boom})

		_, err := svc.GetDashboard(ctx, id.New(id.PrefixUser))
		require.ErrorIs(t, err, boom)
	})

	t.Run("repository error", func(t *testing.T) {
		pats := repository.NewPATRepository(fx.DB)
		audit := service.NewAuditService(repository.NewAuditRepository(fx.DB))
		svc := service.NewDashboardService(fx.Projects, &stubEnvCountRepo{countErr: boom}, fx.Variables, pats, audit)

		_, err := svc.GetDashboard(ctx, id.New(id.PrefixUser))
		require.ErrorIs(t, err, boom)
	})
}
