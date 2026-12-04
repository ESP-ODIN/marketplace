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
// @Description  Récupère les agents du catalogue avec pagination et filtre optionnel par créateur
// @Tags         agents
// @Produce      json
// @Param        creator_id  query     string  false  "UUID du créateur"
// @Param        limit       query     int     false  "Nombre maximum de résultats (défaut 20, max 100)"
// @Param        offset      query     int     false  "Décalage pour la pagination (défaut 0)"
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

	response := dto.ToAgentResponseList(agents)

	c.JSON(http.StatusOK, dto.AgentListResponse{
		Data: response,
	})
}

// GetByID godoc
// @Summary      Récupérer un agent par son ID
// @Description  Renvoie les détails d'un agent spécifique à partir de son UUID
// @Tags         agents
// @Produce      json
// @Param        agentId   path      string  true  "UUID de l'agent"
// @Success      200       {object}  dto.SingleAgentResponse
// @Failure      400       {object}  dto.ErrorResponse
// @Failure      404       {object}  dto.ErrorResponse
// @Failure      500       {object}  dto.ErrorResponse
// @Router       /agents/{agentId} [get]
func (h *AgentHandler) GetByID(c *gin.Context) {
	paramID := c.Param("agentId")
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
		if errors.Is(err, service.ErrInvalidAgentName) {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error:   "format de nom invalide",
				Details: "3 à 255 caractères (lettres, chiffres, '-' ou '_'), sans séparateur au début ou à la fin",
			})
			return
		}
		if errors.Is(err, repository.ErrAgentAlreadyExists) {
			c.JSON(http.StatusConflict, dto.ErrorResponse{
				Error: "un agent avec ce nom existe déjà",
			})
			return
		}
		log.Printf("ERROR [AgentHandler.Create]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la création de l'agent",
		})
		return
	}

	response := dto.ToAgentResponse(*createdAgent)

	c.JSON(http.StatusCreated, dto.SingleAgentResponse{
		Data: response,
	})
}

// GetSecurity godoc
// @Summary      Résumé de sécurité d'un agent
// @Description  Renvoie l'état de sécurité public de l'agent et de sa dernière version stable
// @Tags         agents
// @Produce      json
// @Param        agentId   path      string  true  "UUID de l'agent"
// @Success      200       {object}  dto.AgentSecurityResponse
// @Failure      400       {object}  dto.ErrorResponse
// @Failure      404       {object}  dto.ErrorResponse
// @Failure      500       {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/security [get]
func (h *AgentHandler) GetSecurity(c *gin.Context) {
	agentID, err := uuid.Parse(c.Param("agentId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "l'identifiant fourni n'est pas un UUID valide",
		})
		return
	}

	summary, err := h.agentService.GetAgentSecurity(c.Request.Context(), agentID)
	if err != nil {
		log.Printf("ERROR [AgentHandler.GetSecurity]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la récupération du résumé de sécurité",
		})
		return
	}

	if summary == nil {
		c.JSON(http.StatusNotFound, dto.ErrorResponse{
			Error: "agent non trouvé",
		})
		return
	}

	c.JSON(http.StatusOK, dto.AgentSecurityResponse{
		Data: *summary,
	})
}

// GetLeaderboard godoc
// @Summary      Classement des agents
// @Description  Renvoie le classement des agents publiés triés par téléchargements, note moyenne ou tendance sur 7 jours
// @Tags         agents
// @Produce      json
// @Param        sort      query     string  false  "Critère de tri : downloads (défaut), rating ou trending"  Enums(downloads, rating, trending)
// @Param        category  query     string  false  "Filtrer par catégorie"
// @Param        limit     query     int     false  "Nombre maximum de résultats (défaut 20, max 50)"
// @Success      200       {object}  dto.AgentListResponse
// @Failure      400       {object}  dto.ErrorResponse
// @Failure      500       {object}  dto.ErrorResponse
// @Router       /agents/leaderboard [get]
func (h *AgentHandler) GetLeaderboard(c *gin.Context) {
	sort := c.DefaultQuery("sort", repository.LeaderboardSortDownloads)
	switch sort {
	case repository.LeaderboardSortDownloads, repository.LeaderboardSortRating, repository.LeaderboardSortTrending:
	default:
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "le paramètre sort doit valoir downloads, rating ou trending",
		})
		return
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

	agents, err := h.agentService.GetLeaderboard(c.Request.Context(), service.LeaderboardParams{
		Sort:     sort,
		Category: c.Query("category"),
		Limit:    limit,
	})
	if err != nil {
		log.Printf("ERROR [AgentHandler.GetLeaderboard]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la récupération du classement",
		})
		return
	}

	c.JSON(http.StatusOK, dto.AgentListResponse{
		Data: dto.ToAgentResponseList(agents),
	})
}

// CheckName godoc
// @Summary      Vérifier la disponibilité d'un nom d'agent
// @Description  Vérifie le format et la disponibilité (insensible à la casse) d'un nom d'agent avant création ou publication
// @Tags         agents
// @Produce      json
// @Security     BearerAuth
// @Param        name  query     string  true  "Nom d'agent à vérifier"
// @Success      200   {object}  dto.CheckAgentNameResponse
// @Failure      400   {object}  dto.ErrorResponse
// @Failure      401   {object}  dto.ErrorResponse
// @Failure      500   {object}  dto.ErrorResponse
// @Router       /agents/check-name [get]
func (h *AgentHandler) CheckName(c *gin.Context) {
	name := c.Query("name")
	if name == "" {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error: "le paramètre name est obligatoire",
		})
		return
	}

	res, err := h.agentService.CheckAgentName(c.Request.Context(), name)
	if err != nil {
		if errors.Is(err, service.ErrInvalidAgentName) {
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{
				Error:   "format de nom invalide",
				Details: "3 à 255 caractères (lettres, chiffres, '-' ou '_'), sans séparateur au début ou à la fin",
			})
			return
		}
		log.Printf("ERROR [AgentHandler.CheckName]: %v", err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{
			Error: "erreur interne lors de la vérification du nom",
		})
		return
	}

	c.JSON(http.StatusOK, res)
}
