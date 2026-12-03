package service

import (
	"context"
	"strings"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
)

type packageServiceImpl struct {
	repo repository.PackageRepository
}

func NewPackageService(repo repository.PackageRepository) PackageService {
	return &packageServiceImpl{repo: repo}
}

func (s *packageServiceImpl) ListVersions(ctx context.Context, name string) ([]model.AgentVersion, error) {
	agentID, err := s.repo.GetAgentIDByName(ctx, name)
	if err != nil {
		return nil, err
	}
	if agentID == nil {
		return nil, ErrPackageNotFound
	}
	return s.repo.ListVersions(ctx, *agentID)
}

func (s *packageServiceImpl) CheckUpdates(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error) {
	res := &dto.CheckUpdatesResponse{
		Updates:  []dto.PackageUpdate{},
		NotFound: []string{},
	}
	if len(installed) == 0 {
		return res, nil
	}

	names := make([]string, 0, len(installed))
	seen := make(map[string]bool, len(installed))
	for _, p := range installed {
		if !seen[p.Name] {
			seen[p.Name] = true
			names = append(names, p.Name)
		}
	}

	latest, err := s.repo.GetLatestVersions(ctx, names)
	if err != nil {
		return nil, err
	}

	reported := make(map[string]bool, len(installed))
	for _, p := range installed {
		if reported[p.Name] {
			continue
		}
		reported[p.Name] = true

		v, ok := latest[p.Name]
		if !ok {
			res.NotFound = append(res.NotFound, p.Name)
			continue
		}
		if isNewerVersion(v.Version, p.Version) {
			res.Updates = append(res.Updates, dto.PackageUpdate{
				Name:           p.Name,
				CurrentVersion: p.Version,
				LatestVersion:  v.Version,
				IsStable:       v.IsStable,
				Changelog:      v.Changelog,
			})
		}
	}

	res.Count = len(res.Updates)
	return res, nil
}

func (s *packageServiceImpl) RecordUninstall(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error {
	ref, err := s.repo.FindVersionRef(ctx, name, req.Version)
	if err != nil {
		return err
	}
	if ref == nil {
		return ErrPackageNotFound
	}
	if ref.VersionID == nil {
		return ErrVersionNotFound
	}

	var anonymousID *string
	if req.AnonymousID != nil {
		if trimmed := strings.TrimSpace(*req.AnonymousID); trimmed != "" {
			anonymousID = &trimmed
		}
	}

	return s.repo.InsertDownloadEvent(ctx, model.DownloadEvent{
		AgentID:     ref.AgentID,
		VersionID:   *ref.VersionID,
		EventType:   model.DownloadEventUninstall,
		AnonymousID: anonymousID,
		Source:      model.DownloadSourceCLI,
	})
}
