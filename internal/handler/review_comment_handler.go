package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"marketplace/internal/dto"
	"marketplace/internal/service"
)

type ReviewCommentHandler struct{ reviewCommentService service.ReviewCommentService }

func NewReviewCommentHandler(s service.ReviewCommentService) *ReviewCommentHandler {
	return &ReviewCommentHandler{reviewCommentService: s}
}

// @Summary Supprimer son commentaire sur une review
// @Description Seul l'auteur peut supprimer le commentaire. La review et l'agent sont conservés.
// @Tags reviews
// @Security BearerAuth
// @Param agentId path string true "UUID non nul de l'agent"
// @Param reviewId path string true "UUID non nul de la review"
// @Param commentId path string true "UUID non nul du commentaire"
// @Success 204
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /agents/{agentId}/reviews/{reviewId}/comments/{commentId} [delete]
func (h *ReviewCommentHandler) Delete(c *gin.Context) {
	authorID, ok := currentUserID(c)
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
	commentID, ok := parseUUIDParam(c, "commentId", "l'identifiant du commentaire n'est pas un UUID valide")
	if !ok {
		return
	}
	if agentID == uuid.Nil || reviewID == uuid.Nil || commentID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "les identifiants doivent être des UUID non nuls"})
		return
	}
	if err := h.reviewCommentService.Delete(c.Request.Context(), agentID, reviewID, commentID, authorID); err != nil {
		switch {
		case errors.Is(err, service.ErrReviewCommentNotFound):
			c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "commentaire non trouvé"})
		case errors.Is(err, service.ErrReviewCommentForbidden):
			c.JSON(http.StatusForbidden, dto.ErrorResponse{Error: "vous ne pouvez supprimer que vos propres commentaires"})
		default:
			log.Printf("ERROR [ReviewCommentHandler.Delete]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "erreur interne lors de la suppression du commentaire"})
		}
		return
	}
	c.Status(http.StatusNoContent)
}

// @Summary Modifier son commentaire sur une review
// @Description Seul l'auteur peut modifier content. Mêmes règles que POST : 1 à 2000 caractères, sans NUL, espaces aux extrémités supprimés, contenu uniquement composé d'espaces refusé. Seuls content et updated_at changent.
// @Tags reviews
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param agentId path string true "UUID non nul de l'agent"
// @Param reviewId path string true "UUID non nul de la review"
// @Param commentId path string true "UUID non nul du commentaire"
// @Param comment body dto.UpdateReviewCommentRequest true "Nouveau contenu du commentaire"
// @Success 200 {object} dto.SingleReviewCommentResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 403 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /agents/{agentId}/reviews/{reviewId}/comments/{commentId} [patch]
func (h *ReviewCommentHandler) Update(c *gin.Context) {
	authorID, ok := currentUserID(c)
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
	commentID, ok := parseUUIDParam(c, "commentId", "l'identifiant du commentaire n'est pas un UUID valide")
	if !ok {
		return
	}
	if agentID == uuid.Nil || reviewID == uuid.Nil || commentID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "les identifiants doivent être des UUID non nuls"})
		return
	}
	var req dto.UpdateReviewCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "données invalides", Details: "content est obligatoire et doit contenir 1 à 2000 caractères"})
		return
	}
	updated, err := h.reviewCommentService.Update(c.Request.Context(), agentID, reviewID, commentID, authorID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidReviewCommentContent):
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "contenu du commentaire invalide"})
		case errors.Is(err, service.ErrReviewCommentNotFound):
			c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "commentaire non trouvé"})
		case errors.Is(err, service.ErrReviewCommentForbidden):
			c.JSON(http.StatusForbidden, dto.ErrorResponse{Error: "vous ne pouvez modifier que vos propres commentaires"})
		default:
			log.Printf("ERROR [ReviewCommentHandler.Update]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "erreur interne lors de la modification du commentaire"})
		}
		return
	}
	c.JSON(http.StatusOK, dto.SingleReviewCommentResponse{Data: *updated})
}

