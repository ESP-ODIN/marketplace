package router

import (
	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "marketplace/docs"
	"marketplace/internal/handler"
)

type Config struct {
	HealthHandler        *handler.HealthHandler
	AgentHandler         *handler.AgentHandler
	AgentSaveHandler     *handler.AgentSaveHandler
	PackageHandler       *handler.PackageHandler
	ReviewHandler        *handler.ReviewHandler
	ReviewCommentHandler *handler.ReviewCommentHandler
	SystemHandler        *handler.SystemHandler
	Authenticator        *authkit.Authenticator
}

func Setup(cfg Config) *gin.Engine {
	r := gin.Default()
	_ = r.SetTrustedProxies(nil)

	r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))

	registerHealthRoutes(r, cfg.HealthHandler)

	v1 := r.Group("/api/v1")
	{
		registerCatalogRoutes(v1, cfg.AgentHandler, cfg.Authenticator)
		registerPackageRoutes(v1, cfg.PackageHandler, cfg.Authenticator)
		registerProfileRoutes(v1, cfg.AgentSaveHandler, cfg.Authenticator)
		registerAgentBookmarkRoutes(v1, cfg.AgentSaveHandler, cfg.Authenticator)
		registerReviewRoutes(v1, cfg.ReviewHandler, cfg.Authenticator)
		registerReviewCommentRoutes(v1, cfg.ReviewCommentHandler, cfg.Authenticator)
		registerSystemRoutes(v1, cfg.SystemHandler)
	}

	return r
}
