// Dans internal/router/package_routes.go
package router

import (
	"marketplace/internal/handler"

	"github.com/gin-gonic/gin"
)

func registerPackageRoutes(rg *gin.RouterGroup, h *handler.PackageHandler) {
	packages := rg.Group("/packages")
	{
		packages.GET("/search", h.Search)
		packages.POST("/check-updates", h.CheckUpdates)
		packages.GET("/:name/versions", h.ListVersions)
		packages.GET("/:name/:version", h.GetByNameAndVersion)
		packages.POST("/:name/uninstall-telemetry", h.UninstallTelemetry)
	}
}
