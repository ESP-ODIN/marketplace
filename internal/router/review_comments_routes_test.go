package router_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"marketplace/internal/dto"
	"marketplace/internal/handler"
	"marketplace/internal/model"
	"marketplace/internal/repository"
	"marketplace/internal/router"
	"marketplace/internal/service"
)

type commentReviewRepository struct {
	repository.ReviewRepository
	get func(context.Context, uuid.UUID, uuid.UUID) (*model.AgentReview, error)
}

func (r *commentReviewRepository) GetByID(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error) {
	return r.get(ctx, agentID, reviewID)
}

type commentRepository struct {
	repository.ReviewCommentRepository
	list func(context.Context, uuid.UUID, int, int) ([]model.ReviewComment, error)
}

func (r *commentRepository) ListByReview(ctx context.Context, reviewID uuid.UUID, limit, offset int) ([]model.ReviewComment, error) {
	return r.list(ctx, reviewID, limit, offset)
}

// Teste le routeur de production, le handler et le service, sans JWT ni base externe.
func TestReviewComments_PublicList(t *testing.T) {
	gin.SetMode(gin.TestMode)
	agentID, reviewID := uuid.New(), uuid.New()
	created := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	comments := []model.ReviewComment{
		{ID: uuid.New(), ReviewID: reviewID, AuthorID: uuid.New(), Content: "Premier", CreatedAt: created, UpdatedAt: created},
		{ID: uuid.New(), ReviewID: reviewID, AuthorID: uuid.New(), Content: "Second", CreatedAt: created.Add(time.Hour), UpdatedAt: created.Add(time.Hour)},
	}
	for _, tc := range []struct {
		name, agent, review, query       string
		status, limit, offset            int
		empty, reviewError, commentError bool
	}{
		{name: "commentaires sans JWT", status: 200, limit: 20},
		{name: "review sans commentaire", status: 200, limit: 20, empty: true},
		{name: "pagination", query: "?limit=1&offset=1", status: 200, limit: 1, offset: 1},
		{name: "limite maximale", query: "?limit=100&offset=0", status: 200, limit: 100},
		{name: "page hors résultats", query: "?offset=20", status: 200, limit: 20, offset: 20},
		{name: "agent inexistant", agent: uuid.NewString(), status: 404},
		{name: "review inexistante", review: uuid.NewString(), status: 404},
		{name: "review autre agent", agent: uuid.NewString(), status: 404},
		{name: "UUID agent invalide", agent: "invalid", status: 400},
		{name: "UUID review invalide", review: "invalid", status: 400},
		{name: "UUID agent nul", agent: uuid.Nil.String(), status: 400},
		{name: "UUID review nul", review: uuid.Nil.String(), status: 400},
		{name: "limit zéro", query: "?limit=0", status: 400},
		{name: "limit négatif", query: "?limit=-1", status: 400},
		{name: "limit excessif", query: "?limit=101", status: 400},
		{name: "limit texte", query: "?limit=abc", status: 400},
		{name: "limit vide", query: "?limit=", status: 400},
		{name: "limit décimal", query: "?limit=1.5", status: 400},
		{name: "limit overflow", query: "?limit=9999999999999999999999", status: 400},
		{name: "offset négatif", query: "?offset=-1", status: 400},
		{name: "offset texte", query: "?offset=abc", status: 400},
		{name: "offset vide", query: "?offset=", status: 400},
		{name: "offset décimal", query: "?offset=1.5", status: 400},
		{name: "offset overflow", query: "?offset=9999999999999999999999", status: 400},
		{name: "erreur repository review", status: 500, reviewError: true},
		{name: "erreur repository commentaires", status: 500, commentError: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent, review := tc.agent, tc.review
			if agent == "" {
				agent = agentID.String()
			}
			if review == "" {
				review = reviewID.String()
			}
			reviewCalls, commentCalls := 0, 0
			reviews := &commentReviewRepository{get: func(_ context.Context, a, r uuid.UUID) (*model.AgentReview, error) {
				reviewCalls++
				assert.Equal(t, agent, a.String())
				assert.Equal(t, review, r.String())
				if tc.reviewError {
					return nil, errors.New("private database details")
				}
				if a != agentID || r != reviewID {
					return nil, nil
				}
				return &model.AgentReview{ID: reviewID, AgentID: agentID}, nil
			}}
			var want []model.ReviewComment
			repo := &commentRepository{list: func(_ context.Context, r uuid.UUID, limit, offset int) ([]model.ReviewComment, error) {
				commentCalls++
				assert.Equal(t, reviewID, r)
				if tc.commentError {
					return nil, errors.New("private database details")
				}
				assert.Equal(t, tc.limit, limit)
				assert.Equal(t, tc.offset, offset)
				if tc.empty || offset >= len(comments) {
					return nil, nil
				}
				end := min(offset+limit, len(comments))
				want = comments[offset:end]
				return want, nil
			}}
			engine := router.Setup(router.Config{ReviewCommentHandler: handler.NewReviewCommentHandler(service.NewReviewCommentService(repo, reviews))})
			w := httptest.NewRecorder()
			engine.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+agent+"/reviews/"+review+"/comments"+tc.query, nil))
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 400 {
				assert.Zero(t, reviewCalls)
			} else {
				assert.Equal(t, 1, reviewCalls)
			}
			if tc.status == 400 || tc.status == 404 || tc.reviewError {
				assert.Zero(t, commentCalls)
			} else {
				assert.Equal(t, 1, commentCalls)
			}
			if tc.status == 200 {
				var res dto.ReviewCommentListResponse
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.Equal(t, len(want), res.Count)
				if len(want) == 0 {
					assert.JSONEq(t, `{"count":0,"data":[]}`, w.Body.String())
				} else {
					assert.Equal(t, want, res.Data)
				}
			} else {
				var res dto.ErrorResponse
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.NotEmpty(t, res.Error)
				assert.NotContains(t, w.Body.String(), "private database details")
			}
		})
	}
}
