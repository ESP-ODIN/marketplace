package model

import (
	"time"

	"github.com/google/uuid"
)

// AgentReview reflète la table agent_review : une seule review par utilisateur et par agent
// (clé primaire user_id, agent_id), identifiée par un id stable pour les routes {reviewId}.
type AgentReview struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	AgentID   uuid.UUID `json:"agent_id"`
	Stars     int16     `json:"stars"`
	Comment   *string   `json:"comment,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
