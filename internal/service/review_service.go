package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/model"
)

var (
	ErrAgentNotFound       = errors.New("agent not found")
	ErrReviewNotFound      = errors.New("review not found")
	ErrReviewAlreadyExists = errors.New("review already exists")
	ErrReviewForbidden     = errors.New("review belongs to another user")
	ErrNothingToUpdate     = errors.New("nothing to update")
)

// ReviewService porte les règles métier des reviews :
// une review par utilisateur et par agent, seul l'auteur peut modifier ou supprimer la sienne.
type ReviewService interface {
	List(ctx context.Context, agentID uuid.UUID) (*dto.ReviewListResponse, error)
	Create(ctx context.Context, agentID, userID uuid.UUID, req dto.CreateReviewRequest) (*model.AgentReview, error)
	Update(ctx context.Context, agentID, reviewID, userID uuid.UUID, req dto.UpdateReviewRequest) (*model.AgentReview, error)
	Delete(ctx context.Context, agentID, reviewID, userID uuid.UUID) error
}
