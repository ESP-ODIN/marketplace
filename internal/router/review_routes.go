package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

// registerReviewRoutes déclare /agents/:agentId/reviews.
// Le paramètre s'appelle ":agentId", comme /agents/:agentId/bookmarks : Gin exige le même
// nom de paramètre pour toutes les routes qui partagent le préfixe /agents/:..., sinon il
// panique au démarrage.
// Lecture publique, écriture réservée aux utilisateurs authentifiés.
func registerReviewRoutes(rg *gin.RouterGroup, h *handler.ReviewHandler, authenticator *authkit.Authenticator) {
	reviews := rg.Group("/agents/:agentId/reviews")
	{
		reviews.GET("", h.List)

		authed := reviews.Group("", middleware.RequireAuth(authenticator))
		{
			authed.POST("", h.Create)
			authed.PATCH("/:reviewId", h.Update)
			authed.DELETE("/:reviewId", h.Delete)
		}
	}
}
