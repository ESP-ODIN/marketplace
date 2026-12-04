package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

// Lecture publique : cette route reste hors de tout groupe RequireAuth.
func registerReviewCommentRoutes(rg *gin.RouterGroup, h *handler.ReviewCommentHandler, authenticator *authkit.Authenticator) {
	rg.GET("/agents/:agentId/reviews/:reviewId/comments", h.List)
	authed := rg.Group("/agents/:agentId/reviews/:reviewId/comments", middleware.RequireAuth(authenticator))
	authed.POST("", h.Create)
}
