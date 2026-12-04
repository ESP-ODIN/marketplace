package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"marketplace/internal/model"
)

// ErrReviewCommentReviewNotFound indique une review supprimée avant l'insertion.
var ErrReviewCommentReviewNotFound = errors.New("review comment review not found")

type ReviewCommentRepository interface {
	Create(ctx context.Context, comment *model.ReviewComment) (*model.ReviewComment, error)
	ListByReview(ctx context.Context, reviewID uuid.UUID, limit, offset int) ([]model.ReviewComment, error)
}
