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
	agentID, versionID := uuid.New(), uuid.New()

	t.Run("202 - jeton et clé d'idempotence transmis", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/api/v1/agents/"+agentID.String()+"/versions", r.URL.Path)
			assert.Equal(t, "Bearer tok", r.Header.Get("Authorization"))
			assert.Equal(t, versionID.String(), r.Header.Get("Idempotency-Key"))
			w.WriteHeader(http.StatusAccepted)
		}))
		defer srv.Close()

		c := client.NewSecurityClient(srv.URL+"/api/v1/", srv.Client())
		require.NoError(t, c.SubmitVersion(context.Background(), agentID, versionID, "tok"))
	})

	t.Run("erreur si statut non 2xx", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		defer srv.Close()

		err := client.NewSecurityClient(srv.URL, srv.Client()).SubmitVersion(context.Background(), agentID, versionID, "tok")
		require.Error(t, err)
		assert.Contains(t, err.Error(), "500")
	})

	t.Run("désactivé sans URL", func(t *testing.T) {
		err := client.NewSecurityClient("", nil).SubmitVersion(context.Background(), agentID, versionID, "tok")
		assert.ErrorIs(t, err, client.ErrSecurityDisabled)
	})
}
