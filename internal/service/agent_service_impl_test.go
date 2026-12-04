package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/client"
	"marketplace/internal/model"
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

// mockAgentRepository simule les appels au repository
type mockAgentRepository struct {
	listFn             func(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error)
	leaderboardFn      func(ctx context.Context, filter repository.LeaderboardFilter) ([]model.Agent, error)
	existsByNameFn     func(ctx context.Context, name string) (bool, error)
	createFn           func(ctx context.Context, a *model.Agent) (*model.Agent, error)
	getByIDFn          func(ctx context.Context, id uuid.UUID) (*model.Agent, error)
	getLatestStableFn  func(ctx context.Context, agentID uuid.UUID) (*model.AgentVersion, error)
	searchFn           func(ctx context.Context, query string) ([]model.Agent, error)
	getVersionByNameFn func(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error)
}

func (m *mockAgentRepository) List(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error) {
	if m.listFn != nil {
		return m.listFn(ctx, filter)
	}
	return nil, nil
}

func (m *mockAgentRepository) Leaderboard(ctx context.Context, filter repository.LeaderboardFilter) ([]model.Agent, error) {
	if m.leaderboardFn != nil {
		return m.leaderboardFn(ctx, filter)
	}
	return nil, nil
}

func (m *mockAgentRepository) ExistsByName(ctx context.Context, name string) (bool, error) {
	if m.existsByNameFn != nil {
		return m.existsByNameFn(ctx, name)
	}
	return false, nil
}

func (m *mockAgentRepository) Create(ctx context.Context, a *model.Agent) (*model.Agent, error) {
	if m.createFn != nil {
		return m.createFn(ctx, a)
	}
	return nil, nil
}

func (m *mockAgentRepository) GetByID(ctx context.Context, id uuid.UUID) (*model.Agent, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockAgentRepository) GetLatestStableVersion(ctx context.Context, agentID uuid.UUID) (*model.AgentVersion, error) {
	if m.getLatestStableFn != nil {
		return m.getLatestStableFn(ctx, agentID)
	}
	return nil, nil
}

func (m *mockAgentRepository) Search(ctx context.Context, query string) ([]model.Agent, error) {
	if m.searchFn != nil {
		return m.searchFn(ctx, query)
	}
	return nil, nil
}

func (m *mockAgentRepository) GetVersionByName(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
	if m.getVersionByNameFn != nil {
		return m.getVersionByNameFn(ctx, name, version)
	}
	return nil, nil, nil
}

type mockAgentSecurityClient struct {
	getVersionSecurityFn func(ctx context.Context, agentID, versionID uuid.UUID) (*client.VersionSecuritySummary, error)
}

func (m *mockAgentSecurityClient) SubmitVersion(_ context.Context, _, _ uuid.UUID, _ string) error {
	return nil
}

func (m *mockAgentSecurityClient) GetVersionSecurity(ctx context.Context, agentID, versionID uuid.UUID) (*client.VersionSecuritySummary, error) {
	if m.getVersionSecurityFn != nil {
		return m.getVersionSecurityFn(ctx, agentID, versionID)
	}
	return nil, nil
}

func TestAgentService_ListAgents(t *testing.T) {
	ctx := context.Background()
	creatorID := uuid.New()
	otherUserID := uuid.New()

	t.Run("Succès - pagination par défaut et uniquement publiés sans filtre", func(t *testing.T) {
		expected := []model.Agent{{ID: uuid.New(), Name: "odin-crawler"}}
		repo := &mockAgentRepository{
			listFn: func(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error) {
				assert.Nil(t, filter.CreatorID)
				assert.False(t, filter.IncludeUnpublished)
				assert.Equal(t, 20, filter.Limit)
				assert.Equal(t, 0, filter.Offset)
				return expected, nil
			},
		}

		agents, err := service.NewAgentService(repo, nil, nil).ListAgents(ctx, service.ListAgentsParams{
			Limit:  0,
			Offset: -5,
		})

		require.NoError(t, err)
		assert.Equal(t, expected, agents)
	})

	t.Run("Succès - creator_id différent du requester exclut les non publiés", func(t *testing.T) {
		repo := &mockAgentRepository{
			listFn: func(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error) {
				require.NotNil(t, filter.CreatorID)
				assert.Equal(t, creatorID, *filter.CreatorID)
				assert.False(t, filter.IncludeUnpublished)
				assert.Equal(t, 100, filter.Limit)
				assert.Equal(t, 10, filter.Offset)
				return []model.Agent{}, nil
			},
		}

		_, err := service.NewAgentService(repo, nil, nil).ListAgents(ctx, service.ListAgentsParams{
			CreatorID:   &creatorID,
			RequesterID: &otherUserID,
			Limit:       500,
			Offset:      10,
		})
		require.NoError(t, err)
	})

	t.Run("Succès - creator_id identique au requester inclut les non publiés", func(t *testing.T) {
		repo := &mockAgentRepository{
			listFn: func(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error) {
				require.NotNil(t, filter.CreatorID)
				assert.Equal(t, creatorID, *filter.CreatorID)
				assert.True(t, filter.IncludeUnpublished)
				assert.Equal(t, 15, filter.Limit)
				return []model.Agent{}, nil
			},
		}

		_, err := service.NewAgentService(repo, nil, nil).ListAgents(ctx, service.ListAgentsParams{
			CreatorID:   &creatorID,
			RequesterID: &creatorID,
			Limit:       15,
		})
		require.NoError(t, err)
	})

	t.Run("Erreur SQL propagée", func(t *testing.T) {
		repo := &mockAgentRepository{
			listFn: func(ctx context.Context, filter repository.ListAgentsFilter) ([]model.Agent, error) {
				return nil, errors.New("db error")
			},
		}

		agents, err := service.NewAgentService(repo, nil, nil).ListAgents(ctx, service.ListAgentsParams{})

		assert.Error(t, err)
		assert.Nil(t, agents)
	})
}