// @Summary Publier un commentaire sur une review
// @Description Tout utilisateur authentifié peut commenter. L'auteur vient du JWT. Content contient 1 à 2000 caractères, ne peut contenir de caractère NUL ni être composé uniquement d'espaces. Les espaces aux extrémités sont supprimés.
// @Tags reviews
// @Accept json
// @Produce json
// @Security BearerAuth
// @Param agentId path string true "UUID non nul de l'agent"
// @Param reviewId path string true "UUID non nul de la review"
// @Param comment body dto.CreateReviewCommentRequest true "Contenu du commentaire"
// @Success 201 {object} dto.SingleReviewCommentResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 401 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /agents/{agentId}/reviews/{reviewId}/comments [post]
func (h *ReviewCommentHandler) Create(c *gin.Context) {
	authorID, ok := currentUserID(c)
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
	if agentID == uuid.Nil || reviewID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "les identifiants doivent être des UUID non nuls"})
		return
	}
	var req dto.CreateReviewCommentRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "données invalides", Details: "content est obligatoire et doit contenir 1 à 2000 caractères"})
		return
	}
	created, err := h.reviewCommentService.Create(c.Request.Context(), agentID, reviewID, authorID, req)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrInvalidReviewCommentContent):
			c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "contenu du commentaire invalide"})
		case errors.Is(err, service.ErrReviewNotFound):
			c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "review non trouvée"})
		default:
			log.Printf("ERROR [ReviewCommentHandler.Create]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "erreur interne lors de la création du commentaire"})
		}
		return
	}
	c.JSON(http.StatusCreated, dto.SingleReviewCommentResponse{Data: *created})
}

// @Summary Lister les commentaires d'une review
// @Description Lecture publique, du plus ancien au plus récent (id croissant à date égale). Count est le nombre de commentaires de la page ; data est un tableau vide si aucun résultat.
// @Tags reviews
// @Produce json
// @Param agentId path string true "UUID non nul de l'agent"
// @Param reviewId path string true "UUID non nul de la review"
// @Param limit query int false "Nombre maximum de résultats" default(20) minimum(1) maximum(100)
// @Param offset query int false "Décalage pour la pagination" default(0) minimum(0)
// @Success 200 {object} dto.ReviewCommentListResponse
// @Failure 400 {object} dto.ErrorResponse
// @Failure 404 {object} dto.ErrorResponse
// @Failure 500 {object} dto.ErrorResponse
// @Router /agents/{agentId}/reviews/{reviewId}/comments [get]
func (h *ReviewCommentHandler) List(c *gin.Context) {
	agentID, ok := parseUUIDParam(c, "agentId", "l'identifiant de l'agent n'est pas un UUID valide")
	if !ok {
		return
	}
	reviewID, ok := parseUUIDParam(c, "reviewId", "l'identifiant de la review n'est pas un UUID valide")
	if !ok {
		return
	}
	if agentID == uuid.Nil || reviewID == uuid.Nil {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "les identifiants doivent être des UUID non nuls"})
		return
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if err != nil || limit < 1 || limit > 100 {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "le paramètre limit doit être un entier entre 1 et 100"})
		return
	}
	offset, err := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if err != nil || offset < 0 {
		c.JSON(http.StatusBadRequest, dto.ErrorResponse{Error: "le paramètre offset doit être un entier positif ou nul"})
		return
	}
	res, err := h.reviewCommentService.List(c.Request.Context(), agentID, reviewID, limit, offset)
	if err != nil {
		if errors.Is(err, service.ErrReviewNotFound) {
			c.JSON(http.StatusNotFound, dto.ErrorResponse{Error: "review non trouvée"})
		} else {
			log.Printf("ERROR [ReviewCommentHandler.List]: %v", err)
			c.JSON(http.StatusInternalServerError, dto.ErrorResponse{Error: "erreur interne lors de la récupération des commentaires"})
		}
		return
	}
	c.JSON(http.StatusOK, res)
}
