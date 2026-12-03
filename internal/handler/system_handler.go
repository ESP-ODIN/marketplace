package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"marketplace/internal/dto"
)

// APIVersion est la version de l'API exposée à `odin doctor` (identique à @version dans Swagger).
const APIVersion = "1.0"

type SystemHandler struct {
	db  Pinger
	now func() time.Time
}

func NewSystemHandler(db Pinger) *SystemHandler {
	return &SystemHandler{db: db, now: time.Now}
}

// DoctorStatus godoc
// @Summary      État de l'API pour `odin doctor`
// @Description  Renvoie la version de l'API et l'état de la base (joignable ou non, latence). 503 si la base est injoignable.
// @Tags         system
// @Produce      json
// @Success      200  {object}  dto.DoctorStatusResponse
// @Failure      503  {object}  dto.DoctorStatusResponse
// @Router       /system/doctor-status [get]
func (h *SystemHandler) DoctorStatus(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
	defer cancel()

	start := h.now()
	err := h.db.Ping(ctx)
	latency := h.now().Sub(start).Milliseconds()

	res := dto.DoctorStatusResponse{
		Status:     "ok",
		APIVersion: APIVersion,
		Database: dto.DoctorDatabaseStatus{
			Status:    "up",
			LatencyMs: latency,
		},
		ServerTime: h.now().UTC(),
	}

	if err != nil {
		res.Status = "degraded"
		res.Database.Status = "down"
		c.JSON(http.StatusServiceUnavailable, res)
		return
	}

	c.JSON(http.StatusOK, res)
}