func TestAgentService_GetLeaderboard(t *testing.T) {
	ctx := context.Background()

	t.Run("Succès - tri downloads et limite 20 par défaut", func(t *testing.T) {
		expected := []model.Agent{{ID: uuid.New(), Name: "top-downloads", DownloadsCount: 500}}
		repo := &mockAgentRepository{
			leaderboardFn: func(_ context.Context, filter repository.LeaderboardFilter) ([]model.Agent, error) {
				assert.Equal(t, repository.LeaderboardSortDownloads, filter.Sort)
				assert.Empty(t, filter.Category)
				assert.Equal(t, 3, filter.MinReviews)
				assert.Equal(t, 20, filter.Limit)
				return expected, nil
			},
		}

		agents, err := service.NewAgentService(repo, nil, nil).GetLeaderboard(ctx, service.LeaderboardParams{})
		require.NoError(t, err)
		assert.Equal(t, expected, agents)
	})

	t.Run("Succès - plafond limit à 50 et tri rating avec seuil d'avis", func(t *testing.T) {
		repo := &mockAgentRepository{
			leaderboardFn: func(_ context.Context, filter repository.LeaderboardFilter) ([]model.Agent, error) {
				assert.Equal(t, repository.LeaderboardSortRating, filter.Sort)
				assert.Equal(t, "devtools", filter.Category)
				assert.Equal(t, 3, filter.MinReviews)
				assert.Equal(t, 50, filter.Limit)
				return []model.Agent{}, nil
			},
		}

		_, err := service.NewAgentService(repo, nil, nil).GetLeaderboard(ctx, service.LeaderboardParams{
			Sort:     "rating",
			Category: "  devtools  ",
			Limit:    200,
		})
		require.NoError(t, err)
	})

	t.Run("Succès - tri trending transmis", func(t *testing.T) {
		repo := &mockAgentRepository{
			leaderboardFn: func(_ context.Context, filter repository.LeaderboardFilter) ([]model.Agent, error) {
				assert.Equal(t, repository.LeaderboardSortTrending, filter.Sort)
				assert.Equal(t, 10, filter.Limit)
				return []model.Agent{}, nil
			},
		}

		_, err := service.NewAgentService(repo, nil, nil).GetLeaderboard(ctx, service.LeaderboardParams{
			Sort:  "trending",
			Limit: 10,
		})
		require.NoError(t, err)
	})
}

