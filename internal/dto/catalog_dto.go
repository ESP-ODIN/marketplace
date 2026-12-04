package dto

import (
	"encoding/json"
	"time"

	"marketplace/internal/model"

	"github.com/google/uuid"
)

type CreateAgentRequest struct {
	Name           string    `json:"name" binding:"required,min=3,max=255"`
	CreatorID      uuid.UUID `json:"-" swaggerignore:"true"`
	Category       string    `json:"category" binding:"required,max=255"`
	AgentType      string    `json:"agent_type" binding:"required,max=255"`
	Runtime        string    `json:"runtime" binding:"required,max=255"`
	RuntimeVersion *string   `json:"runtime_version"`
	Description    *string   `json:"description"`
	ReadmeMarkdown *string   `json:"readme_markdown"`
}

type AgentResponse struct {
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

func ToAgentResponse(a model.Agent) AgentResponse {
	tags := a.Tags
	if tags == nil {
		tags = []string{}
	}

	return AgentResponse{
		ID:                a.ID,
		Name:              a.Name,
		CreatorID:         a.CreatorID,
		Category:          a.Category,
		AgentType:         a.AgentType,
		Runtime:           a.Runtime,
		RuntimeVersion:    a.RuntimeVersion,
		Description:       a.Description,
		ReadmeMarkdown:    a.ReadmeMarkdown,
		IsOfficialPick:    a.IsOfficialPick,
		Secure:            a.Secure,
		PublicationStatus: a.PublicationStatus,
		DownloadsCount:    a.DownloadsCount,
		LikesCount:        a.LikesCount,
		AverageRating:     a.AverageRating,
		RatingsCount:      a.RatingsCount,
		Tags:              tags,
		Version:           a.Version,
		SizeBytes:         a.SizeBytes,
		Permissions:       a.Permissions,
		CreatedAt:         a.CreatedAt,
		UpdatedAt:         a.UpdatedAt,
	}
}

// ToAgentResponseList mappe un slice de model.Agent vers un slice de dto.AgentResponse
func ToAgentResponseList(agents []model.Agent) []AgentResponse {
	res := make([]AgentResponse, len(agents))
	for i, a := range agents {
		res[i] = ToAgentResponse(a)
	}
	return res
}

type ErrorResponse struct {
	Error   string `json:"error" example:"Données invalides"`
	Details string `json:"details,omitempty" example:"Le champ name est obligatoire"`
}

type SingleAgentResponse struct {
	Data AgentResponse `json:"data"`
}

type AgentListResponse struct {
	Data []AgentResponse `json:"data"`
}

type AgentSecuritySummary struct {
	AgentID       uuid.UUID  `json:"agent_id"`
	Secure        bool       `json:"secure"`
	VersionID     *uuid.UUID `json:"version_id,omitempty"`
	Version       *string    `json:"version,omitempty"`
	ReviewStatus  *string    `json:"review_status,omitempty"`
	SecurityRunID *uuid.UUID `json:"security_run_id,omitempty"`
	Status        *string    `json:"status,omitempty"`
	RiskLevel     *string    `json:"risk_level,omitempty"`
}

type AgentSecurityResponse struct {
	Data AgentSecuritySummary `json:"data"`
}

type CheckAgentNameResponse struct {
	Name      string `json:"name" example:"odin-crawler"`
	Available bool   `json:"available" example:"true"`
}
