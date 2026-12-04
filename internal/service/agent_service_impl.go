package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"marketplace/internal/client"
	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

const (
	defaultListLimit        = 20
	maxListLimit            = 100
	defaultLeaderboardLimit = 20
	maxLeaderboardLimit     = 50
	minLeaderboardReviews   = 3
)

var agentNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,253}[a-z0-9]$`)

type agentServiceImpl struct {
	repo           repository.AgentRepository
	saveRepo       repository.AgentSaveRepository
	securityClient client.SecurityClient
}

func NewAgentService(repo repository.AgentRepository, saveRepo repository.AgentSaveRepository, securityClient client.SecurityClient) AgentService {
	return &agentServiceImpl{
		repo:           repo,
		saveRepo:       saveRepo,
		securityClient: securityClient,
	}
}

func (s *agentServiceImpl) ListAgents(ctx context.Context, params ListAgentsParams) ([]model.Agent, error) {
	limit := params.Limit
	if limit <= 0 {
		limit = defaultListLimit
	} else if limit > maxListLimit {
		limit = maxListLimit
	}

	offset := params.Offset
	if offset < 0 {
		offset = 0
	}

	includeUnpublished := params.CreatorID != nil &&
		params.RequesterID != nil &&
		*params.CreatorID == *params.RequesterID

	return s.repo.List(ctx, repository.ListAgentsFilter{
		CreatorID:          params.CreatorID,
		IncludeUnpublished: includeUnpublished,
		Limit:              limit,
		Offset:             offset,
	})
}

func (s *agentServiceImpl) CheckAgentName(ctx context.Context, rawName string) (*dto.CheckAgentNameResponse, error) {
	normalized := strings.ToLower(strings.TrimSpace(rawName))
	if !agentNamePattern.MatchString(normalized) {
		return nil, fmt.Errorf("%w: le nom doit contenir entre 3 et 255 caractères alphanumériques en minuscules, tirets ou underscores, sans commencer ni finir par un séparateur", ErrInvalidAgentName)
	}

	exists, err := s.repo.ExistsByName(ctx, normalized)
	if err != nil {
		return nil, err
	}

	return &dto.CheckAgentNameResponse{
		Name:      normalized,
		Available: !exists,
	}, nil
}

func (s *agentServiceImpl) CreateAgent(ctx context.Context, req dto.CreateAgentRequest) (*model.Agent, error) {
	normalized := strings.ToLower(strings.TrimSpace(req.Name))
	if !agentNamePattern.MatchString(normalized) {
		return nil, fmt.Errorf("%w: le nom doit contenir entre 3 et 255 caractères alphanumériques en minuscules, tirets ou underscores", ErrInvalidAgentName)
	}

	agent := &model.Agent{
		Name:           normalized,
		CreatorID:      req.CreatorID,
		Category:       req.Category,
		AgentType:      req.AgentType,
		Runtime:        req.Runtime,
		RuntimeVersion: req.RuntimeVersion,
		Description:    req.Description,
		ReadmeMarkdown: req.ReadmeMarkdown,
	}

	return s.repo.Create(ctx, agent)
}

func (s *agentServiceImpl) GetAgentByID(ctx context.Context, id uuid.UUID) (*model.Agent, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *agentServiceImpl) GetPackageVersion(ctx context.Context, name, version string) (*model.Agent, *model.AgentVersion, error) {
	agent, agentVer, err := s.repo.GetVersionByName(ctx, name, version)
	if err != nil {
		return nil, nil, err
	}

	// L'agent n'existe pas du tout
	if agent == nil {
		return nil, nil, ErrPackageNotFound
	}

	// L'agent existe mais aucune version correspondante
	if agentVer == nil {
		return nil, nil, ErrVersionNotFound
	}

	return agent, agentVer, nil
}

// SearchPackages renvoie une liste vide sans interroger la base si aucun mot-clé n'est fourni.
func (s *agentServiceImpl) SearchPackages(ctx context.Context, query string) ([]model.Agent, error) {
	if query == "" {
		return []model.Agent{}, nil
	}
	return s.repo.Search(ctx, query)
}

func (s *agentServiceImpl) GetSavedAgents(ctx context.Context, userID uuid.UUID) ([]model.Agent, error) {
	return s.saveRepo.ListByUserID(ctx, userID)
}

func (s *agentServiceImpl) SaveAgent(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error) {
	return s.saveRepo.Create(ctx, userID, agentID)
}

func (s *agentServiceImpl) UnsaveAgent(ctx context.Context, userID, agentID uuid.UUID) error {
	return s.saveRepo.Delete(ctx, userID, agentID)
}

func (s *agentServiceImpl) GetAgentSecurity(ctx context.Context, agentID uuid.UUID) (*dto.AgentSecuritySummary, error) {
	agent, err := s.repo.GetByID(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, nil
	}

	summary := &dto.AgentSecuritySummary{
		AgentID: agent.ID,
		Secure:  agent.Secure,
	}

	stableVer, err := s.repo.GetLatestStableVersion(ctx, agent.ID)
	if err != nil {
		return nil, err
	}
	if stableVer == nil {
		return summary, nil
	}

	summary.VersionID = &stableVer.ID
	summary.Version = &stableVer.Version
	summary.ReviewStatus = &stableVer.ReviewStatus
	summary.SecurityRunID = stableVer.SecurityRunID

	if stableVer.SecurityRunID != nil && s.securityClient != nil {
		sec, err := s.securityClient.GetVersionSecurity(ctx, agent.ID, stableVer.ID)
		if err != nil {
			if !errors.Is(err, client.ErrSecurityDisabled) {
				log.Printf("WARN [AgentService.GetAgentSecurity] échec récupération sécurité pour agent %s version %s : %v", agent.ID, stableVer.ID, err)
			}
			return summary, nil
		}
		if sec != nil {
			if sec.Status != "" {
				status := sec.Status
				summary.Status = &status
			}
			summary.RiskLevel = sec.RiskLevel
		}
	}

	return summary, nil
}

func (s *agentServiceImpl) GetLeaderboard(ctx context.Context, params LeaderboardParams) ([]model.Agent, error) {
	sort := strings.ToLower(strings.TrimSpace(params.Sort))
	switch sort {
	case "", repository.LeaderboardSortDownloads:
		sort = repository.LeaderboardSortDownloads
	case repository.LeaderboardSortRating, repository.LeaderboardSortTrending:
	default:
		sort = repository.LeaderboardSortDownloads
	}

	limit := params.Limit
	if limit <= 0 {
		limit = defaultLeaderboardLimit
	} else if limit > maxLeaderboardLimit {
		limit = maxLeaderboardLimit
	}

	return s.repo.Leaderboard(ctx, repository.LeaderboardFilter{
		Sort:       sort,
		Category:   strings.TrimSpace(params.Category),
		MinReviews: minLeaderboardReviews,
		Limit:      limit,
	})
}
