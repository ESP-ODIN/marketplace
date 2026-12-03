package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

// registerReviewRoutes déclare /agents/:id/reviews.
// Le paramètre s'appelle ":id" (et non ":agentId") : Gin exige le même nom de paramètre
// pour toutes les routes qui partagent le préfixe /agents/:..., y compris celles du
// refactoring /agents (GET /agents/:id).
// Lecture publique, écriture réservée aux utilisateurs authentifiés.
func registerReviewRoutes(rg *gin.RouterGroup, h *handler.ReviewHandler, authenticator *authkit.Authenticator) {
	reviews := rg.Group("/agents/:id/reviews")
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
