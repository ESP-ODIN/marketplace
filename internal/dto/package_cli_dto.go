package dto

import (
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
