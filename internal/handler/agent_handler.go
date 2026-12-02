package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

type AgentHandler struct {
	agentService service.AgentService
}

func NewAgentHandler(agentService service.AgentService) *AgentHandler {
	return &AgentHandler{agentService: agentService}
}

// GetAll godoc
// @Summary      Lister les agents
// @Description  Récupère les agents publiés, triés du plus récent au plus ancien, avec pagination et filtre optionnel par créateur
// @Tags         agents
// @Produce      json
// @Param        creator_id  query     string  false  "UUID du créateur (inclut les agents non publiés si c'est l'utilisateur connecté)"
// @Param        limit       query     int     false  "Nombre maximum d'éléments (défaut: 20, max: 100)"
// @Param        offset      query     int     false  "Décalage pour la pagination (défaut: 0)"
// @Success      200         {object}  dto.AgentListResponse
// @Failure      400         {object}  dto.ErrorResponse
// @Failure      500         {object}  dto.ErrorResponse
// @Router       /agents [get]
func (h *AgentHandler) GetAll(c *gin.Context) {
	var creatorID *uuid.UUID
	if rawCreatorID := c.Query("creator_id"); rawCreatorID != "" {
		parsed, err := uuid.Parse(rawCreatorID)
		if err != nil {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error: "le paramètre creator_id n'est pas un UUID valide",
			})
			return
		}
		creatorID = &parsed
	}

	limit := 0
	if rawLimit := c.Query("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error: "le paramètre limit doit être un entier positif",
			})
			return
		}
		limit = parsed
	}

	offset := 0
	if rawOffset := c.Query("offset"); rawOffset != "" {
		parsed, err := strconv.Atoi(rawOffset)
		if err != nil || parsed < 0 {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error: "le paramètre offset doit être un entier positif ou nul",
			})
			return
		}
		offset = parsed
	}

	var requesterID *uuid.UUID
	if identity, ok := authkit.IdentityFromContext(c.Request.Context()); ok && identity.ID != uuid.Nil {
		id := identity.ID
		requesterID = &id
	}

	agents, err := h.agentService.ListAgents(c.Request.Context(), service.ListAgentsParams{
		CreatorID:   creatorID,
		RequesterID: requesterID,
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		log.Printf("ERROR [AgentHandler.GetAll]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la récupération des agents",
		})
		return
	}

	c.JSON(http.StatusOK, dto.AgentListResponse{
		Data: dto.ToAgentResponseList(agents),
	})
}

// GetByID godoc
// @Summary      Récupérer un agent par son ID
// @Description  Renvoie les détails d'un agent spécifique à partir de son UUID
// @Tags         agents
// @Produce      json
// @Param        id   path      string  true  "UUID de l'agent"
// @Success      200  {object}  dto.SingleAgentResponse
// @Failure      400  {object}  dto.ErrorResponse
// @Failure      404  {object}  dto.ErrorResponse
// @Failure      500  {object}  dto.ErrorResponse
// @Router       /agents/{id} [get]
func (h *AgentHandler) GetByID(c *gin.Context) {
	paramID := c.Param("id")
	agentID, err := uuid.Parse(paramID)
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "l'identifiant fourni n'est pas un UUID valide",
		})
		return
	}

	agent, err := h.agentService.GetAgentByID(c.Request.Context(), agentID)
	if err != nil {
		log.Printf("ERROR [AgentHandler.GetByID]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la récupération de l'agent",
		})
		return
	}

	if agent == nil {
		c.JSON(http.StatusNotFound, dto.ErrorResponse{
			Error: "agent non trouvé",
		})
		return
	}

	c.JSON(http.StatusOK, dto.SingleAgentResponse{
		Data: dto.ToAgentResponse(*agent),
	})
}

// Create godoc
// @Summary      Créer un agent
// @Description  Enregistre un nouvel agent sur la marketplace
// @Tags         agents
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        agent  body      dto.CreateAgentRequest  true  "Informations de l'agent"
// @Success      201    {object}  dto.SingleAgentResponse
// @Failure      400    {object}  dto.ErrorResponse
// @Failure      401    {object}  dto.ErrorResponse
// @Failure      409    {object}  dto.ErrorResponse
// @Failure      500    {object}  dto.ErrorResponse
// @Router       /agents [post]
func (h *AgentHandler) Create(c *gin.Context) {
	identity, ok := authkit.IdentityFromContext(c.Request.Context())
	if !ok || identity.ID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse{
			Error: "utilisateur non authentifié",
		})
		return
	}

	var req dto.CreateAgentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "données invalides",
		})
		return
	}

	req.CreatorID = identity.ID

	createdAgent, err := h.agentService.CreateAgent(c.Request.Context(), req)
	if err != nil {
		if errors.Is(err, repository.ErrAgentAlreadyExists) {
			c.JSON(http.StatusConflict, dto.ErrorResponse{
				Error: "un agent avec ce nom existe déjà",
			})
			return
		}
		if errors.Is(err, repository.ErrCreatorNotFound) {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error: "le créateur spécifié n'existe pas",
			})
			return
		}
		log.Printf("ERROR [AgentHandler.Create]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la création de l'agent",
		})
		return
	}

	c.JSON(http.StatusCreated, dto.SingleAgentResponse{
		Data: dto.ToAgentResponse(*createdAgent),
	})
}
