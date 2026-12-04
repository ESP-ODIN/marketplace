package service

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/model"
)

var (
	ErrPackageNotFound  = errors.New("package not found")
	ErrVersionNotFound  = errors.New("version not found")
	ErrInvalidAgentName = errors.New("invalid agent name")
)

type ListAgentsParams struct {
	CreatorID   *uuid.UUID
	RequesterID *uuid.UUID
	Limit       int
	Offset      int
}

type LeaderboardParams struct {
	Sort     string
	Category string
	Limit    int
}

type AgentService interface {
	ListAgents(ctx context.Context, params ListAgentsParams) ([]model.Agent, error)
	GetLeaderboard(ctx context.Context, params LeaderboardParams) ([]model.Agent, error)
	CheckAgentName(ctx context.Context, name string) (*dto.CheckAgentNameResponse, error)
	CreateAgent(ctx context.Context, req dto.CreateAgentRequest) (*model.Agent, error)
	GetAgentByID(ctx context.Context, id uuid.UUID) (*model.Agent, error)
	GetAgentSecurity(ctx context.Context, agentID uuid.UUID) (*dto.AgentSecuritySummary, error)
	SearchPackages(ctx context.Context, query string) ([]model.Agent, error)
	GetPackageVersion(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error)
	GetSavedAgents(ctx context.Context, userID uuid.UUID) ([]model.Agent, error)
	SaveAgent(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error)
	UnsaveAgent(ctx context.Context, userID, agentID uuid.UUID) error
}
