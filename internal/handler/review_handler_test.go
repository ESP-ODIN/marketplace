package handler_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/handler"
	"marketplace/internal/middleware"
	"marketplace/internal/model"
	"marketplace/internal/service"
)

type mockReviewService struct {
	listFn   func(ctx context.Context, agentID uuid.UUID) (*dto.ReviewListResponse, error)
	createFn func(ctx context.Context, agentID, userID uuid.UUID, req dto.CreateReviewRequest) (*model.AgentReview, error)
	updateFn func(ctx context.Context, agentID, reviewID, userID uuid.UUID, req dto.UpdateReviewRequest) (*model.AgentReview, error)
	deleteFn func(ctx context.Context, agentID, reviewID, userID uuid.UUID) error
}

func (m *mockReviewService) List(ctx context.Context, agentID uuid.UUID) (*dto.ReviewListResponse, error) {
	return m.listFn(ctx, agentID)
}
func (m *mockReviewService) Create(ctx context.Context, agentID, userID uuid.UUID, req dto.CreateReviewRequest) (*model.AgentReview, error) {
	return m.createFn(ctx, agentID, userID, req)
}
func (m *mockReviewService) Update(ctx context.Context, agentID, reviewID, userID uuid.UUID, req dto.UpdateReviewRequest) (*model.AgentReview, error) {
	return m.updateFn(ctx, agentID, reviewID, userID, req)
}
func (m *mockReviewService) Delete(ctx context.Context, agentID, reviewID, userID uuid.UUID) error {
	return m.deleteFn(ctx, agentID, reviewID, userID)
}

// newTestAuth renvoie un vrai authkit.Authenticator branché sur un JWKS de test, et une
// fonction qui signe un JWT valide pour un utilisateur.
func newTestAuth(t *testing.T) (*authkit.Authenticator, func(userID uuid.UUID) string) {
	t.Helper()

	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	kid := "review-test-kid"
	jwks := map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
			"n": base64.RawURLEncoding.EncodeToString(privKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.PublicKey.E)).Bytes()),
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwks)
	}))
	t.Cleanup(srv.Close)

	issuer, audience := "https://auth.odin.test", "odin-api"
	authenticator, err := authkit.New(authkit.Config{
		JWKSURL: srv.URL, Issuer: issuer, Audience: audience, HTTPClient: srv.Client(),
	})
	require.NoError(t, err)

	sign := func(userID uuid.UUID) string {
		tok := jwt.NewWithClaims(jwt.SigningMethodRS256, authkit.Claims{
			ID:    userID,
			Email: "dev@odin.test",
			RegisteredClaims: jwt.RegisteredClaims{
				Issuer:    issuer,
				Audience:  jwt.ClaimStrings{audience},
				IssuedAt:  jwt.NewNumericDate(time.Now()),
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			},
		})
		tok.Header["kid"] = kid
		signed, err := tok.SignedString(privKey)
		require.NoError(t, err)
		return signed
	}

	return authenticator, sign
}

// setupReviewRouter monte les routes reviews comme router/review_routes.go.
func setupReviewRouter(t *testing.T, svc service.ReviewService) (*gin.Engine, func(userID uuid.UUID) string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	authenticator, sign := newTestAuth(t)

	r := gin.New()
	h := handler.NewReviewHandler(svc)
	reviews := r.Group("/api/v1/agents/:agentId/reviews")
	reviews.GET("", h.List)
	authed := reviews.Group("", middleware.RequireAuth(authenticator))
	authed.POST("", h.Create)
	authed.PATCH("/:reviewId", h.Update)
	authed.DELETE("/:reviewId", h.Delete)

	return r, sign
}

