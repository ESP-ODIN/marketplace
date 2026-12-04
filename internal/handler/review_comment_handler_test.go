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

type createCommentReviewRepository struct {
	repository.ReviewRepository
	get func(context.Context, uuid.UUID, uuid.UUID) (*model.AgentReview, error)
}

func (r *createCommentReviewRepository) GetByID(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error) {
	return r.get(ctx, agentID, reviewID)
}

type createCommentRepository struct {
	repository.ReviewCommentRepository
	create func(context.Context, *model.ReviewComment) (*model.ReviewComment, error)
}

func (r *createCommentRepository) Create(ctx context.Context, comment *model.ReviewComment) (*model.ReviewComment, error) {
	return r.create(ctx, comment)
}

// Utilise le routeur de production, le vrai middleware authkit et le service,
// avec uniquement les accès aux repositories simulés.
func TestReviewComment_Create(t *testing.T) {
	gin.SetMode(gin.TestMode)
	authenticator, sign := newTestAuth(t)
	agentID, reviewID, authorID := uuid.New(), uuid.New(), uuid.New()
	otherAgentID, unknownAgentID, unknownReviewID := uuid.New(), uuid.New(), uuid.New()
	token := sign(authorID)
	createdID := uuid.New()
	createdAt := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	bodyFor := func(content string) string {
		body, err := json.Marshal(map[string]string{"content": content})
		require.NoError(t, err)
		return string(body)
	}
	for _, tc := range []struct {
		name, body, agent, review, wantContent     string
		status                                     int
		unauthenticated, invalidToken, nilIdentity bool
		reviewErr, createErr                       error
	}{
		{name: "creation", body: bodyFor("Merci !"), wantContent: "Merci !", status: 201},
		{name: "espaces retires", body: bodyFor("  Merci !\n"), wantContent: "Merci !", status: 201},
		{name: "un caractere", body: bodyFor("a"), wantContent: "a", status: 201},
		{name: "2000 caracteres Unicode", body: bodyFor(strings.Repeat("é", 2000)), wantContent: strings.Repeat("é", 2000), status: 201},
		{name: "auteur et valeurs generees non imposables", body: `{"content":"Merci !","author_id":"` + uuid.NewString() + `","review_id":"` + uuid.NewString() + `","id":"` + uuid.NewString() + `","created_at":"2000-01-01T00:00:00Z","updated_at":"2000-01-01T00:00:00Z"}`, wantContent: "Merci !", status: 201},
		{name: "sans JWT", body: bodyFor("Merci"), unauthenticated: true, status: 401},
		{name: "JWT invalide", body: bodyFor("Merci"), invalidToken: true, status: 401},
		{name: "identite nulle", body: bodyFor("Merci"), nilIdentity: true, status: 401},
		{name: "UUID agent invalide", body: bodyFor("Merci"), agent: "invalid", status: 400},
		{name: "UUID review invalide", body: bodyFor("Merci"), review: "invalid", status: 400},
		{name: "UUID agent nul", body: bodyFor("Merci"), agent: uuid.Nil.String(), status: 400},
		{name: "UUID review nul", body: bodyFor("Merci"), review: uuid.Nil.String(), status: 400},
		{name: "agent inconnu", body: bodyFor("Merci"), agent: unknownAgentID.String(), status: 404},
		{name: "review inconnue", body: bodyFor("Merci"), review: unknownReviewID.String(), status: 404},
		{name: "review autre agent existant", body: bodyFor("Merci"), agent: otherAgentID.String(), status: 404},
		{name: "body absent", body: "", status: 400},
		{name: "JSON invalide", body: `{"content":`, status: 400},
		{name: "content absent", body: `{}`, status: 400},
		{name: "content nul", body: `{"content":null}`, status: 400},
		{name: "content mauvais type", body: `{"content":123}`, status: 400},
		{name: "content vide", body: bodyFor(""), status: 400},
		{name: "espaces uniquement", body: bodyFor(" \t\n\u2003"), status: 400},
		{name: "2001 caracteres", body: bodyFor(strings.Repeat("a", 2001)), status: 400},
		{name: "2001 caracteres Unicode", body: bodyFor(strings.Repeat("é", 2001)), status: 400},
		{name: "caractere NUL", body: bodyFor("a\x00b"), status: 400},
		{name: "erreur lecture review", body: bodyFor("Merci"), reviewErr: errors.New("private database details"), status: 500},
		{name: "erreur insertion", body: bodyFor("Merci"), createErr: errors.New("private database details"), status: 500},
		{name: "review supprimee avant insertion", body: bodyFor("Merci"), createErr: repository.ErrReviewCommentReviewNotFound, status: 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agent, review := tc.agent, tc.review
			if agent == "" {
				agent = agentID.String()
			}
			if review == "" {
				review = reviewID.String()
			}
			reviewCalls, createCalls := 0, 0
			reviews := &createCommentReviewRepository{get: func(_ context.Context, a, r uuid.UUID) (*model.AgentReview, error) {
				reviewCalls++
				assert.Equal(t, agent, a.String())
				assert.Equal(t, review, r.String())
				if tc.reviewErr != nil {
					return nil, tc.reviewErr
				}
				// Simule le filtrage SQL GetByID sur agent_id ET id.
				if a != agentID || r != reviewID {
					return nil, nil
				}
				return &model.AgentReview{ID: reviewID, AgentID: agentID, UserID: uuid.New()}, nil
			}}
			var want model.ReviewComment
			repo := &createCommentRepository{create: func(_ context.Context, comment *model.ReviewComment) (*model.ReviewComment, error) {
				createCalls++
				assert.Equal(t, reviewID, comment.ReviewID)
				assert.Equal(t, authorID, comment.AuthorID)
				assert.Equal(t, uuid.Nil, comment.ID)
				assert.True(t, comment.CreatedAt.IsZero())
				assert.True(t, comment.UpdatedAt.IsZero())
				if tc.createErr != nil {
					return nil, tc.createErr
				}
				assert.Equal(t, tc.wantContent, comment.Content)
				want = *comment
				want.ID, want.CreatedAt, want.UpdatedAt = createdID, createdAt, createdAt
				return &want, nil
			}}
			engine := router.Setup(router.Config{
				Authenticator:        authenticator,
				ReviewCommentHandler: handler.NewReviewCommentHandler(service.NewReviewCommentService(repo, reviews)),
			})
			requestToken := token
			if tc.unauthenticated {
				requestToken = ""
			}
			if tc.invalidToken {
				requestToken = "invalid"
			}
			if tc.nilIdentity {
				requestToken = sign(uuid.Nil)
			}
			w := doJSON(engine, http.MethodPost, "/api/v1/agents/"+agent+"/reviews/"+review+"/comments", tc.body, requestToken)
			require.Equal(t, tc.status, w.Code, w.Body.String())
			if tc.status == 400 || tc.status == 401 {
				assert.Zero(t, reviewCalls)
			} else {
				assert.Equal(t, 1, reviewCalls)
			}
			if tc.status == 201 || tc.createErr != nil {
				assert.Equal(t, 1, createCalls)
			} else {
				assert.Zero(t, createCalls)
			}
			if tc.status == 201 {
				var res dto.SingleReviewCommentResponse
				require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
				assert.Equal(t, want, res.Data)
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
