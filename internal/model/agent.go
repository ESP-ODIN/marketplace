package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type Agent struct {
	ID                uuid.UUID       `json:"id"`
	Name              string          `json:"name"`
	CreatorID         uuid.UUID       `json:"creator_id"`
	Category          string          `json:"category"`
	AgentType         string          `json:"agent_type"`
	Runtime           string          `json:"runtime"`
	RuntimeVersion    *string         `json:"runtime_version,omitempty"`
	Description       *string         `json:"description,omitempty"`
	ReadmeMarkdown    *string         `json:"readme_markdown,omitempty"`
	IsOfficialPick    bool            `json:"is_official_pick"`
	Secure            bool            `json:"secure"`
	PublicationStatus string          `json:"publication_status"`
	DownloadsCount    int             `json:"downloads_count"`
	LikesCount        int             `json:"likes_count"`
	AverageRating     *float64        `json:"average_rating,omitempty"`
	RatingsCount      int             `json:"ratings_count"`
	Tags              []string        `json:"tags"`
	Version           *string         `json:"version,omitempty"`
	SizeBytes         *int64          `json:"size_bytes,omitempty"`
	Permissions       json.RawMessage `json:"permissions,omitempty" swaggertype:"object"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}
