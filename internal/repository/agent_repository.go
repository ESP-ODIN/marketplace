package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

var (
	// ErrAgentAlreadyExists : un agent avec ce nom existe déjà (contrainte unique sur lower(name), code PostgreSQL 23505).
	ErrAgentAlreadyExists = errors.New("agent already exists")
)

const (
	LeaderboardSortDownloads = "downloads"
	LeaderboardSortRating    = "rating"
	LeaderboardSortTrending  = "trending"
)

type ListAgentsFilter struct {
	CreatorID          *uuid.UUID
	IncludeUnpublished bool
	Limit              int
	Offset             int
}

type LeaderboardFilter struct {
	Sort       string
	Category   string
	MinReviews int
	Limit      int
}

type AgentRepository interface {
	List(ctx context.Context, filter ListAgentsFilter) ([]model.Agent, error)
	Leaderboard(ctx context.Context, filter LeaderboardFilter) ([]model.Agent, error)
	ExistsByName(ctx context.Context, name string) (bool, error)
	Create(ctx context.Context, a *model.Agent) (*model.Agent, error)
	GetByID(ctx context.Context, id uuid.UUID) (*model.Agent, error)
	GetLatestStableVersion(ctx context.Context, agentID uuid.UUID) (*model.AgentVersion, error)
	Search(ctx context.Context, query string) ([]model.Agent, error)
	GetVersionByName(ctx context.Context, name string, version string) (*model.Agent, *model.AgentVersion, error)
}
