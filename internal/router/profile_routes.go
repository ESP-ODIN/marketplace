package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

func registerProfileRoutes(rg *gin.RouterGroup, h *handler.AgentSaveHandler, authenticator *authkit.Authenticator) {
	profiles := rg.Group("/profiles")
	{
		me := profiles.Group("/me", middleware.RequireAuth(authenticator))
		{
			me.GET("/saved-agents", h.GetMySavedAgents)
		}
	}
}
