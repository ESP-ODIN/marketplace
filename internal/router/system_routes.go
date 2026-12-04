package router

import (
	"marketplace/internal/handler"

	"github.com/gin-gonic/gin"
)

func registerSystemRoutes(rg *gin.RouterGroup, h *handler.SystemHandler) {
	system := rg.Group("/system")
	{
		system.GET("/doctor-status", h.DoctorStatus)
	}
}
