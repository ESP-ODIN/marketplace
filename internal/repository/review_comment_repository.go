package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"marketplace/internal/model"
)

var ErrReviewCommentReviewNotFound = errors.New("review comment review not found")

var (
	ErrReviewCommentNotFound  = errors.New("review comment not found")
	ErrReviewCommentForbidden = errors.New("review comment belongs to another user")
)

type ReviewCommentRepository interface {
	Delete(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID) error
	Update(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID, content string) (*model.ReviewComment, error)
	Create(ctx context.Context, comment *model.ReviewComment) (*model.ReviewComment, error)
	ListByReview(ctx context.Context, reviewID uuid.UUID, limit, offset int) ([]model.ReviewComment, error)
}
