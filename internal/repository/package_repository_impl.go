package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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

func (r *packageRepositoryImpl) GetAgentRefByName(ctx context.Context, name string) (*AgentRef, error) {
	var ref AgentRef
	err := r.db.QueryRow(ctx, `SELECT id, creator_id FROM agent WHERE name = $1;`, name).Scan(&ref.ID, &ref.CreatorID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("packageRepository.GetAgentRefByName: %w", err)
	}
	return &ref, nil
}

func (r *packageRepositoryImpl) ResolveVersion(ctx context.Context, name, version string) (*uuid.UUID, *model.AgentVersion, error) {
	agentID, err := r.GetAgentIDByName(ctx, name)
	if err != nil || agentID == nil {
		return nil, nil, err
	}

	var query string
	args := []any{*agentID}
	if version == "latest" {
		query = `
			SELECT ` + versionColumns + `
			FROM agent_version
			WHERE agent_id = $1
			ORDER BY is_stable DESC, published_at DESC
			LIMIT 1;
		`
	} else {
		query = `
			SELECT ` + versionColumns + `
			FROM agent_version
			WHERE agent_id = $1 AND version = $2;
		`
		args = append(args, version)
	}

	v, err := scanVersion(r.db.QueryRow(ctx, query, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return agentID, nil, nil
		}
		return nil, nil, fmt.Errorf("packageRepository.ResolveVersion: %w", err)
	}
	return agentID, &v, nil
}

func (r *packageRepositoryImpl) RecordDownload(ctx context.Context, e model.DownloadEvent) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("packageRepository.RecordDownload begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // sans effet après un Commit réussi

	_, err = tx.Exec(ctx, `
		INSERT INTO download_event (agent_id, version_id, event_type, anonymous_id, user_id, source)
		VALUES ($1, $2, $3, $4, $5, $6);
	`, e.AgentID, e.VersionID, e.EventType, e.AnonymousID, e.UserID, e.Source)
	if err != nil {
		return fmt.Errorf("packageRepository.RecordDownload insert: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE agent SET downloads_count = downloads_count + 1 WHERE id = $1;`, e.AgentID)
	if err != nil {
		return fmt.Errorf("packageRepository.RecordDownload update: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("packageRepository.RecordDownload commit: %w", err)
	}
	return nil
}

func (r *packageRepositoryImpl) InsertVersion(ctx context.Context, v *model.AgentVersion) (*model.AgentVersion, error) {
	query := `
		INSERT INTO agent_version (
			agent_id, version, sha256, manifest_toml, manifest_json, changelog,
			is_stable, review_status, size_bytes, repo_link, subdir
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING ` + versionColumns + `;
	`

	// manifest_json est NULL quand il n'est pas fourni (et non la chaîne "null").
	var manifest any
	if len(v.ManifestJSON) > 0 {
		manifest = string(v.ManifestJSON)
	}

	created, err := scanVersion(r.db.QueryRow(ctx, query,
		v.AgentID, v.Version, v.Sha256, v.ManifestTOML, manifest, v.Changelog,
		v.IsStable, v.ReviewStatus, v.SizeBytes, v.RepoLink, v.Subdir,
	))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrVersionAlreadyExists
		}
		return nil, fmt.Errorf("packageRepository.InsertVersion: %w", err)
	}
	return &created, nil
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
