package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

func TestAgentHandler_Create(t *testing.T) {
	validBody := `{
		"name": "odin-crawler",
		"category": "data",
		"agent_type": "tool",
		"runtime": "go"
	}`

	cases := []struct {
		name       string
		body       string
		svcErr     error
		wantStatus int
		wantError  string
	}{
		{"409 - nom déjà utilisé (insensible à la casse)", validBody, repository.ErrAgentAlreadyExists, http.StatusConflict, "un agent avec ce nom existe déjà"},
		{"400 - format de nom invalide", validBody, service.ErrInvalidAgentName, http.StatusBadRequest, "format de nom invalide"},
		{"500 - erreur inattendue", validBody, errors.New("db down"), http.StatusInternalServerError, "erreur interne lors de la création de l'agent"},
		{"400 - JSON invalide sans détail interne", `{"name": 42}`, nil, http.StatusBadRequest, "données invalides"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mockSvc := &mockAgentService{
				createFn: func(ctx context.Context, input dto.CreateAgentRequest) (*model.Agent, error) {
					return nil, tc.svcErr
				},
			}

			r, signForUser := setupCatalogAuthRouter(t, mockSvc)
			req, _ := http.NewRequest(http.MethodPost, "/api/v1/agents", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer "+signForUser(uuid.New()))
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)

			assert.Equal(t, tc.wantStatus, w.Code)

			var res dto.ErrorResponse
			assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
			assert.Equal(t, tc.wantError, res.Error)
			if tc.svcErr == nil || !errors.Is(tc.svcErr, service.ErrInvalidAgentName) {
				assert.Empty(t, res.Details, "aucun détail interne ne doit être exposé")
			}
		})
	}

	t.Run("201 - agent créé", func(t *testing.T) {
		userID := uuid.New()
		mockSvc := &mockAgentService{
			createFn: func(ctx context.Context, input dto.CreateAgentRequest) (*model.Agent, error) {
				return &model.Agent{ID: uuid.New(), Name: input.Name, CreatorID: input.CreatorID}, nil
			},
		}

		r, signForUser := setupCatalogAuthRouter(t, mockSvc)
		req, _ := http.NewRequest(http.MethodPost, "/api/v1/agents", strings.NewReader(validBody))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+signForUser(userID))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusCreated, w.Code)

		var res dto.SingleAgentResponse
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "odin-crawler", res.Data.Name)
		assert.Equal(t, userID, res.Data.CreatorID)
	})
}

