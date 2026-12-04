package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/repository"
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

// SaveAgent godoc
// @Summary      Bookmark an agent
// @Description  Adds an agent to the authenticated user's bookmarks
// @Tags         agents
// @Produce      json
// @Security     BearerAuth
// @Param        agentId  path  string  true  "Agent UUID"
// @Success      201  {object}  model.AgentSave
// @Failure      400  {object}  dto.ErrorResponse
// @Failure      401  {object}  dto.ErrorResponse
// @Failure      404  {object}  dto.ErrorResponse
// @Failure      409  {object}  dto.ErrorResponse
// @Failure      500  {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/bookmarks [post]
func (h *AgentSaveHandler) SaveAgent(c *gin.Context) {
	identity, ok := authkit.IdentityFromContext(c.Request.Context())
	if !ok || identity.ID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse{
			Error: "utilisateur non authentifié",
		})
		return
	}

	agentID, err := uuid.Parse(c.Param("agentId"))
	if err != nil || agentID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "identifiant d'agent invalide",
		})
		return
	}

	save, err := h.agentService.SaveAgent(c.Request.Context(), identity.ID, agentID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrAlreadySaved):
			c.JSON(http.StatusConflict, dto.ErrorResponse{
				Error: "agent déjà dans les favoris",
			})
		case errors.Is(err, repository.ErrAgentNotFound):
			c.JSON(http.StatusNotFound, dto.ErrorResponse{
				Error: "agent non trouvé",
			})
		default:
			log.Printf("ERROR [AgentSaveHandler.SaveAgent]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
				Error: "erreur interne lors de l'ajout aux favoris",
			})
		}
		return
	}

	c.JSON(http.StatusCreated, save)
}

// UnsaveAgent godoc
// @Summary      Remove agent bookmark
// @Description  Removes an agent from the authenticated user's bookmarks. Idempotent: always returns 204.
// @Tags         agents
// @Security     BearerAuth
// @Param        agentId  path  string  true  "Agent UUID"
// @Success      204
// @Failure      400  {object}  dto.ErrorResponse
// @Failure      401  {object}  dto.ErrorResponse
// @Failure      500  {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/bookmarks [delete]
func (h *AgentSaveHandler) UnsaveAgent(c *gin.Context) {
	identity, ok := authkit.IdentityFromContext(c.Request.Context())
	if !ok || identity.ID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse{
			Error: "utilisateur non authentifié",
		})
		return
	}

	agentID, err := uuid.Parse(c.Param("agentId"))
	if err != nil || agentID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "identifiant d'agent invalide",
		})
		return
	}

	if err := h.agentService.UnsaveAgent(c.Request.Context(), identity.ID, agentID); err != nil {
		log.Printf("ERROR [AgentSaveHandler.UnsaveAgent]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors du retrait des favoris",
		})
		return
	}

	c.Status(http.StatusNoContent)
}
