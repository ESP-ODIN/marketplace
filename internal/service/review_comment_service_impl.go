package service

import (
	"context"

	"github.com/google/uuid"
	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

type reviewCommentServiceImpl struct {
	repo    repository.ReviewCommentRepository
	reviews repository.ReviewRepository
}

func NewReviewCommentService(repo repository.ReviewCommentRepository, reviews repository.ReviewRepository) ReviewCommentService {
	return &reviewCommentServiceImpl{repo: repo, reviews: reviews}
}

func (s *reviewCommentServiceImpl) List(ctx context.Context, agentID, reviewID uuid.UUID, limit, offset int) (*dto.ReviewCommentListResponse, error) {
	// GetByID filtre déjà sur les deux identifiants, comme les routes reviews.
	review, err := s.reviews.GetByID(ctx, agentID, reviewID)
	if err != nil {
		return nil, err
	}
	if review == nil {
		return nil, ErrReviewNotFound
	}
	comments, err := s.repo.ListByReview(ctx, reviewID, limit, offset)
	if err != nil {
		return nil, err
	}
	if comments == nil {
		comments = make([]model.ReviewComment, 0)
	}
	return &dto.ReviewCommentListResponse{Count: len(comments), Data: comments}, nil
}
