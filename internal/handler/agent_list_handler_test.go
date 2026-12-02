package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/service"
)

func TestAgentHandler_GetAll_FiltersAndPagination(t *testing.T) {
	creatorID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")

	t.Run("400 - creator_id invalide", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{
			listAgentsFn: func(context.Context, service.ListAgentsParams) ([]model.Agent, error) {
				t.Fatal("le service ne doit pas être appelé")
				return nil, nil
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id=pas-un-uuid", nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		var body dto.ErrorResponse
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "le paramètre creator_id n'est pas un UUID valide", body.Error)
	})

	t.Run("200 - agents du créateur avec pagination et JWT optionnel", func(t *testing.T) {
		agentID := uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")
		r, signForUser := setupCatalogAuthRouter(t, &mockAgentService{
			listAgentsFn: func(_ context.Context, params service.ListAgentsParams) ([]model.Agent, error) {
				require.NotNil(t, params.CreatorID)
				assert.Equal(t, creatorID, *params.CreatorID)
				require.NotNil(t, params.RequesterID)
				assert.Equal(t, creatorID, *params.RequesterID)
				assert.Equal(t, 10, params.Limit)
				assert.Equal(t, 5, params.Offset)

				return []model.Agent{{
					ID:        agentID,
					Name:      "odin-crawler",
					CreatorID: creatorID,
					Category:  "search",
					AgentType: "tool",
					Runtime:   "python",
					CreatedAt: time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC),
					UpdatedAt: time.Date(2026, 10, 22, 0, 0, 0, 0, time.UTC),
				}}, nil
			},
		})

		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id="+creatorID.String()+"&limit=10&offset=5", nil)
		req.Header.Set("Authorization", "Bearer "+signForUser(creatorID))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var body struct {
			Data []dto.AgentResponse `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Len(t, body.Data, 1)
		assert.Equal(t, "odin-crawler", body.Data[0].Name)
		assert.Equal(t, agentID, body.Data[0].ID)
	})

	t.Run("200 - liste vide [] quand aucun agent", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{
			listAgentsFn: func(_ context.Context, params service.ListAgentsParams) ([]model.Agent, error) {
				require.NotNil(t, params.CreatorID)
				assert.Equal(t, creatorID, *params.CreatorID)
				assert.Nil(t, params.RequesterID)
				return []model.Agent{}, nil
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id="+creatorID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		assert.JSONEq(t, `{"data":[]}`, w.Body.String())
	})

	t.Run("500 - erreur du service", func(t *testing.T) {
		r, _ := setupCatalogAuthRouter(t, &mockAgentService{
			listAgentsFn: func(context.Context, service.ListAgentsParams) ([]model.Agent, error) {
				return nil, errors.New("db down")
			},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v1/agents?creator_id="+creatorID.String(), nil)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, http.StatusInternalServerError, w.Code)
		var body dto.ErrorResponse
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "erreur interne lors de la récupération des agents", body.Error)
	})
}
