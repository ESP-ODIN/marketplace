package router

import (
	"github.com/gin-gonic/gin"
	"marketplace/internal/handler"
)

// Lecture publique : cette route reste hors de tout groupe RequireAuth.
func registerReviewCommentRoutes(rg *gin.RouterGroup, h *handler.ReviewCommentHandler) {
	rg.GET("/agents/:agentId/reviews/:reviewId/comments", h.List)
}
