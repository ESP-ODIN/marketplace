package model

import (
	"time"

	"github.com/google/uuid"
)

type AgentSave struct {
	UserID    uuid.UUID `json:"user_id"`
	AgentID   uuid.UUID `json:"agent_id"`
	CreatedAt time.Time `json:"created_at"`
}
