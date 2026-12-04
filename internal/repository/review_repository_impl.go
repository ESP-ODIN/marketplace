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

const reviewColumns = `id, user_id, agent_id, stars, comment, created_at, updated_at`

func scanReview(s rowScanner) (model.AgentReview, error) {
	var rv model.AgentReview
	err := s.Scan(
		&rv.ID,
		&rv.UserID,
		&rv.AgentID,
		&rv.Stars,
		&rv.Comment,
		&rv.CreatedAt,
		&rv.UpdatedAt,
	)
	return rv, err
}

type reviewRepositoryImpl struct {
	db *pgxpool.Pool
}

func NewReviewRepository(db *pgxpool.Pool) ReviewRepository {
	return &reviewRepositoryImpl{db: db}
}

func (r *reviewRepositoryImpl) AgentExists(ctx context.Context, agentID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent WHERE id = $1);`, agentID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("reviewRepository.AgentExists: %w", err)
	}
	return exists, nil
}

func (r *reviewRepositoryImpl) ListByAgent(ctx context.Context, agentID uuid.UUID) ([]model.AgentReview, error) {
	query := `
		SELECT ` + reviewColumns + `
		FROM agent_review
		WHERE agent_id = $1
		ORDER BY created_at DESC;
	`

	rows, err := r.db.Query(ctx, query, agentID)
	if err != nil {
		return nil, fmt.Errorf("reviewRepository.ListByAgent: %w", err)
	}
	defer rows.Close()

	reviews := make([]model.AgentReview, 0)
	for rows.Next() {
		rv, err := scanReview(rows)
		if err != nil {
			return nil, fmt.Errorf("reviewRepository.ListByAgent scan: %w", err)
		}
		reviews = append(reviews, rv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reviewRepository.ListByAgent: %w", err)
	}

	return reviews, nil
}

func (r *reviewRepositoryImpl) Create(ctx context.Context, rv *model.AgentReview) (*model.AgentReview, error) {
	query := `
		INSERT INTO agent_review (user_id, agent_id, stars, comment)
		VALUES ($1, $2, $3, $4)
		RETURNING ` + reviewColumns + `;
	`

	created, err := scanReview(r.db.QueryRow(ctx, query, rv.UserID, rv.AgentID, rv.Stars, rv.Comment))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return nil, ErrReviewAlreadyExists
			case "23503":
				return nil, ErrAgentNotFound
			}
		}
		return nil, fmt.Errorf("reviewRepository.Create: %w", err)
	}

	return &created, nil
}

func (r *reviewRepositoryImpl) GetByID(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error) {
	query := `
		SELECT ` + reviewColumns + `
		FROM agent_review
		WHERE id = $1 AND agent_id = $2;
	`

	rv, err := scanReview(r.db.QueryRow(ctx, query, reviewID, agentID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reviewRepository.GetByID: %w", err)
	}

	return &rv, nil
}

func (r *reviewRepositoryImpl) Update(ctx context.Context, reviewID uuid.UUID, stars *int16, comment *string) (*model.AgentReview, error) {
	// $3 indique si le commentaire doit être modifié ; un commentaire vide devient NULL.
	query := `
		UPDATE agent_review
		SET stars      = COALESCE($2, stars),
		    comment    = CASE WHEN $3 THEN NULLIF($4, '') ELSE comment END,
		    updated_at = now()
		WHERE id = $1
		RETURNING ` + reviewColumns + `;
	`

	var newComment string
	if comment != nil {
		newComment = *comment
	}

	rv, err := scanReview(r.db.QueryRow(ctx, query, reviewID, stars, comment != nil, newComment))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("reviewRepository.Update: %w", err)
	}

	return &rv, nil
}

func (r *reviewRepositoryImpl) Delete(ctx context.Context, reviewID uuid.UUID) error {
	if _, err := r.db.Exec(ctx, `DELETE FROM agent_review WHERE id = $1;`, reviewID); err != nil {
		return fmt.Errorf("reviewRepository.Delete: %w", err)
	}
	return nil
}
