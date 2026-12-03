package service

import (
	"context"
	"errors"
	"math"
	"strings"

	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

type reviewServiceImpl struct {
	repo repository.ReviewRepository
}

func NewReviewService(repo repository.ReviewRepository) ReviewService {
	return &reviewServiceImpl{repo: repo}
}

func (s *reviewServiceImpl) List(ctx context.Context, agentID uuid.UUID) (*dto.ReviewListResponse, error) {
	exists, err := s.repo.AgentExists(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrAgentNotFound
	}

	reviews, err := s.repo.ListByAgent(ctx, agentID)
	if err != nil {
		return nil, err
	}

	res := &dto.ReviewListResponse{Count: len(reviews), Data: reviews}
	if len(reviews) > 0 {
		total := 0
		for _, rv := range reviews {
			total += int(rv.Stars)
		}
		avg := math.Round(float64(total)/float64(len(reviews))*10) / 10
		res.AverageStars = &avg
	}
	return res, nil
}

func (s *reviewServiceImpl) Create(ctx context.Context, agentID, userID uuid.UUID, req dto.CreateReviewRequest) (*model.AgentReview, error) {
	exists, err := s.repo.AgentExists(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrAgentNotFound
	}

	created, err := s.repo.Create(ctx, &model.AgentReview{
		UserID:  userID,
		AgentID: agentID,
		Stars:   req.Stars,
		Comment: normalizeComment(req.Comment),
	})
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrReviewAlreadyExists):
			return nil, ErrReviewAlreadyExists
		case errors.Is(err, repository.ErrAgentNotFound):
			return nil, ErrAgentNotFound
		}
		return nil, err
	}
	return created, nil
}

func (s *reviewServiceImpl) Update(ctx context.Context, agentID, reviewID, userID uuid.UUID, req dto.UpdateReviewRequest) (*model.AgentReview, error) {
	if req.Stars == nil && req.Comment == nil {
		return nil, ErrNothingToUpdate
	}

	if _, err := s.getOwnedReview(ctx, agentID, reviewID, userID); err != nil {
		return nil, err
	}

	var comment *string
	if req.Comment != nil {
		trimmed := strings.TrimSpace(*req.Comment)
		comment = &trimmed // "" efface le commentaire
	}

	updated, err := s.repo.Update(ctx, reviewID, req.Stars, comment)
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, ErrReviewNotFound // supprimée entre la lecture et la mise à jour
	}
	return updated, nil
}

func (s *reviewServiceImpl) Delete(ctx context.Context, agentID, reviewID, userID uuid.UUID) error {
	if _, err := s.getOwnedReview(ctx, agentID, reviewID, userID); err != nil {
		return err
	}
	return s.repo.Delete(ctx, reviewID)
}

// getOwnedReview vérifie que la review existe pour cet agent et appartient à userID.
func (s *reviewServiceImpl) getOwnedReview(ctx context.Context, agentID, reviewID, userID uuid.UUID) (*model.AgentReview, error) {
	rv, err := s.repo.GetByID(ctx, agentID, reviewID)
	if err != nil {
		return nil, err
	}
	if rv == nil {
		return nil, ErrReviewNotFound
	}
	if rv.UserID != userID {
		return nil, ErrReviewForbidden
	}
	return rv, nil
}

// normalizeComment supprime les espaces autour du commentaire et remplace un commentaire vide par nil.
func normalizeComment(c *string) *string {
	if c == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*c)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}
