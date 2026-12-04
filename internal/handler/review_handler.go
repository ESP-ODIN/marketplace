package handler

import (
	"errors"
	"log"
	"net/http"

	"github.com/ESP-ODIN/authkit-go"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/service"
)

type ReviewHandler struct {
	reviewService service.ReviewService
}

func NewReviewHandler(reviewService service.ReviewService) *ReviewHandler {
	return &ReviewHandler{reviewService: reviewService}
}

// List godoc
// @Summary      Lister les reviews d'un agent
// @Description  Renvoie les reviews d'un agent, de la plus récente à la plus ancienne, avec la note moyenne. Route publique.
// @Tags         reviews
// @Produce      json
// @Param        agentId  path      string  true  "UUID de l'agent"
// @Success      200      {object}  dto.ReviewListResponse
// @Failure      400      {object}  dto.ErrorResponse
// @Failure      404      {object}  dto.ErrorResponse
// @Failure      500      {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/reviews [get]
func (h *ReviewHandler) List(c *gin.Context) {
	agentID, ok := parseUUIDParam(c, "agentId", "l'identifiant de l'agent n'est pas un UUID valide")
	if !ok {
		return
	}

	res, err := h.reviewService.List(c.Request.Context(), agentID)
	if err != nil {
		h.writeError(c, err, "ReviewHandler.List")
		return
	}

	c.JSON(http.StatusOK, res)
}

// Create godoc
// @Summary      Publier une review
// @Description  Publie la review de l'utilisateur connecté sur un agent (une seule review par utilisateur et par agent).
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        agentId  path      string                   true  "UUID de l'agent"
// @Param        review   body      dto.CreateReviewRequest  true  "Note (1 à 5) et commentaire optionnel"
// @Success      201      {object}  dto.SingleReviewResponse
// @Failure      400      {object}  dto.ErrorResponse
// @Failure      401      {object}  dto.ErrorResponse
// @Failure      404      {object}  dto.ErrorResponse
// @Failure      409      {object}  dto.ErrorResponse
// @Failure      500      {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/reviews [post]
func (h *ReviewHandler) Create(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	agentID, ok := parseUUIDParam(c, "agentId", "l'identifiant de l'agent n'est pas un UUID valide")
	if !ok {
		return
	}

	var req dto.CreateReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error:   "données invalides",
			Details: "stars est obligatoire et doit être compris entre 1 et 5, comment fait 5000 caractères maximum",
		})
		return
	}

	created, err := h.reviewService.Create(c.Request.Context(), agentID, userID, req)
	if err != nil {
		h.writeError(c, err, "ReviewHandler.Create")
		return
	}

	c.JSON(http.StatusCreated, dto.SingleReviewResponse{Data: *created})
}

// Update godoc
// @Summary      Modifier sa review
// @Description  Modifie la note et/ou le commentaire d'une review. Seul son auteur peut la modifier. Un commentaire vide efface le commentaire.
// @Tags         reviews
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        agentId   path      string                   true  "UUID de l'agent"
// @Param        reviewId  path      string                   true  "UUID de la review"
// @Param        review    body      dto.UpdateReviewRequest  true  "Champs à modifier (au moins un)"
// @Success      200       {object}  dto.SingleReviewResponse
// @Failure      400       {object}  dto.ErrorResponse
// @Failure      401       {object}  dto.ErrorResponse
// @Failure      403       {object}  dto.ErrorResponse
// @Failure      404       {object}  dto.ErrorResponse
// @Failure      500       {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/reviews/{reviewId} [patch]
func (h *ReviewHandler) Update(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	agentID, ok := parseUUIDParam(c, "agentId", "l'identifiant de l'agent n'est pas un UUID valide")
	if !ok {
		return
	}
	reviewID, ok := parseUUIDParam(c, "reviewId", "l'identifiant de la review n'est pas un UUID valide")
	if !ok {
		return
	}

	var req dto.UpdateReviewRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error:   "données invalides",
			Details: "stars doit être compris entre 1 et 5, comment fait 5000 caractères maximum",
		})
		return
	}

	updated, err := h.reviewService.Update(c.Request.Context(), agentID, reviewID, userID, req)
	if err != nil {
		h.writeError(c, err, "ReviewHandler.Update")
		return
	}

	c.JSON(http.StatusOK, dto.SingleReviewResponse{Data: *updated})
}

// Delete godoc
// @Summary      Supprimer sa review
// @Description  Supprime une review. Seul son auteur peut la supprimer.
// @Tags         reviews
// @Security     BearerAuth
// @Param        agentId   path  string  true  "UUID de l'agent"
// @Param        reviewId  path  string  true  "UUID de la review"
// @Success      204
// @Failure      400       {object}  dto.ErrorResponse
// @Failure      401       {object}  dto.ErrorResponse
// @Failure      403       {object}  dto.ErrorResponse
// @Failure      404       {object}  dto.ErrorResponse
// @Failure      500       {object}  dto.ErrorResponse
// @Router       /agents/{agentId}/reviews/{reviewId} [delete]
func (h *ReviewHandler) Delete(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	agentID, ok := parseUUIDParam(c, "agentId", "l'identifiant de l'agent n'est pas un UUID valide")
	if !ok {
		return
	}
	reviewID, ok := parseUUIDParam(c, "reviewId", "l'identifiant de la review n'est pas un UUID valide")
	if !ok {
		return
	}

	if err := h.reviewService.Delete(c.Request.Context(), agentID, reviewID, userID); err != nil {
		h.writeError(c, err, "ReviewHandler.Delete")
		return
	}

	c.Status(http.StatusNoContent)
}

// writeError traduit les erreurs du service en réponses HTTP.
func (h *ReviewHandler) writeError(c *gin.Context, err error, where string) {
	switch {
	case errors.Is(err, service.ErrAgentNotFound):
		c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "agent non trouvé"})
	case errors.Is(err, service.ErrReviewNotFound):
		c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "review non trouvée"})
	case errors.Is(err, service.ErrReviewAlreadyExists):
		c.JSON(http.StatusConflict, dto.ErrorResponse{
			Error:   "vous avez déjà publié une review pour cet agent",
			Details: "utilisez PATCH pour la modifier",
		})
	case errors.Is(err, service.ErrReviewForbidden):
		c.JSON(http.StatusForbidden, dto.ErrorResponse{Error: "vous ne pouvez modifier ou supprimer que vos propres reviews"})
	case errors.Is(err, service.ErrNothingToUpdate):
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{
			Error:   "données invalides",
			Details: "au moins un des champs stars ou comment est obligatoire",
		})
	default:
		log.Printf("ERROR [%s]: %v", where, err)
		c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "erreur interne lors du traitement de la review"})
	}
}

// currentUserID lit l'utilisateur authentifié posé par le middleware RequireAuth.
// Écrit une réponse 401 et renvoie false s'il est absent.
func currentUserID(c *gin.Context) (uuid.UUID, bool) {
	identity, ok := authkit.IdentityFromContext(c.Request.Context())
	if !ok || identity.ID == uuid.Nil {
		c.JSON(http.StatusUnauthorized, dto.ErrorResponse{Error: "utilisateur non authentifié"})
		return uuid.Nil, false
	}
	return identity.ID, true
}

// parseUUIDParam lit un paramètre de chemin UUID. Écrit une réponse 400 et renvoie false s'il est invalide.
func parseUUIDParam(c *gin.Context, name, message string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: message})
		return uuid.Nil, false
	}
	return id, true
}
