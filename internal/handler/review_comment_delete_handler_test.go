package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/handler"
	"marketplace/internal/repository"
	"marketplace/internal/router"
	"marketplace/internal/service"
)

type deleteCommentRepository struct {
	repository.ReviewCommentRepository
	deleteFn func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID) error
}

func (r *deleteCommentRepository) Delete(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID) error {
	return r.deleteFn(ctx, agentID, reviewID, commentID, authorID)
}

func TestReviewComment_Delete(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sign := newTestAuth(t)
	agentID, reviewID, commentID, authorID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	otherAgentID, otherReviewID := uuid.New(), uuid.New()
	token, otherToken := sign(authorID), sign(uuid.New())
	for _, tc := range []struct {
		name, agent, review, comment          string
		status                                int
		noJWT, badJWT, nilIdentity, otherUser bool
		repoErr                               error
	}{
		{name: "auteur", status: 204},
		{name: "autre auteur", otherUser: true, status: 403},
		{name: "sans JWT", noJWT: true, status: 401},
		{name: "JWT invalide", badJWT: true, status: 401},
		{name: "identite nulle", nilIdentity: true, status: 401},
		{name: "agent invalide", agent: "invalid", status: 400},
		{name: "review invalide", review: "invalid", status: 400},
		{name: "commentaire invalide", comment: "invalid", status: 400},
		{name: "agent nul", agent: uuid.Nil.String(), status: 400},
		{name: "review nulle", review: uuid.Nil.String(), status: 400},
		{name: "commentaire nul", comment: uuid.Nil.String(), status: 400},
		{name: "agent inconnu", agent: uuid.NewString(), status: 404},
		{name: "review inconnue", review: uuid.NewString(), status: 404},
		{name: "commentaire inconnu", comment: uuid.NewString(), status: 404},
		{name: "review autre agent", agent: otherAgentID.String(), status: 404},
		{name: "commentaire autre review", review: otherReviewID.String(), status: 404},
		{name: "chemin avant auteur", review: otherReviewID.String(), otherUser: true, status: 404},
		{name: "erreur repository", repoErr: errors.New("private database details"), status: 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent, review, comment := tc.agent, tc.review, tc.comment
			if agent == "" {
				agent = agentID.String()
			}
			if review == "" {
				review = reviewID.String()
			}
			if comment == "" {
				comment = commentID.String()
			}
			calls, deleted := 0, false
			repo := &deleteCommentRepository{deleteFn: func(_ context.Context, a, r, c, u uuid.UUID) error {
				calls++
				assert.Equal(t, agent, a.String())
				assert.Equal(t, review, r.String())
				assert.Equal(t, comment, c.String())
				if a != agentID || r != reviewID || c != commentID || deleted {
					return repository.ErrReviewCommentNotFound
				}
				if u != authorID {
					return repository.ErrReviewCommentForbidden
				}
				if tc.repoErr != nil {
					return tc.repoErr
				}
				deleted = true
				return nil
			}}
			engine := router.Setup(router.Config{Authenticator: authenticator, ReviewCommentHandler: handler.NewReviewCommentHandler(service.NewReviewCommentService(repo, nil))})
			requestToken := token
			if tc.noJWT {
				requestToken = ""
			}
			if tc.badJWT {
				requestToken = "invalid"
			}
			if tc.nilIdentity {
				requestToken = sign(uuid.Nil)
			}
			if tc.otherUser {
				requestToken = otherToken
			}
			path := "/api/v1/agents/" + agent + "/reviews/" + review + "/comments/" + comment
			w := doJSON(engine, http.MethodDelete, path, "", requestToken)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 400 || tc.status == 401 {
				assert.Zero(t, calls)
			} else {
				assert.Equal(t, 1, calls)
			}
			if tc.status == 204 {
				assert.Empty(t, w.Body.String())
				assert.True(t, deleted)
				second := doJSON(engine, http.MethodDelete, path, "", requestToken)
				assert.Equal(t, http.StatusNotFound, second.Code)
				assert.Equal(t, 2, calls)
			} else {
				assert.False(t, deleted)
				if tc.status != 401 {
					var res dto.ErrorResponse
					require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
					assert.NotEmpty(t, res.Error)
					assert.NotContains(t, w.Body.String(), "private database details")
				}
			}
		})
	}
}
