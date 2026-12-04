package dto

import (
	"encoding/json"
	"time"

	"marketplace/internal/model"
)

// PackageVersionsResponse est la réponse de GET /packages/{name}/versions.
type PackageVersionsResponse struct {
	Name  string               `json:"name"`
	Count int                  `json:"count"`
	Data  []model.AgentVersion `json:"data"`
}

// InstalledPackage décrit un package installé localement par la CLI.
type InstalledPackage struct {
	Name    string `json:"name" binding:"required,max=255" example:"odin-crawler"`
	Version string `json:"version" binding:"required,max=64" example:"1.0.0"`
}

// CheckUpdatesRequest est le corps de POST /packages/check-updates.
type CheckUpdatesRequest struct {
	Packages []InstalledPackage `json:"packages" binding:"required,max=200,dive"`
}

// PackageUpdate décrit une mise à jour disponible pour un package installé.
type PackageUpdate struct {
	Name           string  `json:"name" example:"odin-crawler"`
	CurrentVersion string  `json:"current_version" example:"1.0.0"`
	LatestVersion  string  `json:"latest_version" example:"1.2.0"`
	IsStable       bool    `json:"is_stable"`
	Changelog      *string `json:"changelog,omitempty"`
}

// CheckUpdatesResponse est la réponse de POST /packages/check-updates.
// NotFound liste les packages envoyés qui n'existent plus (ou pas) sur la marketplace.
type CheckUpdatesResponse struct {
	Count    int             `json:"count"`
	Updates  []PackageUpdate `json:"updates"`
	NotFound []string        `json:"not_found"`
}

// UninstallTelemetryRequest est le corps de POST /packages/{name}/uninstall-telemetry.
type UninstallTelemetryRequest struct {
	Version     string  `json:"version" binding:"required,max=64" example:"1.0.0"`
	AnonymousID *string `json:"anonymous_id" binding:"omitempty,max=255" example:"5b1f0c4e-cli-install-id"`
}

// DoctorDatabaseStatus décrit l'état de la base vu par l'API.
type DoctorDatabaseStatus struct {
	Status    string `json:"status" example:"up"`
	LatencyMs int64  `json:"latency_ms" example:"12"`
}

// DoctorStatusResponse est la réponse de GET /system/doctor-status (commande `odin doctor`).
type DoctorStatusResponse struct {
	Status     string               `json:"status" example:"ok"`
	APIVersion string               `json:"api_version" example:"1.0"`
	Database   DoctorDatabaseStatus `json:"database"`
	ServerTime time.Time            `json:"server_time"`
}

// DownloadResponse est la réponse de GET /packages/{name}/{version}/download.
// La CLI télécharge l'archive depuis download_url puis vérifie qu'elle correspond à sha256.
type DownloadResponse struct {
	Name        string `json:"name" example:"odin-crawler"`
	Version     string `json:"version" example:"1.2.0"`
	DownloadURL string `json:"download_url" example:"https://github.com/odin/odin-crawler/archive/3f5c78e0b1d2a4c6e8f0a1b3c5d7e9f1a2b4c6d8.tar.gz"`
	// Subdir est le dossier de l'agent dans l'archive ; absent = racine.
	Subdir       *string         `json:"subdir,omitempty" example:"agents/doc-sync"`
	Sha256       string          `json:"sha256" example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	SizeBytes    *int64          `json:"size_bytes,omitempty" example:"48213"`
	ReviewStatus string          `json:"review_status" example:"published"`
	ManifestTOML *string         `json:"manifest_toml,omitempty"`
	ManifestJSON json.RawMessage `json:"manifest_json,omitempty" swaggertype:"object"`
}

// PublishRequest est le corps de POST /packages/publish.
// L'archive est référencée par un commit précis (40 caractères hexadécimaux) : une branche ou
// un tag pourraient être modifiés après publication. sha256 est calculé par la CLI sur l'archive
// du commit.
type PublishRequest struct {
	Name         string          `json:"name" binding:"required,max=255" example:"odin-crawler"`
	Version      string          `json:"version" binding:"required,max=64" example:"1.2.0"`
	RepoURL      string          `json:"repo_url" binding:"required,max=500" example:"https://github.com/odin/odin-crawler"`
	CommitSHA    string          `json:"commit_sha" binding:"required" example:"3f5c78e0b1d2a4c6e8f0a1b3c5d7e9f1a2b4c6d8"`
	Sha256       string          `json:"sha256" binding:"required" example:"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"`
	SizeBytes    *int64          `json:"size_bytes" binding:"omitempty,min=0" example:"48213"`
	IsStable     *bool           `json:"is_stable" example:"true"`
	Changelog    *string         `json:"changelog" binding:"omitempty,max=20000" example:"Corrige le crawler sur les sites lents."`
	ManifestTOML *string         `json:"manifest_toml" binding:"omitempty,max=100000"`
	ManifestJSON json.RawMessage `json:"manifest_json" swaggertype:"object"`
	// Subdir est le dossier de l'agent dans le repo, pour un agent hébergé dans un monorepo
	// (chemin relatif, sans ".."). Absent = l'agent est à la racine du repo.
	Subdir *string `json:"subdir" binding:"omitempty,max=255" example:"agents/doc-sync"`
}

// PublishSecurityStatus indique si l'analyse de sécurité a pu être demandée.
// status : "submitted" (demandée), "unavailable" (service injoignable, à relancer)
// ou "skipped" (SECURITY_API_URL non configurée).
type PublishSecurityStatus struct {
	Status  string `json:"status" example:"submitted"`
	Message string `json:"message" example:"analyse de sécurité demandée"`
}

// PublishResponse est la réponse de POST /packages/publish.
type PublishResponse struct {
	Data     model.AgentVersion    `json:"data"`
	Security PublishSecurityStatus `json:"security"`
}
