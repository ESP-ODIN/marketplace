package repository

import (
	"context"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

type AgentSaveRepository interface {
	ListByUserID(ctx context.Context, userID uuid.UUID) ([]model.Agent, error)
}
