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

// List godoc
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
