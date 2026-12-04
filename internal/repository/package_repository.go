package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"marketplace/internal/model"
)

// ErrVersionAlreadyExists : la version existe déjà pour cet agent
// (contrainte agent_version_agent_id_version_key, code 23505). Une version publiée est immuable.
var ErrVersionAlreadyExists = errors.New("version already exists")

// AgentRef contient le minimum pour vérifier qui peut publier sur un agent.
type AgentRef struct {
	ID        uuid.UUID
	CreatorID uuid.UUID
}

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

	// GetAgentRefByName renvoie nil si aucun agent ne porte ce nom.
	GetAgentRefByName(ctx context.Context, name string) (*AgentRef, error)
	// ResolveVersion renvoie (nil, nil) si l'agent n'existe pas et (agentID, nil) si la version
	// n'existe pas. version accepte "latest" (stable d'abord, puis la plus récente).
	ResolveVersion(ctx context.Context, name, version string) (*uuid.UUID, *model.AgentVersion, error)
	// RecordDownload insère l'événement "download" et incrémente agent.downloads_count
	// dans la même transaction.
	RecordDownload(ctx context.Context, e model.DownloadEvent) error
	// InsertVersion crée une version. Renvoie ErrVersionAlreadyExists si elle existe déjà.
	InsertVersion(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error)
}
