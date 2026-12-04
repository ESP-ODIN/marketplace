package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

var (
	ErrAlreadySaved  = errors.New("agent already saved")
	ErrAgentNotFound = errors.New("agent not found")
)

type AgentSaveRepository interface {
	Create(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error)
	Delete(ctx context.Context, userID, agentID uuid.UUID) error
	ListByUserID(ctx context.Context, userID uuid.UUID) ([]model.Agent, error)
}
