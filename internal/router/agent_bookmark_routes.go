package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

func registerAgentBookmarkRoutes(rg *gin.RouterGroup, h *handler.AgentSaveHandler, authenticator *authkit.Authenticator) {
	agents := rg.Group("/agents")
	{
		agents.POST("/:agentId/bookmarks", middleware.RequireAuth(authenticator), h.SaveAgent)
		agents.DELETE("/:agentId/bookmarks", middleware.RequireAuth(authenticator), h.UnsaveAgent)
	}
}
