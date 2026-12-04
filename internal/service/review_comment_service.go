package service

import (
	"context"

	"github.com/google/uuid"
	"marketplace/internal/dto"
)

type ReviewCommentService interface {
	List(ctx context.Context, agentID, reviewID uuid.UUID, limit, offset int) (*dto.ReviewCommentListResponse, error)
}
