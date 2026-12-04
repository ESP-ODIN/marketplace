package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"marketplace/internal/model"
)

const agentSelectFrom = `
	SELECT
		a.id, a.name, a.creator_id, a.category, a.agent_type, a.runtime, a.runtime_version,
		a.description, a.readme_markdown, a.is_official_pick, a.secure, a.publication_status,
		a.downloads_count,
		COALESCE(r.likes_count, 0) AS likes_count,
		rev.average_rating,
		COALESCE(rev.ratings_count, 0) AS ratings_count,
		COALESCE(t.tags, ARRAY[]::varchar[]) AS tags,
		v.version,
		v.size_bytes,
		v.permissions,
		a.created_at, a.updated_at
	FROM agent a
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS likes_count
		FROM agent_reaction ar
		WHERE ar.agent_id = a.id AND ar.value = 1
	) r ON true
	LEFT JOIN LATERAL (
		SELECT
			ROUND(AVG(rv.stars)::numeric, 1)::float8 AS average_rating,
			COUNT(*)::int AS ratings_count
		FROM agent_review rv
		WHERE rv.agent_id = a.id
	) rev ON true
	LEFT JOIN LATERAL (
		SELECT ARRAY_AGG(at.tag ORDER BY at.tag) AS tags
		FROM agent_tag at
		WHERE at.agent_id = a.id
	) t ON true
	LEFT JOIN LATERAL (
		SELECT
			av.version,
			av.size_bytes,
			av.manifest_json->'permissions' AS permissions
		FROM agent_version av
		WHERE av.agent_id = a.id
		ORDER BY av.is_stable DESC, av.published_at DESC
		LIMIT 1
	) v ON true
`

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAgent(s rowScanner) (model.Agent, error) {
	var a model.Agent
	var rawPerms []byte
	err := s.Scan(
		&a.ID,
		&a.Name,
		&a.CreatorID,
		&a.Category,
		&a.AgentType,
		&a.Runtime,
		&a.RuntimeVersion,
		&a.Description,
		&a.ReadmeMarkdown,
		&a.IsOfficialPick,
		&a.Secure,
		&a.PublicationStatus,
		&a.DownloadsCount,
		&a.LikesCount,
		&a.AverageRating,
		&a.RatingsCount,
		&a.Tags,
		&a.Version,
		&a.SizeBytes,
		&rawPerms,
		&a.CreatedAt,
		&a.UpdatedAt,
	)
	if len(rawPerms) > 0 && string(rawPerms) != "null" {
		a.Permissions = json.RawMessage(rawPerms)
	}
	return a, err
}

// versionColumns liste les colonnes de agent_version dans l'ordre attendu par scanVersion.
const versionColumns = `id, agent_id, version, sha256, manifest_toml, manifest_json, changelog,
	is_stable, security_run_id, review_status, size_bytes, published_at, repo_link, subdir`

// scanVersion lit une ligne agent_version sélectionnée avec versionColumns.
func scanVersion(s rowScanner) (model.AgentVersion, error) {
	var v model.AgentVersion
	var rawManifest []byte
	err := s.Scan(
		&v.ID,
		&v.AgentID,
		&v.Version,
		&v.Sha256,
		&v.ManifestTOML,
		&rawManifest,
		&v.Changelog,
		&v.IsStable,
		&v.SecurityRunID,
		&v.ReviewStatus,
		&v.SizeBytes,
		&v.PublishedAt,
		&v.RepoLink,
		&v.Subdir,
	)
	if len(rawManifest) > 0 && string(rawManifest) != "null" {
		v.ManifestJSON = json.RawMessage(rawManifest)
	}
	return v, err
}

type agentRepositoryImpl struct {
	db *pgxpool.Pool
}

func NewAgentRepository(db *pgxpool.Pool) AgentRepository {
	return &agentRepositoryImpl{db: db}
}

func (r *agentRepositoryImpl) List(ctx context.Context, filter ListAgentsFilter) ([]model.Agent, error) {
	conditions := []string{"a.publication_status <> 'deleted'"}
	args := make([]any, 0, 4)
	argIdx := 1

	if filter.CreatorID != nil {
		conditions = append(conditions, fmt.Sprintf("a.creator_id = $%d", argIdx))
		args = append(args, *filter.CreatorID)
		argIdx++
	}

	if !filter.IncludeUnpublished {
		conditions = append(conditions, "a.publication_status = 'published'")
	}

	query := agentSelectFrom + " WHERE " + strings.Join(conditions, " AND ") + " ORDER BY a.created_at DESC"

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, filter.Limit)
		argIdx++
	}
	if filter.Offset > 0 {
		query += fmt.Sprintf(" OFFSET $%d", argIdx)
		args = append(args, filter.Offset)
	}
	query += ";"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("agentRepository.List: %w", err)
	}
	defer rows.Close()

	agents := make([]model.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, fmt.Errorf("agentRepository.List scan: %w", err)
		}
		agents = append(agents, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentRepository.List: %w", err)
	}

	return agents, nil
}