func TestAgentHandler_GetAll_FiltersAndPagination(t *testing.T) {
	t.Run("400 - creator_id invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id=not-a-uuid", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("200 - agents du créateur avec pagination et JWT optionnel", func(t *testing.T) {
		creatorID := uuid.New()
		mockSvc := &mockAgentService{
			listAgentsFn: func(_ context.Context, params service.ListAgentsParams) ([]model.Agent, error) {
				require.NotNil(t, params.CreatorID)
				assert.Equal(t, creatorID, *params.CreatorID)
				require.NotNil(t, params.RequesterID)
				assert.Equal(t, creatorID, *params.RequesterID)
				assert.Equal(t, 10, params.Limit)
				assert.Equal(t, 5, params.Offset)
				return []model.Agent{{ID: uuid.New(), Name: "my-draft-agent", CreatorID: creatorID}}, nil
			},
		}

		r, signForUser := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id="+creatorID.String()+"&limit=10&offset=5", nil)
		req.Header.Set("Authorization", "Bearer "+signForUser(creatorID))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.AgentListResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		require.Len(t, res.Data, 1)
		assert.Equal(t, "my-draft-agent", res.Data[0].Name)
	})

	t.Run("200 - liste vide [] quand aucun agent", func(t *testing.T) {
		mockSvc := &mockAgentService{
			listAgentsFn: func(_ context.Context, params service.ListAgentsParams) ([]model.Agent, error) {
				assert.Nil(t, params.CreatorID)
				assert.Nil(t, params.RequesterID)
				return []model.Agent{}, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"data":[]}`, w.Body.String())
	})

	t.Run("500 - erreur du service", func(t *testing.T) {
		mockSvc := &mockAgentService{
			listAgentsFn: func(_ context.Context, _ service.ListAgentsParams) ([]model.Agent, error) {
				return nil, errors.New("db down")
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestAgentHandler_GetLeaderboard(t *testing.T) {
	t.Run("400 - sort invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/leaderboard?sort=stars", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("400 - limit invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/leaderboard?limit=0", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("200 - classement par défaut (downloads) et non-collision avec :agentId", func(t *testing.T) {
		mockSvc := &mockAgentService{
			getLeaderboardFn: func(_ context.Context, params service.LeaderboardParams) ([]model.Agent, error) {
				assert.Equal(t, repository.LeaderboardSortDownloads, params.Sort)
				assert.Empty(t, params.Category)
				assert.Equal(t, 0, params.Limit)
				return []model.Agent{{ID: uuid.New(), Name: "top-agent", DownloadsCount: 999}}, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/leaderboard", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.AgentListResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		require.Len(t, res.Data, 1)
		assert.Equal(t, "top-agent", res.Data[0].Name)
		assert.Equal(t, 999, res.Data[0].DownloadsCount)
	})

	t.Run("200 - paramètres sort=trending, category et limit transmis", func(t *testing.T) {
		mockSvc := &mockAgentService{
			getLeaderboardFn: func(_ context.Context, params service.LeaderboardParams) ([]model.Agent, error) {
				assert.Equal(t, repository.LeaderboardSortTrending, params.Sort)
				assert.Equal(t, "devtools", params.Category)
				assert.Equal(t, 15, params.Limit)
				return []model.Agent{{ID: uuid.New(), Name: "trending-agent"}}, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/leaderboard?sort=trending&category=devtools&limit=15", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("500 - erreur du service", func(t *testing.T) {
		mockSvc := &mockAgentService{
			getLeaderboardFn: func(_ context.Context, _ service.LeaderboardParams) ([]model.Agent, error) {
				return nil, errors.New("db down")
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/leaderboard?sort=rating", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})
}

func TestAgentHandler_CheckName(t *testing.T) {
	t.Run("401 - sans jeton JWT", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/check-name?name=odin-crawler", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("400 - paramètre name manquant", func(t *testing.T) {
		r, signForUser := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/check-name", nil)
		req.Header.Set("Authorization", "Bearer "+signForUser(uuid.New()))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("400 - format de nom invalide", func(t *testing.T) {
		mockSvc := &mockAgentService{
			checkNameFn: func(_ context.Context, name string) (*dto.CheckAgentNameResponse, error) {
				assert.Equal(t, "ab", name)
				return nil, service.ErrInvalidAgentName
			},
		}

		r, signForUser := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/check-name?name=ab", nil)
		req.Header.Set("Authorization", "Bearer "+signForUser(uuid.New()))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("200 - disponibilité renvoyée et non-collision avec :agentId", func(t *testing.T) {
		mockSvc := &mockAgentService{
			checkNameFn: func(_ context.Context, name string) (*dto.CheckAgentNameResponse, error) {
				assert.Equal(t, "Odin-Crawler", name)
				return &dto.CheckAgentNameResponse{
					Name:      "odin-crawler",
					Available: false,
				}, nil
			},
		}

		r, signForUser := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/check-name?name=Odin-Crawler", nil)
		req.Header.Set("Authorization", "Bearer "+signForUser(uuid.New()))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.CheckAgentNameResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, "odin-crawler", res.Name)
		assert.False(t, res.Available)
	})
}

func TestAgentHandler_GetByID(t *testing.T) {
	t.Run("400 - UUID invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/not-a-uuid", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("404 - agent inexistant", func(t *testing.T) {
		agentID := uuid.New()
		mockSvc := &mockAgentService{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				assert.Equal(t, agentID, id)
				return nil, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agentID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("200 - détail complet de l'agent avec métadonnées", func(t *testing.T) {
		agentID := uuid.New()
		runtimeVer := "1.22"
		avgRating := 4.8
		mockSvc := &mockAgentService{
			getByIDFn: func(_ context.Context, id uuid.UUID) (*model.Agent, error) {
				assert.Equal(t, agentID, id)
				return &model.Agent{
					ID:                agentID,
					Name:              "odin-reviewer",
					Runtime:           "go",
					RuntimeVersion:    &runtimeVer,
					IsOfficialPick:    true,
					Secure:            true,
					PublicationStatus: "published",
					DownloadsCount:    120,
					AverageRating:     &avgRating,
					RatingsCount:      9,
					Tags:              []string{"ci", "review"},
				}, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agentID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.SingleAgentResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, agentID, res.Data.ID)
		require.NotNil(t, res.Data.RuntimeVersion)
		assert.Equal(t, "1.22", *res.Data.RuntimeVersion)
		assert.True(t, res.Data.Secure)
		assert.Equal(t, "published", res.Data.PublicationStatus)
		assert.True(t, res.Data.IsOfficialPick)
		assert.Equal(t, 120, res.Data.DownloadsCount)
		require.NotNil(t, res.Data.AverageRating)
		assert.Equal(t, 4.8, *res.Data.AverageRating)
		assert.Equal(t, 9, res.Data.RatingsCount)
		assert.Equal(t, []string{"ci", "review"}, res.Data.Tags)
	})
}

func TestAgentHandler_GetSecurity(t *testing.T) {
	t.Run("400 - UUID invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/not-a-uuid/security", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("404 - agent inexistant", func(t *testing.T) {
		agentID := uuid.New()
		mockSvc := &mockAgentService{
			getSecurityFn: func(_ context.Context, id uuid.UUID) (*dto.AgentSecuritySummary, error) {
				assert.Equal(t, agentID, id)
				return nil, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agentID.String()+"/security", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusNotFound, w.Code)
	})

	t.Run("200 - résumé de sécurité public sans authentification", func(t *testing.T) {
		agentID := uuid.New()
		versionID := uuid.New()
		runID := uuid.New()
		version := "1.4.0"
		reviewStatus := model.ReviewStatusPublished
		status := "passed"
		riskLevel := "low"

		mockSvc := &mockAgentService{
			getSecurityFn: func(_ context.Context, id uuid.UUID) (*dto.AgentSecuritySummary, error) {
				assert.Equal(t, agentID, id)
				return &dto.AgentSecuritySummary{
					AgentID:       agentID,
					Secure:        true,
					VersionID:     &versionID,
					Version:       &version,
					ReviewStatus:  &reviewStatus,
					SecurityRunID: &runID,
					Status:        &status,
					RiskLevel:     &riskLevel,
				}, nil
			},
		}

		r, _ := setupCatalogAuthRouter(t, mockSvc)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agentID.String()+"/security", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.AgentSecurityResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, agentID, res.Data.AgentID)
		assert.True(t, res.Data.Secure)
		require.NotNil(t, res.Data.VersionID)
		assert.Equal(t, versionID, *res.Data.VersionID)
		require.NotNil(t, res.Data.ReviewStatus)
		assert.Equal(t, model.ReviewStatusPublished, *res.Data.ReviewStatus)
		require.NotNil(t, res.Data.SecurityRunID)
		assert.Equal(t, runID, *res.Data.SecurityRunID)
		require.NotNil(t, res.Data.Status)
		assert.Equal(t, "passed", *res.Data.Status)
		require.NotNil(t, res.Data.RiskLevel)
		assert.Equal(t, "low", *res.Data.RiskLevel)
	})
}
