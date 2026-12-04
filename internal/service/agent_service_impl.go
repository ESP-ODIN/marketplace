package service

import (
	"context"

	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

type agentServiceImpl struct {
	repo     repository.AgentRepository
	saveRepo repository.AgentSaveRepository
}

func NewAgentService(repo repository.AgentRepository, saveRepo repository.AgentSaveRepository) AgentService {
	return &agentServiceImpl{repo: repo, saveRepo: saveRepo}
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

func (s *agentServiceImpl) CreateAgent(ctx context.Context, req dto.CreateAgentRequest) (*model.Agent, error) {
	agent := &model.Agent{
		Name:           req.Name,
		CreatorID:      req.CreatorID,
		Category:       req.Category,
		AgentType:      req.AgentType,
		Runtime:        req.Runtime,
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
