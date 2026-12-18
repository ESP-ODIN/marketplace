package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"marketplace/internal/dto"
	"marketplace/internal/model"
)

var ErrInvalidReviewCommentContent = errors.New("invalid review comment content")

var (
	ErrReviewCommentNotFound  = errors.New("review comment not found")
	ErrReviewCommentForbidden = errors.New("review comment belongs to another user")
)

type ReviewCommentService interface {
	Delete(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID) error
	Update(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID, req dto.UpdateReviewCommentRequest) (*model.ReviewComment, error)
	Create(ctx context.Context, agentID, reviewID, authorID uuid.UUID, req dto.CreateReviewCommentRequest) (*model.ReviewComment, error)
	List(ctx context.Context, agentID, reviewID uuid.UUID, limit, offset int) (*dto.ReviewCommentListResponse, error)
}
