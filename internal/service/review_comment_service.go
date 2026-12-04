package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"marketplace/internal/dto"
	"marketplace/internal/model"
)

var ErrInvalidReviewCommentContent = errors.New("invalid review comment content")

type ReviewCommentService interface {
	Create(ctx context.Context, agentID, reviewID, authorID uuid.UUID, req dto.CreateReviewCommentRequest) (*model.ReviewComment, error)
	List(ctx context.Context, agentID, reviewID uuid.UUID, limit, offset int) (*dto.ReviewCommentListResponse, error)
}
