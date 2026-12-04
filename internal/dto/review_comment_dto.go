package dto

import "marketplace/internal/model"

type CreateReviewCommentRequest struct {
	Content string `json:"content" binding:"required,max=2000" minLength:"1" maxLength:"2000"`
}

type SingleReviewCommentResponse struct {
	Data model.ReviewComment `json:"data"`
}

// ReviewCommentListResponse contient la page demandée. Count est la taille de cette page.
type ReviewCommentListResponse struct {
	Count int                   `json:"count"`
	Data  []model.ReviewComment `json:"data"`
}