func TestAgentService_CheckAgentName(t *testing.T) {
	ctx := context.Background()

	t.Run("Succès - normalisation en minuscules et disponible", func(t *testing.T) {
		repo := &mockAgentRepository{
			existsByNameFn: func(_ context.Context, name string) (bool, error) {
				assert.Equal(t, "odin-crawler_2", name)
				return false, nil
			},
		}

		res, err := service.NewAgentService(repo, nil, nil).CheckAgentName(ctx, "  Odin-Crawler_2  ")
		require.NoError(t, err)
		assert.Equal(t, "odin-crawler_2", res.Name)
		assert.True(t, res.Available)
	})

	t.Run("Succès - nom déjà pris renvoie available=false", func(t *testing.T) {
		repo := &mockAgentRepository{
			existsByNameFn: func(_ context.Context, name string) (bool, error) {
				assert.Equal(t, "odin-crawler", name)
				return true, nil
			},
		}

		res, err := service.NewAgentService(repo, nil, nil).CheckAgentName(ctx, "ODIN-CRAWLER")
		require.NoError(t, err)
		assert.Equal(t, "odin-crawler", res.Name)
		assert.False(t, res.Available)
	})

	t.Run("Erreur - formats invalides refusés sans appel BD", func(t *testing.T) {
		repo := &mockAgentRepository{
			existsByNameFn: func(_ context.Context, _ string) (bool, error) {
				t.Fatal("le repository ne doit pas être appelé pour un nom invalide")
				return false, nil
			},
		}
		svc := service.NewAgentService(repo, nil, nil)

		for _, invalid := range []string{"", "ab", "-odin", "odin-", "odin crawler", "odin@agent", strings.Repeat("a", 256)} {
			_, err := svc.CheckAgentName(ctx, invalid)
			assert.ErrorIs(t, err, service.ErrInvalidAgentName)
		}
	})
}