func (r *agentRepositoryImpl) Leaderboard(ctx context.Context, filter LeaderboardFilter) ([]model.Agent, error) {
	conditions := []string{"a.publication_status = 'published'"}
	args := make([]any, 0, 3)
	argIdx := 1

	if filter.Category != "" {
		conditions = append(conditions, fmt.Sprintf("LOWER(a.category) = LOWER($%d)", argIdx))
		args = append(args, filter.Category)
		argIdx++
	}

	var extraJoin string
	var orderBy string

	switch filter.Sort {
	case LeaderboardSortRating:
		minReviews := filter.MinReviews
		if minReviews < 1 {
			minReviews = 1
		}
		conditions = append(conditions, fmt.Sprintf("COALESCE(rev.ratings_count, 0) >= $%d", argIdx))
		args = append(args, minReviews)
		argIdx++
		orderBy = "rev.average_rating DESC NULLS LAST, rev.ratings_count DESC, a.downloads_count DESC, a.created_at DESC"

	case LeaderboardSortTrending:
		extraJoin = `
	LEFT JOIN LATERAL (
		SELECT COUNT(*)::int AS recent_downloads
		FROM download_event de
		WHERE de.agent_id = a.id
		  AND de.event_type = 'download'
		  AND de.created_at >= (NOW() - INTERVAL '7 days')
	) tr ON true`
		orderBy = "COALESCE(tr.recent_downloads, 0) DESC, a.downloads_count DESC, a.created_at DESC"

	default:
		orderBy = "a.downloads_count DESC, a.created_at DESC"
	}

	query := agentSelectFrom + extraJoin +
		" WHERE " + strings.Join(conditions, " AND ") +
		" ORDER BY " + orderBy

	if filter.Limit > 0 {
		query += fmt.Sprintf(" LIMIT $%d", argIdx)
		args = append(args, filter.Limit)
	}
	query += ";"

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("agentRepository.Leaderboard: %w", err)
	}
	defer rows.Close()

	agents := make([]model.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, fmt.Errorf("agentRepository.Leaderboard scan: %w", err)
		}
		agents = append(agents, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentRepository.Leaderboard: %w", err)
	}

	return agents, nil
}

func (r *agentRepositoryImpl) Create(ctx context.Context, a *model.Agent) (*model.Agent, error) {
	query := `
		INSERT INTO agent (
			name, creator_id, category, agent_type, runtime, runtime_version, description, readme_markdown
		) 
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, is_official_pick, secure, publication_status, downloads_count, created_at, updated_at
	`

	err := r.db.QueryRow(
		ctx,
		query,
		a.Name,
		a.CreatorID,
		a.Category,
		a.AgentType,
		a.Runtime,
		a.RuntimeVersion,
		a.Description,
		a.ReadmeMarkdown,
	).Scan(
		&a.ID,
		&a.IsOfficialPick,
		&a.Secure,
		&a.PublicationStatus,
		&a.DownloadsCount,
		&a.CreatedAt,
		&a.UpdatedAt,
	)

	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrAgentAlreadyExists
		}
		return nil, fmt.Errorf("agentRepository.Create: %w", err)
	}

	a.Tags = []string{}
	return a, nil
}

func (r *agentRepositoryImpl) GetByID(ctx context.Context, id uuid.UUID) (*model.Agent, error) {
	query := agentSelectFrom + ` WHERE a.id = $1;`

	a, err := scanAgent(r.db.QueryRow(ctx, query, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("agentRepository.GetByID: %w", err)
	}

	return &a, nil
}

func (r *agentRepositoryImpl) Search(ctx context.Context, q string) ([]model.Agent, error) {
	searchTerm := "%" + q + "%"
	querySQL := agentSelectFrom + `
		WHERE a.name ILIKE $1 OR a.description ILIKE $1
		ORDER BY a.downloads_count DESC, a.created_at DESC;
	`

	rows, err := r.db.Query(ctx, querySQL, searchTerm)
	if err != nil {
		return nil, fmt.Errorf("agentRepository.Search: %w", err)
	}
	defer rows.Close()

	agents := make([]model.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, fmt.Errorf("agentRepository.Search scan: %w", err)
		}
		agents = append(agents, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentRepository.Search: %w", err)
	}

	return agents, nil
}

func (r *agentRepositoryImpl) GetVersionByName(ctx context.Context, name string, version string) (*model.Agent, *model.AgentVersion, error) {
	agentQuery := agentSelectFrom + ` WHERE a.name = $1;`

	a, err := scanAgent(r.db.QueryRow(ctx, agentQuery, name))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil
		}
		return nil, nil, fmt.Errorf("agentRepository.GetVersionByName (agent): %w", err)
	}

	var versionQuery string
	var args []any

	if version == "" || version == "latest" {
		versionQuery = `
			SELECT ` + versionColumns + `
			FROM agent_version
			WHERE agent_id = $1
			ORDER BY is_stable DESC, published_at DESC
			LIMIT 1;
		`
		args = []any{a.ID}
	} else {
		versionQuery = `
			SELECT ` + versionColumns + `
			FROM agent_version
			WHERE agent_id = $1 AND version = $2;
		`
		args = []any{a.ID, version}
	}

	v, err := scanVersion(r.db.QueryRow(ctx, versionQuery, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &a, nil, nil
		}
		return nil, nil, fmt.Errorf("agentRepository.GetVersionByName (version): %w", err)
	}

	return &a, &v, nil
}

func (r *agentRepositoryImpl) GetLatestStableVersion(ctx context.Context, agentID uuid.UUID) (*model.AgentVersion, error) {
	query := `
		SELECT ` + versionColumns + `
		FROM agent_version
		WHERE agent_id = $1 AND is_stable = true
		ORDER BY published_at DESC
		LIMIT 1;
	`

	v, err := scanVersion(r.db.QueryRow(ctx, query, agentID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("agentRepository.GetLatestStableVersion: %w", err)
	}

	return &v, nil
}

func (r *agentRepositoryImpl) ExistsByName(ctx context.Context, name string) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM agent WHERE LOWER(name) = LOWER($1));`

	var exists bool
	if err := r.db.QueryRow(ctx, query, name).Scan(&exists); err != nil {
		return false, fmt.Errorf("agentRepository.ExistsByName: %w", err)
	}
	return exists, nil
}
