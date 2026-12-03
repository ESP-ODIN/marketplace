package model

import "github.com/google/uuid"

// Valeurs utilisées dans download_event.event_type et download_event.source.
const (
	DownloadEventDownload  = "download"
	DownloadEventUninstall = "uninstall"

	DownloadSourceCLI = "cli"
	DownloadSourceWeb = "web"
)

// DownloadEvent reflète une ligne à insérer dans download_event.
type DownloadEvent struct {
	AgentID     uuid.UUID
	VersionID   uuid.UUID
	EventType   string
	AnonymousID *string
	UserID      *uuid.UUID
	Source      string
}