func TestAgentService_SearchPackages(t *testing.T) {
	ctx := context.Background()

	t.Run("Succès - Recherche déléguée au repo", func(t *testing.T) {
		expectedAgents := []model.Agent{
			{ID: uuid.New(), Name: "odin-crawler"},
		}
		repo := &mockAgentRepository{
			searchFn: func(ctx context.Context, query string) ([]model.Agent, error) {
				assert.Equal(t, "crawler", query)
				return expectedAgents, nil
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agents, err := svc.SearchPackages(ctx, "crawler")

		assert.NoError(t, err)
		assert.Equal(t, expectedAgents, agents)
	})

	t.Run("Erreur SQL propagée", func(t *testing.T) {
		repo := &mockAgentRepository{
			searchFn: func(ctx context.Context, query string) ([]model.Agent, error) {
				return nil, errors.New("db error")
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agents, err := svc.SearchPackages(ctx, "crawler")

		assert.Error(t, err)
		assert.Nil(t, agents)
	})
}

func TestAgentService_GetPackageVersion(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()
	mockAgent := &model.Agent{ID: agentID, Name: "odin-crawler"}
	mockVersion := &model.AgentVersion{ID: uuid.New(), AgentID: agentID, Version: "1.0.0", PublishedAt: time.Now()}

	t.Run("Succès - Agent et version trouvés", func(t *testing.T) {
		repo := &mockAgentRepository{
			getVersionByNameFn: func(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
				assert.Equal(t, "odin-crawler", name)
				assert.Equal(t, "1.0.0", version)
				return mockAgent, mockVersion, nil
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agent, ver, err := svc.GetPackageVersion(ctx, "odin-crawler", "1.0.0")

		assert.NoError(t, err)
		assert.Equal(t, mockAgent, agent)
		assert.Equal(t, mockVersion, ver)
	})

	t.Run("Erreur - ErrPackageNotFound quand l'agent est nil", func(t *testing.T) {
		repo := &mockAgentRepository{
			getVersionByNameFn: func(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
				return nil, nil, nil
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agent, ver, err := svc.GetPackageVersion(ctx, "unknown-agent", "1.0.0")

		assert.ErrorIs(t, err, service.ErrPackageNotFound)
		assert.Nil(t, agent)
		assert.Nil(t, ver)
	})

	t.Run("Erreur - ErrVersionNotFound quand la version est nil", func(t *testing.T) {
		repo := &mockAgentRepository{
			getVersionByNameFn: func(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
				return mockAgent, nil, nil
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agent, ver, err := svc.GetPackageVersion(ctx, "odin-crawler", "9.9.9")

		assert.ErrorIs(t, err, service.ErrVersionNotFound)
		assert.Nil(t, agent)
		assert.Nil(t, ver)
	})

	t.Run("Erreur SQL propagée", func(t *testing.T) {
		repo := &mockAgentRepository{
			getVersionByNameFn: func(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
				return nil, nil, errors.New("db query failed")
			},
		}

		svc := service.NewAgentService(repo, nil, nil)
		agent, ver, err := svc.GetPackageVersion(ctx, "odin-crawler", "1.0.0")

		assert.Error(t, err)
		assert.Nil(t, agent)
		assert.Nil(t, ver)
	})
}

func TestAgentService_SearchPackages_MotCleVide(t *testing.T) {
	ctx := context.Background()

	t.Run("Mot-clé vide - liste vide sans appel au repo", func(t *testing.T) {
		repo := &mockAgentRepository{
			searchFn: func(ctx context.Context, query string) ([]model.Agent, error) {
				t.Fatal("le repository ne doit pas être appelé quand q est vide")
				return nil, nil
			},
		}

		agents, err := service.NewAgentService(repo, nil, nil).SearchPackages(ctx, "")

		assert.NoError(t, err)
		assert.NotNil(t, agents)
		assert.Empty(t, agents)
	})
}

func TestAgentService_GetAgentSecurity(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()
	versionID := uuid.New()
	runID := uuid.New()

	t.Run("Agent inexistant renvoie nil", func(t *testing.T) {
		repo := &mockAgentRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				return nil, nil
			},
		}

		summary, err := service.NewAgentService(repo, nil, nil).GetAgentSecurity(ctx, agentID)
		require.NoError(t, err)
		assert.Nil(t, summary)
	})

	t.Run("Agent sans version stable renvoie uniquement agent.secure", func(t *testing.T) {
		repo := &mockAgentRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				return &model.Agent{ID: agentID, Secure: false}, nil
			},
			getLatestStableFn: func(_ context.Context, id uuid.UUID) (*model.AgentVersion, error) {
				return nil, nil
			},
		}

		summary, err := service.NewAgentService(repo, nil, nil).GetAgentSecurity(ctx, agentID)
		require.NoError(t, err)
		require.NotNil(t, summary)
		assert.Equal(t, agentID, summary.AgentID)
		assert.False(t, summary.Secure)
		assert.Nil(t, summary.VersionID)
		assert.Nil(t, summary.SecurityRunID)
	})

	t.Run("Version stable avec security_run_id enrichit statut et niveau de risque", func(t *testing.T) {
		risk := "low"
		repo := &mockAgentRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				return &model.Agent{ID: agentID, Secure: true}, nil
			},
			getLatestStableFn: func(_ context.Context, id uuid.UUID) (*model.AgentVersion, error) {
				return &model.AgentVersion{
					ID:            versionID,
					AgentID:       agentID,
					Version:       "1.4.0",
					IsStable:      true,
					ReviewStatus:  model.ReviewStatusPublished,
					SecurityRunID: &runID,
				}, nil
			},
		}
		secClient := &mockAgentSecurityClient{
			getVersionSecurityFn: func(_ context.Context, aID, vID uuid.UUID) (*client.VersionSecuritySummary, error) {
				assert.Equal(t, agentID, aID)
				assert.Equal(t, versionID, vID)
				return &client.VersionSecuritySummary{
					Status:    "passed",
					RiskLevel: &risk,
				}, nil
			},
		}

		summary, err := service.NewAgentService(repo, nil, secClient).GetAgentSecurity(ctx, agentID)
		require.NoError(t, err)
		require.NotNil(t, summary)
		assert.True(t, summary.Secure)
		require.NotNil(t, summary.VersionID)
		assert.Equal(t, versionID, *summary.VersionID)
		require.NotNil(t, summary.Version)
		assert.Equal(t, "1.4.0", *summary.Version)
		require.NotNil(t, summary.ReviewStatus)
		assert.Equal(t, model.ReviewStatusPublished, *summary.ReviewStatus)
		require.NotNil(t, summary.SecurityRunID)
		assert.Equal(t, runID, *summary.SecurityRunID)
		require.NotNil(t, summary.Status)
		assert.Equal(t, "passed", *summary.Status)
		require.NotNil(t, summary.RiskLevel)
		assert.Equal(t, "low", *summary.RiskLevel)
	})

	t.Run("Service security injoignable ne bloque pas la réponse publique", func(t *testing.T) {
		repo := &mockAgentRepository{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				return &model.Agent{ID: agentID, Secure: true}, nil
			},
			getLatestStableFn: func(_ context.Context, id uuid.UUID) (*model.AgentVersion, error) {
				return &model.AgentVersion{
					ID:            versionID,
					AgentID:       agentID,
					Version:       "1.4.0",
					IsStable:      true,
					ReviewStatus:  model.ReviewStatusPending,
					SecurityRunID: &runID,
				}, nil
			},
		}
		secClient := &mockAgentSecurityClient{
			getVersionSecurityFn: func(_ context.Context, _, _ uuid.UUID) (*client.VersionSecuritySummary, error) {
				return nil, errors.New("connection refused")
			},
		}

		summary, err := service.NewAgentService(repo, nil, secClient).GetAgentSecurity(ctx, agentID)
		require.NoError(t, err)
		require.NotNil(t, summary)
		assert.True(t, summary.Secure)
		require.NotNil(t, summary.SecurityRunID)
		assert.Equal(t, runID, *summary.SecurityRunID)
		assert.Nil(t, summary.Status)
		assert.Nil(t, summary.RiskLevel)
	})
}
