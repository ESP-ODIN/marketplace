package handler

import (
	"log"
	"net/http"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/service"
)

type AgentSaveHandler struct {
	agentService service.AgentService
}

func NewAgentSaveHandler(agentService service.AgentService) *AgentSaveHandler {
	return &AgentSaveHandler{agentService: agentService}
}

// GetMySavedAgents godoc
// @Summary      List saved agents
// @Description  Returns the authenticated user's saved agents, newest first
// @Tags         profiles
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  dto.AgentListResponse
// @Failure      401  {object}  dto.ErrorResponse
// @Failure      500  {object}  dto.ErrorResponse
// @Router       /profiles/me/saved-agents [get]
func (h *AgentSaveHandler) GetMySavedAgents(c *gin.Context) {
	identity, ok := authkit.IdentityFromContext(c.Request.Context())
	if !ok || identity.ID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse{
			Error: "utilisateur non authentifié",
		})
		return
	}

	agents, err := h.agentService.GetSavedAgents(c.Request.Context(), identity.ID)
	if err != nil {
		log.Printf("ERROR [AgentSaveHandler.GetMySavedAgents]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la récupération des agents sauvegardés",
		})
		return
	}

	response := dto.ToAgentResponseList(agents)
	c.JSON(http.StatusOK, dto.AgentListResponse{
		Data: response,
	})
}
