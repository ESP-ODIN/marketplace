package handler_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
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

type updateCommentRepository struct {
	repository.ReviewCommentRepository
	update func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string) (*model.ReviewComment, error)
}

func (r *updateCommentRepository) Update(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID, content string) (*model.ReviewComment, error) {
	return r.update(ctx, agentID, reviewID, commentID, authorID, content)
}

func TestReviewComment_Update(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sign := newTestAuth(t)
	agentID, reviewID, commentID, authorID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	otherAgentID, otherReviewID := uuid.New(), uuid.New()
	token, otherToken := sign(authorID), sign(uuid.New())
	createdAt := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	updatedAt := createdAt.Add(time.Hour)
	bodyFor := func(content string) string {
		body, err := json.Marshal(map[string]string{"content": content})
		require.NoError(t, err)
		return string(body)
	}
	for _, tc := range []struct {
		name, body, agent, review, comment, wantContent string
		status                                          int
		noJWT, badJWT, otherUser                        bool
		repoErr                                         error
	}{
		{name: "auteur", body: bodyFor("Modifie"), wantContent: "Modifie", status: 200},
		{name: "espaces retires", body: bodyFor(" \tModifie\n"), wantContent: "Modifie", status: 200},
		{name: "un caractere", body: bodyFor("a"), wantContent: "a", status: 200},
		{name: "2000 caracteres Unicode", body: bodyFor(strings.Repeat("é", 2000)), wantContent: strings.Repeat("é", 2000), status: 200},
		{name: "champs immuables ignores", body: `{"content":"Modifie","id":"` + uuid.NewString() + `","review_id":"` + uuid.NewString() + `","author_id":"` + uuid.NewString() + `","created_at":"2000-01-01T00:00:00Z","updated_at":"2000-01-01T00:00:00Z"}`, wantContent: "Modifie", status: 200},
		{name: "autre auteur", body: bodyFor("Modifie"), otherUser: true, status: 403},
		{name: "sans JWT", body: bodyFor("Modifie"), noJWT: true, status: 401},
		{name: "JWT invalide", body: bodyFor("Modifie"), badJWT: true, status: 401},
		{name: "agent invalide", body: bodyFor("Modifie"), agent: "invalid", status: 400},
		{name: "review invalide", body: bodyFor("Modifie"), review: "invalid", status: 400},
		{name: "commentaire invalide", body: bodyFor("Modifie"), comment: "invalid", status: 400},
		{name: "agent nul", body: bodyFor("Modifie"), agent: uuid.Nil.String(), status: 400},
		{name: "review nulle", body: bodyFor("Modifie"), review: uuid.Nil.String(), status: 400},
		{name: "commentaire nul", body: bodyFor("Modifie"), comment: uuid.Nil.String(), status: 400},
		{name: "agent inconnu", body: bodyFor("Modifie"), agent: uuid.NewString(), status: 404},
		{name: "review inconnue", body: bodyFor("Modifie"), review: uuid.NewString(), status: 404},
		{name: "commentaire inconnu", body: bodyFor("Modifie"), comment: uuid.NewString(), status: 404},
		{name: "review autre agent", body: bodyFor("Modifie"), agent: otherAgentID.String(), status: 404},
		{name: "commentaire autre review", body: bodyFor("Modifie"), review: otherReviewID.String(), status: 404},
		{name: "mauvais chemin avant auteur", body: bodyFor("Modifie"), review: otherReviewID.String(), otherUser: true, status: 404},
		{name: "body absent", body: "", status: 400},
		{name: "JSON invalide", body: `{"content":`, status: 400},
		{name: "content absent", body: `{}`, status: 400},
		{name: "content nul", body: `{"content":null}`, status: 400},
		{name: "content mauvais type", body: `{"content":123}`, status: 400},
		{name: "content vide", body: bodyFor(""), status: 400},
		{name: "espaces Unicode uniquement", body: bodyFor(" \t\n\u2003"), status: 400},
		{name: "2001 caracteres", body: bodyFor(strings.Repeat("a", 2001)), status: 400},
		{name: "2001 caracteres Unicode", body: bodyFor(strings.Repeat("é", 2001)), status: 400},
		{name: "NUL", body: bodyFor("a\x00b"), status: 400},
		{name: "erreur repository", body: bodyFor("Modifie"), repoErr: errors.New("private database details"), status: 500},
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
			calls := 0
			var want model.ReviewComment
			repo := &updateCommentRepository{update: func(_ context.Context, a, r, c, u uuid.UUID, content string) (*model.ReviewComment, error) {
				calls++
				assert.Equal(t, agent, a.String())
				assert.Equal(t, review, r.String())
				assert.Equal(t, comment, c.String())
				if a != agentID || r != reviewID || c != commentID {
					return nil, repository.ErrReviewCommentNotFound
				}
				if u != authorID {
					return nil, repository.ErrReviewCommentForbidden
				}
				if tc.repoErr != nil {
					return nil, tc.repoErr
				}
				assert.Equal(t, tc.wantContent, content)
				want = model.ReviewComment{ID: commentID, ReviewID: reviewID, AuthorID: authorID, Content: content, CreatedAt: createdAt, UpdatedAt: updatedAt}
				return &want, nil
			}}
			engine := router.Setup(router.Config{Authenticator: authenticator, ReviewCommentHandler: handler.NewReviewCommentHandler(service.NewReviewCommentService(repo, nil))})
			requestToken := token
			if tc.noJWT {
				requestToken = ""
			}
			if tc.badJWT {
				requestToken = "invalid"
			}
			if tc.otherUser {
				requestToken = otherToken
			}
			w := doJSON(engine, http.MethodPatch, "/api/v1/agents/"+agent+"/reviews/"+review+"/comments/"+comment, tc.body, requestToken)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 400 || tc.status == 401 {
				assert.Zero(t, calls)
			} else {
				assert.Equal(t, 1, calls)
			}
			if tc.status == 200 {
				var res dto.SingleReviewCommentResponse
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.Equal(t, want, res.Data)
				assert.True(t, res.Data.UpdatedAt.After(res.Data.CreatedAt))
				expected, err := json.Marshal(dto.SingleReviewCommentResponse{Data: want})
				require.NoError(t, err)
				assert.JSONEq(t, string(expected), w.Body.String())
			} else if tc.status != 401 {
				var res dto.ErrorResponse
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.NotEmpty(t, res.Error)
				assert.NotContains(t, w.Body.String(), "private database details")
			}
		})
	}
}
