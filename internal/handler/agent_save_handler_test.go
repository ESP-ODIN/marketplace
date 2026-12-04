package handler_test

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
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
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

type saveTestEnv struct {
	privateKey    *rsa.PrivateKey
	kid           string
	issuer        string
	audience      string
	authenticator *authkit.Authenticator
}

func newSaveTestEnv(t *testing.T) *saveTestEnv {
	t.Helper()
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	kid := "test-key-1"
	jwksPayload := map[string]any{
		"keys": []map[string]any{{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
			"n": base64.RawURLEncoding.EncodeToString(privKey.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(privKey.PublicKey.E)).Bytes()),
		}},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jwksPayload)
	}))
	t.Cleanup(srv.Close)

	issuer := "https://auth.odin.test"
	audience := "odin-api"
	auth, err := authkit.New(authkit.Config{
		JWKSURL: srv.URL, Issuer: issuer, Audience: audience, HTTPClient: srv.Client(),
	})
	require.NoError(t, err)

	return &saveTestEnv{privateKey: privKey, kid: kid, issuer: issuer, audience: audience, authenticator: auth}
}

func (e *saveTestEnv) token(t *testing.T, userID uuid.UUID) string {
	t.Helper()
	tok := jwt.NewWithClaims(jwt.SigningMethodRS256, authkit.Claims{
		ID:    userID,
		Email: "test@odin.test",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    e.issuer,
			Audience:  jwt.ClaimStrings{e.audience},
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	})
	tok.Header["kid"] = e.kid
	signed, err := tok.SignedString(e.privateKey)
	require.NoError(t, err)
	return signed
}

type mockSaveService struct {
	saveFn   func(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error)
	unsaveFn func(ctx context.Context, userID, agentID uuid.UUID) error
}

func (m *mockSaveService) GetAgentByID(context.Context, uuid.UUID) (*model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) GetAgentSecurity(context.Context, uuid.UUID) (*dto.AgentSecuritySummary, error) {
	return nil, nil
}
func (m *mockSaveService) ListAgents(context.Context, service.ListAgentsParams) ([]model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) GetLeaderboard(context.Context, service.LeaderboardParams) ([]model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) CheckAgentName(context.Context, string) (*dto.CheckAgentNameResponse, error) {
	return nil, nil
}
func (m *mockSaveService) CreateAgent(context.Context, dto.CreateAgentRequest) (*model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) SearchPackages(context.Context, string) ([]model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) GetPackageVersion(context.Context, string, string) (*model.Agent, *model.AgentVersion, error) {
	return nil, nil, nil
}
func (m *mockSaveService) GetSavedAgents(context.Context, uuid.UUID) ([]model.Agent, error) {
	return nil, nil
}
func (m *mockSaveService) SaveAgent(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error) {
	if m.saveFn != nil {
		return m.saveFn(ctx, userID, agentID)
	}
	return model.AgentSave{}, nil
}
func (m *mockSaveService) UnsaveAgent(ctx context.Context, userID, agentID uuid.UUID) error {
	if m.unsaveFn != nil {
		return m.unsaveFn(ctx, userID, agentID)
	}
	return nil
}

func setupSaveEngine(env *saveTestEnv, svc service.AgentService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	h := handler.NewAgentSaveHandler(svc)
	r.POST("/api/v1/agents/:agentId/bookmarks", middleware.RequireAuth(env.authenticator), h.SaveAgent)
	r.DELETE("/api/v1/agents/:agentId/bookmarks", middleware.RequireAuth(env.authenticator), h.UnsaveAgent)
	return r
}

func TestSaveAgent(t *testing.T) {
	env := newSaveTestEnv(t)
	agentID := uuid.New()
	userID := uuid.New()
	token := env.token(t, userID)

	for _, tc := range []struct {
		name    string
		agentID string
		token   string
		saveFn  func(context.Context, uuid.UUID, uuid.UUID) (model.AgentSave, error)
		status  int
	}{
		{
			"created",
			agentID.String(), token,
			func(_ context.Context, uid, aid uuid.UUID) (model.AgentSave, error) {
				return model.AgentSave{UserID: uid, AgentID: aid}, nil
			},
			http.StatusCreated,
		},
		{
			"already saved",
			agentID.String(), token,
			func(context.Context, uuid.UUID, uuid.UUID) (model.AgentSave, error) {
				return model.AgentSave{}, repository.ErrAlreadySaved
			},
			http.StatusConflict,
		},
		{
			"agent not found",
			agentID.String(), token,
			func(context.Context, uuid.UUID, uuid.UUID) (model.AgentSave, error) {
				return model.AgentSave{}, repository.ErrAgentNotFound
			},
			http.StatusNotFound,
		},
		{
			"internal error",
			agentID.String(), token,
			func(context.Context, uuid.UUID, uuid.UUID) (model.AgentSave, error) {
				return model.AgentSave{}, errors.New("db error")
			},
			http.StatusInternalServerError,
		},
		{"invalid agent id", "not-a-uuid", token, nil, http.StatusBadRequest},
		{"nil agent id", uuid.Nil.String(), token, nil, http.StatusBadRequest},
		{"missing token", agentID.String(), "", nil, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockSaveService{saveFn: tc.saveFn}
			r := setupSaveEngine(env, svc)

			req := httptest.NewRequest(http.MethodPost, "/api/v1/agents/"+tc.agentID+"/bookmarks", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			assert.Equal(t, tc.status, rec.Code)
		})
	}
}

func TestUnsaveAgent(t *testing.T) {
	env := newSaveTestEnv(t)
	agentID := uuid.New()
	userID := uuid.New()
	token := env.token(t, userID)

	for _, tc := range []struct {
		name     string
		agentID  string
		token    string
		unsaveFn func(context.Context, uuid.UUID, uuid.UUID) error
		status   int
	}{
		{"success", agentID.String(), token, nil, http.StatusNoContent},
		{"idempotent - not saved", agentID.String(), token, nil, http.StatusNoContent},
		{
			"internal error",
			agentID.String(), token,
			func(context.Context, uuid.UUID, uuid.UUID) error {
				return errors.New("db error")
			},
			http.StatusInternalServerError,
		},
		{"invalid agent id", "not-a-uuid", token, nil, http.StatusBadRequest},
		{"nil agent id", uuid.Nil.String(), token, nil, http.StatusBadRequest},
		{"missing token", agentID.String(), "", nil, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &mockSaveService{unsaveFn: tc.unsaveFn}
			r := setupSaveEngine(env, svc)

			req := httptest.NewRequest(http.MethodDelete, "/api/v1/agents/"+tc.agentID+"/bookmarks", nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			assert.Equal(t, tc.status, rec.Code)
		})
	}
}
