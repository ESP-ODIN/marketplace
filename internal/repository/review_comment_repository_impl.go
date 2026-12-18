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

type reviewCommentDB interface {
	Begin(context.Context) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
}

type reviewCommentRepositoryImpl struct{ db reviewCommentDB }

func NewReviewCommentRepository(db *pgxpool.Pool) ReviewCommentRepository {
	return &reviewCommentRepositoryImpl{db: db}
}

func (r *reviewCommentRepositoryImpl) Update(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID, content string) (*model.ReviewComment, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.Update begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockOwnedReviewComment(ctx, tx, agentID, reviewID, commentID, authorID); err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.Update lock: %w", err)
	}

	var updated model.ReviewComment
	err = tx.QueryRow(ctx, `
		UPDATE review_comment
		SET content = $4, updated_at = clock_timestamp()
		WHERE id = $1 AND review_id = $2 AND author_id = $3
		RETURNING id, review_id, author_id, content, created_at, updated_at;`,
		commentID, reviewID, authorID, content).Scan(
		&updated.ID, &updated.ReviewID, &updated.AuthorID, &updated.Content, &updated.CreatedAt, &updated.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrReviewCommentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.Update: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.Update commit: %w", err)
	}
	return &updated, nil
}

func lockOwnedReviewComment(ctx context.Context, tx pgx.Tx, agentID, reviewID, commentID, authorID uuid.UUID) error {
	var ownerID uuid.UUID
	err := tx.QueryRow(ctx, `
		SELECT c.author_id
		FROM agent_review r
		JOIN review_comment c ON c.review_id = r.id
		WHERE r.agent_id = $1 AND r.id = $2 AND c.id = $3
		FOR UPDATE OF r, c;`, agentID, reviewID, commentID).Scan(&ownerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReviewCommentNotFound
	}
	if err != nil {
		return err
	}
	if ownerID != authorID {
		return ErrReviewCommentForbidden
	}
	return nil
}

func (r *reviewCommentRepositoryImpl) Delete(ctx context.Context, agentID, reviewID, commentID, authorID uuid.UUID) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("reviewCommentRepository.Delete begin: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockOwnedReviewComment(ctx, tx, agentID, reviewID, commentID, authorID); err != nil {
		return fmt.Errorf("reviewCommentRepository.Delete lock: %w", err)
	}
	result, err := tx.Exec(ctx, `DELETE FROM review_comment WHERE id = $1 AND review_id = $2 AND author_id = $3;`, commentID, reviewID, authorID)
	if err != nil {
		return fmt.Errorf("reviewCommentRepository.Delete: %w", err)
	}
	if result.RowsAffected() == 0 {
		return ErrReviewCommentNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("reviewCommentRepository.Delete commit: %w", err)
	}
	return nil
}

func (r *reviewCommentRepositoryImpl) Create(ctx context.Context, comment *model.ReviewComment) (*model.ReviewComment, error) {
	var created model.ReviewComment
	err := r.db.QueryRow(ctx, `
		INSERT INTO review_comment (review_id, author_id, content)
		VALUES ($1, $2, $3)
		RETURNING id, review_id, author_id, content, created_at, updated_at;`,
		comment.ReviewID, comment.AuthorID, comment.Content).Scan(
		&created.ID, &created.ReviewID, &created.AuthorID, &created.Content, &created.CreatedAt, &created.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return nil, ErrReviewCommentReviewNotFound
		}
		return nil, fmt.Errorf("reviewCommentRepository.Create: %w", err)
	}
	return &created, nil
}

func (r *reviewCommentRepositoryImpl) ListByReview(ctx context.Context, reviewID uuid.UUID, limit, offset int) ([]model.ReviewComment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, review_id, author_id, content, created_at, updated_at
		FROM review_comment
		WHERE review_id = $1
		ORDER BY created_at ASC, id ASC
		LIMIT $2 OFFSET $3;`, reviewID, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.ListByReview: %w", err)
	}
	defer rows.Close()
	comments := make([]model.ReviewComment, 0)
	for rows.Next() {
		var comment model.ReviewComment
		if err := rows.Scan(&comment.ID, &comment.ReviewID, &comment.AuthorID, &comment.Content, &comment.CreatedAt, &comment.UpdatedAt); err != nil {
			return nil, fmt.Errorf("reviewCommentRepository.ListByReview scan: %w", err)
		}
		comments = append(comments, comment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reviewCommentRepository.ListByReview: %w", err)
	}
	return comments, nil
}