func doJSON(r *gin.Engine, method, path, body, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestReviewHandler_List(t *testing.T) {
	agentID := uuid.New()

	t.Run("200 - public, sans jeton", func(t *testing.T) {
		avg := 4.5
		r, _ := setupReviewRouter(t, &mockReviewService{
			listFn: func(_ context.Context, id uuid.UUID) (*dto.ReviewListResponse, error) {
				assert.Equal(t, agentID, id)
				return &dto.ReviewListResponse{Count: 2, AverageStars: &avg, Data: []model.AgentReview{{Stars: 5}, {Stars: 4}}}, nil
			},
		})

		w := doJSON(r, http.MethodGet, "/api/v1/agents/"+agentID.String()+"/reviews", "", "")

		assert.Equal(t, http.StatusOK, w.Code)
		var res dto.ReviewListResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, 2, res.Count)
		assert.Equal(t, 4.5, *res.AverageStars)
	})

	t.Run("400 - UUID invalide", func(t *testing.T) {
		r, _ := setupReviewRouter(t, &mockReviewService{})
		w := doJSON(r, http.MethodGet, "/api/v1/agents/pas-un-uuid/reviews", "", "")
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("404 - agent inconnu", func(t *testing.T) {
		r, _ := setupReviewRouter(t, &mockReviewService{
			listFn: func(context.Context, uuid.UUID) (*dto.ReviewListResponse, error) {
				return nil, service.ErrAgentNotFound
			},
		})
		w := doJSON(r, http.MethodGet, "/api/v1/agents/"+agentID.String()+"/reviews", "", "")
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}

func TestReviewHandler_Create(t *testing.T) {
	agentID, userID := uuid.New(), uuid.New()
	path := "/api/v1/agents/" + agentID.String() + "/reviews"

	t.Run("401 - sans jeton", func(t *testing.T) {
		r, _ := setupReviewRouter(t, &mockReviewService{})
		w := doJSON(r, http.MethodPost, path, `{"stars":4}`, "")
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("201 - user_id pris dans le JWT", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			createFn: func(_ context.Context, aID, uID uuid.UUID, req dto.CreateReviewRequest) (*model.AgentReview, error) {
				assert.Equal(t, agentID, aID)
				assert.Equal(t, userID, uID)
				assert.Equal(t, int16(4), req.Stars)
				return &model.AgentReview{ID: uuid.New(), AgentID: aID, UserID: uID, Stars: req.Stars}, nil
			},
		})

		w := doJSON(r, http.MethodPost, path, `{"stars":4,"comment":"top","user_id":"`+uuid.NewString()+`"}`, sign(userID))

		assert.Equal(t, http.StatusCreated, w.Code)
		var res dto.SingleReviewResponse
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &res))
		assert.Equal(t, userID, res.Data.UserID)
	})

	for name, body := range map[string]string{
		"400 - stars manquant": `{"comment":"top"}`,
		"400 - stars à 0":      `{"stars":0}`,
		"400 - stars à 6":      `{"stars":6}`,
	} {
		t.Run(name, func(t *testing.T) {
			r, sign := setupReviewRouter(t, &mockReviewService{})
			w := doJSON(r, http.MethodPost, path, body, sign(userID))
			assert.Equal(t, http.StatusBadRequest, w.Code)
		})
	}

	t.Run("409 - review déjà publiée", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			createFn: func(context.Context, uuid.UUID, uuid.UUID, dto.CreateReviewRequest) (*model.AgentReview, error) {
				return nil, service.ErrReviewAlreadyExists
			},
		})
		w := doJSON(r, http.MethodPost, path, `{"stars":4}`, sign(userID))
		assert.Equal(t, http.StatusConflict, w.Code)
	})
}

func TestReviewHandler_UpdateDelete(t *testing.T) {
	agentID, reviewID, userID := uuid.New(), uuid.New(), uuid.New()
	path := "/api/v1/agents/" + agentID.String() + "/reviews/" + reviewID.String()

	t.Run("401 - PATCH sans jeton", func(t *testing.T) {
		r, _ := setupReviewRouter(t, &mockReviewService{})
		w := doJSON(r, http.MethodPatch, path, `{"stars":5}`, "")
		assert.Equal(t, http.StatusUnauthorized, w.Code)
	})

	t.Run("200 - PATCH par l'auteur", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			updateFn: func(_ context.Context, aID, rID, uID uuid.UUID, req dto.UpdateReviewRequest) (*model.AgentReview, error) {
				assert.Equal(t, agentID, aID)
				assert.Equal(t, reviewID, rID)
				assert.Equal(t, userID, uID)
				require.NotNil(t, req.Stars)
				assert.Nil(t, req.Comment)
				return &model.AgentReview{ID: rID, Stars: *req.Stars}, nil
			},
		})
		w := doJSON(r, http.MethodPatch, path, `{"stars":5}`, sign(userID))
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("400 - PATCH sans champ", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			updateFn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, dto.UpdateReviewRequest) (*model.AgentReview, error) {
				return nil, service.ErrNothingToUpdate
			},
		})
		w := doJSON(r, http.MethodPatch, path, `{}`, sign(userID))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("403 - PATCH par un autre utilisateur", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			updateFn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, dto.UpdateReviewRequest) (*model.AgentReview, error) {
				return nil, service.ErrReviewForbidden
			},
		})
		w := doJSON(r, http.MethodPatch, path, `{"stars":1}`, sign(uuid.New()))
		assert.Equal(t, http.StatusForbidden, w.Code)
	})

	t.Run("400 - reviewId invalide", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{})
		w := doJSON(r, http.MethodDelete, "/api/v1/agents/"+agentID.String()+"/reviews/abc", "", sign(userID))
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("204 - DELETE par l'auteur", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			deleteFn: func(_ context.Context, aID, rID, uID uuid.UUID) error {
				assert.Equal(t, userID, uID)
				return nil
			},
		})
		w := doJSON(r, http.MethodDelete, path, "", sign(userID))
		assert.Equal(t, http.StatusNoContent, w.Code)
	})

	t.Run("404 - DELETE review inconnue", func(t *testing.T) {
		r, sign := setupReviewRouter(t, &mockReviewService{
			deleteFn: func(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) error { return service.ErrReviewNotFound },
		})
		w := doJSON(r, http.MethodDelete, path, "", sign(userID))
		assert.Equal(t, http.StatusNotFound, w.Code)
	})
}
