package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/client"
)

func TestSecurityClient_SubmitVersion(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()
	versionID := uuid.New()

	t.Run("202 - jeton et clé d'idempotence transmis", func(t *testing.T) {
		var gotAuth, gotIdempotency, gotPath, gotMethod string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			gotIdempotency = r.Header.Get("Idempotency-Key")
			w.WriteHeader(http.StatusAccepted)
		}))
		defer srv.Close()

		c := client.NewSecurityClient(srv.URL, "service-key", srv.Client())
		err := c.SubmitVersion(ctx, agentID, versionID, "user-jwt-token")
		require.NoError(t, err)

		assert.Equal(t, http.MethodPost, gotMethod)
		assert.Equal(t, "/agents/"+agentID.String()+"/versions", gotPath)
		assert.Equal(t, "Bearer user-jwt-token", gotAuth)
		assert.Equal(t, versionID.String(), gotIdempotency)
	})

	t.Run("erreur si statut non 2xx", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		c := client.NewSecurityClient(srv.URL, "service-key", srv.Client())
		err := c.SubmitVersion(ctx, agentID, versionID, "user-jwt-token")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "503")
	})

	t.Run("désactivé sans URL", func(t *testing.T) {
		c := client.NewSecurityClient("", "", nil)
		err := c.SubmitVersion(ctx, agentID, versionID, "user-jwt-token")
		assert.ErrorIs(t, err, client.ErrSecurityDisabled)
	})
}

func TestSecurityClient_GetVersionSecurity(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()
	versionID := uuid.New()

	t.Run("200 - clé de service transmise et rapport détaillé filtré", func(t *testing.T) {
		var gotAuth, gotPath, gotMethod string
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotMethod = r.Method
			gotPath = r.URL.Path
			gotAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"status": "passed",
				"risk_level": "low",
				"report": {"findings": ["secret-internal-trace"], "score": 98}
			}`))
		}))
		defer srv.Close()

		c := client.NewSecurityClient(srv.URL, "internal-service-key", srv.Client())
		summary, err := c.GetVersionSecurity(ctx, agentID, versionID)
		require.NoError(t, err)
		require.NotNil(t, summary)

		assert.Equal(t, http.MethodGet, gotMethod)
		assert.Equal(t, "/agents/"+agentID.String()+"/versions/"+versionID.String()+"/security", gotPath)
		assert.Equal(t, "Bearer internal-service-key", gotAuth)
		assert.Equal(t, "passed", summary.Status)
		require.NotNil(t, summary.RiskLevel)
		assert.Equal(t, "low", *summary.RiskLevel)
	})

	t.Run("erreur si statut non 2xx", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "forbidden", http.StatusForbidden)
		}))
		defer srv.Close()

		c := client.NewSecurityClient(srv.URL, "wrong-key", srv.Client())
		summary, err := c.GetVersionSecurity(ctx, agentID, versionID)
		require.Error(t, err)
		assert.Nil(t, summary)
		assert.Contains(t, err.Error(), "403")
	})

	t.Run("désactivé sans URL", func(t *testing.T) {
		c := client.NewSecurityClient("", "internal-service-key", nil)
		summary, err := c.GetVersionSecurity(ctx, agentID, versionID)
		assert.ErrorIs(t, err, client.ErrSecurityDisabled)
		assert.Nil(t, summary)
	})
}
