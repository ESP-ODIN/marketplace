package service

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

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

func (s *reviewCommentServiceImpl) Delete(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID) error {
	err := s.repo.Delete(ctx, agentID, reviewID, commentID, authorID)
	switch {
	case errors.Is(err, repository.ErrReviewCommentNotFound):
		return ErrReviewCommentNotFound
	case errors.Is(err, repository.ErrReviewCommentForbidden):
		return ErrReviewCommentForbidden
	}
	return err
}

func (s *reviewCommentServiceImpl) Update(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID, req dto.UpdateReviewCommentRequest) (*model.ReviewComment, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" || utf8.RuneCountInString(req.Content) > 2000 || strings.ContainsRune(content, '\x00') {
		return nil, ErrInvalidReviewCommentContent
	}
	updated, err := s.repo.Update(ctx, agentID, reviewID, commentID, authorID, content)
	switch {
	case errors.Is(err, repository.ErrReviewCommentNotFound):
		return nil, ErrReviewCommentNotFound
	case errors.Is(err, repository.ErrReviewCommentForbidden):
		return nil, ErrReviewCommentForbidden
	}
	return updated, err
}

func (s *reviewCommentServiceImpl) Create(ctx context.Context, agentID, reviewID, authorID uuid.UUID, req dto.CreateReviewCommentRequest) (*model.ReviewComment, error) {
	content := strings.TrimSpace(req.Content)
	if content == "" || utf8.RuneCountInString(req.Content) > 2000 || strings.ContainsRune(content, '\x00') {
		return nil, ErrInvalidReviewCommentContent
	}
	review, err := s.reviews.GetByID(ctx, agentID, reviewID)
	if err != nil {
		return nil, err
	}
	if review == nil {
		return nil, ErrReviewNotFound
	}
	created, err := s.repo.Create(ctx, &model.ReviewComment{ReviewID: reviewID, AuthorID: authorID, Content: content})
	if errors.Is(err, repository.ErrReviewCommentReviewNotFound) {
		return nil, ErrReviewNotFound
	}
	return created, err
}

func (s *reviewCommentServiceImpl) List(ctx context.Context, agentID, reviewID uuid.UUID, limit, offset int) (*dto.ReviewCommentListResponse, error) {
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
