package router

import (
	"net/http"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

func registerCatalogRoutes(rg *gin.RouterGroup, h *handler.AgentHandler, authenticator *authkit.Authenticator) {
	agents := rg.Group("/agents")
	{
		agents.GET("", middleware.OptionalAuth(authenticator), h.GetAll)
		agents.GET("/leaderboard", h.GetLeaderboard)
		agents.GET("/check-name", middleware.RequireAuth(authenticator), h.CheckName)
		agents.GET("/:agentId", h.GetByID)
		agents.GET("/:agentId/security", h.GetSecurity)
		agents.POST("", middleware.RequireAuth(authenticator), h.Create)
	}

	// Rétrocompatibilité : redirection 301 de l'ancienne route /catalog/agents vers /api/v1/agents
	catalog := rg.Group("/catalog")
	{
		catalog.GET("/agents", func(c *gin.Context) {
			target := "/api/v1/agents"
			if rawQuery := c.Request.URL.RawQuery; rawQuery != "" {
				target += "?" + rawQuery
			}
			c.Redirect(http.StatusMovedPermanently, target)
		})
	}
}
