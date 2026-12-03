package dto

import "marketplace/internal/model"

// CreateReviewRequest est le corps de POST /agents/{agentId}/reviews.
type CreateReviewRequest struct {
	Stars   int16   `json:"stars" binding:"required,min=1,max=5" example:"4"`
	Comment *string `json:"comment" binding:"omitempty,max=5000" example:"Très pratique pour crawler un site."`
}

// UpdateReviewRequest est le corps de PATCH /agents/{agentId}/reviews/{reviewId}.
// Au moins un des deux champs est obligatoire. Un commentaire vide efface le commentaire.
type UpdateReviewRequest struct {
	Stars   *int16  `json:"stars" binding:"omitempty,min=1,max=5" example:"5"`
	Comment *string `json:"comment" binding:"omitempty,max=5000" example:"Encore mieux depuis la 1.2."`
}

// ReviewListResponse est la réponse de GET /agents/{agentId}/reviews.
// AverageStars vaut null quand l'agent n'a encore aucune review.
type ReviewListResponse struct {
	Count        int                 `json:"count"`
	AverageStars *float64            `json:"average_stars" example:"4.5"`
	Data         []model.AgentReview `json:"data"`
}

type SingleReviewResponse struct {
	Data model.AgentReview `json:"data"`
}
