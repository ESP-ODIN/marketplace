package dto

import "marketplace/internal/model"

// ReviewCommentListResponse contient la page demandée. Count est la taille de cette page.
type ReviewCommentListResponse struct {
	Count int                   `json:"count"`
	Data  []model.ReviewComment `json:"data"`
}
