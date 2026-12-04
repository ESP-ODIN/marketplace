package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// Valeurs possibles de agent_version.review_status (contrainte agent_version_review_status_check).
const (
	ReviewStatusPending   = "pending_review"
	ReviewStatusPublished = "published"
	ReviewStatusRejected  = "rejected"
)

type AgentVersion struct {
	ID            uuid.UUID       `json:"id"`
	AgentID       uuid.UUID       `json:"agent_id"`
	Version       string          `json:"version"`
	Sha256        string          `json:"sha256"`
	ManifestTOML  *string         `json:"manifest_toml,omitempty"`
	ManifestJSON  json.RawMessage `json:"manifest_json,omitempty" swaggertype:"object"`
	Changelog     *string         `json:"changelog,omitempty"`
	IsStable      bool            `json:"is_stable"`
	SecurityRunID *uuid.UUID      `json:"security_run_id,omitempty"`
	ReviewStatus  string          `json:"review_status"`
	SizeBytes     *int64          `json:"size_bytes,omitempty"`
	PublishedAt   time.Time       `json:"published_at"`
	RepoLink      *string         `json:"repo_link,omitempty"`
	// Subdir est le dossier de l'agent dans l'archive (agent hébergé dans un monorepo), nil = racine.
	Subdir *string `json:"subdir,omitempty" example:"agents/doc-sync"`
}
