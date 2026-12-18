package router_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/handler"
	"marketplace/internal/router"
)

// TestSetup_RoutesEnregistrees vérifie que toutes les routes se déclarent sans conflit
// (Gin panique au démarrage si deux routes se chevauchent mal) et qu'aucune ne manque.
func TestSetup_RoutesEnregistrees(t *testing.T) {
	gin.SetMode(gin.TestMode)

	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	t.Cleanup(jwks.Close)

	authenticator, err := authkit.New(authkit.Config{
		JWKSURL:    jwks.URL,
		Issuer:     "https://auth.odin.test",
		Audience:   "odin-api",
		HTTPClient: jwks.Client(),
	})
	require.NoError(t, err)

	var engine *gin.Engine
	require.NotPanics(t, func() {
		engine = router.Setup(router.Config{
			HealthHandler:    handler.NewHealthHandler(nil),
			AgentHandler:     handler.NewAgentHandler(nil),
			AgentSaveHandler: handler.NewAgentSaveHandler(nil),
			PackageHandler:   handler.NewPackageHandler(nil, nil),
			ReviewHandler:    handler.NewReviewHandler(nil),
			SystemHandler:    handler.NewSystemHandler(nil),
			Authenticator:    authenticator,
		})
	})

	got := map[string]bool{}
	for _, route := range engine.Routes() {
		got[route.Method+" "+route.Path] = true
	}

	for _, want := range []string{
		"GET /api/v1/packages/search",
		"GET /api/v1/packages/:name/:version",
		"GET /api/v1/packages/:name/versions",
		"POST /api/v1/packages/check-updates",
		"POST /api/v1/packages/publish",
		"GET /api/v1/packages/:name/:version/download",
		"POST /api/v1/packages/:name/uninstall-telemetry",
		"GET /api/v1/system/doctor-status",
		"GET /api/v1/agents/:agentId/reviews",
		"GET /api/v1/agents/:agentId/reviews/:reviewId/comments",
		"POST /api/v1/agents/:agentId/reviews/:reviewId/comments",
		"PATCH /api/v1/agents/:agentId/reviews/:reviewId/comments/:commentId",
		"DELETE /api/v1/agents/:agentId/reviews/:reviewId/comments/:commentId",
		"POST /api/v1/agents/:agentId/reviews",
		"PATCH /api/v1/agents/:agentId/reviews/:reviewId",
		"DELETE /api/v1/agents/:agentId/reviews/:reviewId",
		"POST /api/v1/agents/:agentId/bookmarks",
		"GET /api/v1/profiles/me/saved-agents",
		"GET /api/v1/agents",
		"GET /api/v1/agents/:agentId",
		"POST /api/v1/agents",
		"GET /api/v1/catalog/agents",
	} {
		assert.True(t, got[want], "route manquante : %s", want)
	}
}
