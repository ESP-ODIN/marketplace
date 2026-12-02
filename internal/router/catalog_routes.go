package router

import (
	"net/http"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

func registerAgentRoutes(rg *gin.RouterGroup, h *handler.AgentHandler, authenticator *authkit.Authenticator) {
	agents := rg.Group("/agents")
	{
		agents.GET("", middleware.OptionalAuth(authenticator), h.GetAll)
		agents.GET("/:id", h.GetByID)
		agents.POST("", middleware.RequireAuth(authenticator), h.Create)
	}

	// Redirection temporaire 301 pour rétrocompatibilité avec le front et la CLI
	legacyCatalog := rg.Group("/catalog/agents")
	{
		legacyCatalog.GET("", func(c *gin.Context) {
			target := "/api/v1/agents"
			if c.Request.URL.RawQuery != "" {
				target += "?" + c.Request.URL.RawQuery
			}
			c.Redirect(http.StatusMovedPermanently, target)
		})
		legacyCatalog.GET("/:id", func(c *gin.Context) {
			target := "/api/v1/agents/" + c.Param("id")
			if c.Request.URL.RawQuery != "" {
				target += "?" + c.Request.URL.RawQuery
			}
			c.Redirect(http.StatusMovedPermanently, target)
		})
	}
}
