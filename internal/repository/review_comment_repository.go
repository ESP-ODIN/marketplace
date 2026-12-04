package repository

import (
	"context"

	"github.com/google/uuid"
	"marketplace/internal/model"
)

type ReviewCommentRepository interface {
	ListByReview(ctx context.Context, reviewID uuid.UUID, limit, offset int) ([]model.ReviewComment, error)
}
