package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"marketplace/internal/model"
)

type packageRepositoryImpl struct {
	db *pgxpool.Pool
}

func NewPackageRepository(db *pgxpool.Pool) PackageRepository {
	return &packageRepositoryImpl{db: db}
}

func (r *packageRepositoryImpl) GetAgentIDByName(ctx context.Context, name string) (*uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM agent WHERE name = $1;`, name).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("packageRepository.GetAgentIDByName: %w", err)
	}
	return &id, nil
}

func (r *packageRepositoryImpl) ListVersions(ctx context.Context, agentID uuid.UUID) ([]model.AgentVersion, error) {
	query := `
		SELECT ` + versionColumns + `
		FROM agent_version
		WHERE agent_id = $1
		ORDER BY published_at DESC;
	`

	rows, err := r.db.Query(ctx, query, agentID)
	if err != nil {
		return nil, fmt.Errorf("packageRepository.ListVersions: %w", err)
	}
	defer rows.Close()

	versions := make([]model.AgentVersion, 0)
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, fmt.Errorf("packageRepository.ListVersions scan: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("packageRepository.ListVersions: %w", err)
	}

	return versions, nil
}

func (r *packageRepositoryImpl) GetLatestVersions(ctx context.Context, names []string) (map[string]model.AgentVersion, error) {
	result := make(map[string]model.AgentVersion, len(names))
	if len(names) == 0 {
		return result, nil
	}

	query := `
		SELECT a.name, v.*
		FROM agent a
		JOIN LATERAL (
			SELECT ` + versionColumns + `
			FROM agent_version av
			WHERE av.agent_id = a.id
			ORDER BY av.is_stable DESC, av.published_at DESC
			LIMIT 1
		) v ON true
		WHERE a.name = ANY($1);
	`

	rows, err := r.db.Query(ctx, query, names)
	if err != nil {
		return nil, fmt.Errorf("packageRepository.GetLatestVersions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var name string
		v, err := scanVersion(prefixedScanner{row: rows, prefix: []any{&name}})
		if err != nil {
			return nil, fmt.Errorf("packageRepository.GetLatestVersions scan: %w", err)
		}
		result[name] = v
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("packageRepository.GetLatestVersions: %w", err)
	}

	return result, nil
}

func (r *packageRepositoryImpl) FindVersionRef(ctx context.Context, name, version string) (*VersionRef, error) {
	query := `
		SELECT a.id, v.id
		FROM agent a
		LEFT JOIN agent_version v ON v.agent_id = a.id AND v.version = $2
		WHERE a.name = $1;
	`

	var ref VersionRef
	err := r.db.QueryRow(ctx, query, name, version).Scan(&ref.AgentID, &ref.VersionID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("packageRepository.FindVersionRef: %w", err)
	}
	return &ref, nil
}

func (r *packageRepositoryImpl) InsertDownloadEvent(ctx context.Context, e model.DownloadEvent) error {
	query := `
		INSERT INTO download_event (agent_id, version_id, event_type, anonymous_id, user_id, source)
		VALUES ($1, $2, $3, $4, $5, $6);
	`

	_, err := r.db.Exec(ctx, query, e.AgentID, e.VersionID, e.EventType, e.AnonymousID, e.UserID, e.Source)
	if err != nil {
		return fmt.Errorf("packageRepository.InsertDownloadEvent: %w", err)
	}
	return nil
}

// prefixedScanner lit d'abord des colonnes supplémentaires (prefix) avant de laisser
// scanVersion lire les colonnes de agent_version.
type prefixedScanner struct {
	row    rowScanner
	prefix []any
}

func (p prefixedScanner) Scan(dest ...any) error {
	return p.row.Scan(append(append([]any{}, p.prefix...), dest...)...)
}
