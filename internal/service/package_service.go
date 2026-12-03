package service

import (
	"context"

	"marketplace/internal/dto"
	"marketplace/internal/model"
)

// PackageService regroupe la logique des routes /packages utilisées par la CLI
// (versions, check-updates, uninstall-telemetry).
type PackageService interface {
	ListVersions(ctx context.Context, name string) ([]model.AgentVersion, error)
	CheckUpdates(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error)
	RecordUninstall(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error
}
