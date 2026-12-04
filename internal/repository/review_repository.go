package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

// ErrReviewAlreadyExists : l'utilisateur a déjà noté cet agent (clé primaire user_id, agent_id, code 23505).
// Un agent_id inconnu (clé étrangère, code 23503) renvoie ErrAgentNotFound, déclarée dans
// agent_save_repository.go.
var ErrReviewAlreadyExists = errors.New("review already exists")

// ReviewRepository regroupe les accès à la table agent_review.
type ReviewRepository interface {
	AgentExists(ctx context.Context, agentID uuid.UUID) (bool, error)
	ListByAgent(ctx context.Context, agentID uuid.UUID) ([]model.AgentReview, error)
	Create(ctx context.Context, r *model.AgentReview) (*model.AgentReview, error)
	// GetByID renvoie nil si la review n'existe pas pour cet agent.
	GetByID(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error)
	// Update ne modifie que les champs non nil. Un commentaire vide efface le commentaire.
	Update(ctx context.Context, reviewID uuid.UUID, stars *int16, comment *string) (*model.AgentReview, error)
	Delete(ctx context.Context, reviewID uuid.UUID) error
}
