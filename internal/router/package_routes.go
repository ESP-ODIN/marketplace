// Dans internal/router/package_routes.go
package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"

	"marketplace/internal/handler"
	"marketplace/internal/middleware"
)

func registerPackageRoutes(rg *gin.RouterGroup, h *handler.PackageHandler, authenticator *authkit.Authenticator) {
	packages := rg.Group("/packages")
	{
		packages.GET("/search", h.Search)
		packages.POST("/check-updates", h.CheckUpdates)
		packages.POST("/publish", middleware.RequireAuth(authenticator), h.Publish)
		packages.GET("/:name/versions", h.ListVersions)
		packages.GET("/:name/:version", h.GetByNameAndVersion)
		packages.GET("/:name/:version/download", h.Download)
		packages.POST("/:name/uninstall-telemetry", h.UninstallTelemetry)
	}
}
