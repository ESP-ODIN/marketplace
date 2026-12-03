package repository

import (
	"context"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

// VersionRef identifie un agent et, si elle existe, une de ses versions.
// VersionID vaut nil quand l'agent existe mais pas la version demandée.
type VersionRef struct {
	AgentID   uuid.UUID
	VersionID *uuid.UUID
}

// PackageRepository regroupe les accès BD des routes /packages utilisées par la CLI.
type PackageRepository interface {
	// GetAgentIDByName renvoie nil si aucun agent ne porte ce nom.
	GetAgentIDByName(ctx context.Context, name string) (*uuid.UUID, error)
	// ListVersions renvoie les versions d'un agent, de la plus récente à la plus ancienne.
	ListVersions(ctx context.Context, agentID uuid.UUID) ([]model.AgentVersion, error)
	// GetLatestVersions renvoie, pour chaque nom connu, la version "latest" (même règle que
	// GET /packages/{name}/latest : stable d'abord, puis la plus récente). Les noms inconnus
	// sont absents de la map.
	GetLatestVersions(ctx context.Context, names []string) (map[string]model.AgentVersion, error)
	// FindVersionRef renvoie nil si l'agent n'existe pas.
	FindVersionRef(ctx context.Context, name, version string) (*VersionRef, error)
	InsertDownloadEvent(ctx context.Context, e model.DownloadEvent) error
}
