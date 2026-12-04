package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"marketplace/internal/dto"
	"marketplace/internal/model"
)

var (
	ErrVersionAlreadyExists = errors.New("version already exists")
	ErrNotAgentCreator      = errors.New("only the agent creator can publish")
	ErrVersionRejected      = errors.New("version rejected by security review")
	ErrArtifactUnavailable  = errors.New("no archive linked to this version")
)

// PublishValidationError décrit un champ invalide dans une requête de publication.
type PublishValidationError struct {
	Field  string
	Reason string
}

func (e *PublishValidationError) Error() string {
	return fmt.Sprintf("%s : %s", e.Field, e.Reason)
}

// DownloadMeta contient les informations de télémétrie envoyées par la CLI ou le web.
type DownloadMeta struct {
	Source      string  // model.DownloadSourceCLI ou model.DownloadSourceWeb
	AnonymousID *string // identifiant anonyme d'installation, facultatif
}

// PackageService regroupe la logique des routes /packages utilisées par la CLI
// (versions, check-updates, uninstall-telemetry, download, publish).
type PackageService interface {
	ListVersions(ctx context.Context, name string) ([]model.AgentVersion, error)
	CheckUpdates(ctx context.Context, installed []dto.InstalledPackage) (*dto.CheckUpdatesResponse, error)
	RecordUninstall(ctx context.Context, name string, req dto.UninstallTelemetryRequest) error
	Download(ctx context.Context, name, version string, meta DownloadMeta) (*dto.DownloadResponse, error)
	// Publish crée une nouvelle version d'un agent existant pour le compte de userID, puis
	// demande l'analyse de sécurité avec le jeton de l'utilisateur (bearerToken).
	Publish(ctx context.Context, userID uuid.UUID, bearerToken string, req dto.PublishRequest) (*dto.PublishResponse, error)
}
