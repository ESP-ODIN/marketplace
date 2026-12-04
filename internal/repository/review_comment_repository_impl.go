package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"marketplace/internal/model"
)

type reviewCommentRepositoryImpl struct{ db *pgxpool.Pool }

func NewReviewCommentRepository(db *pgxpool.Pool) ReviewCommentRepository {
	return &reviewCommentRepositoryImpl{db: db}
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
	// L'id départage les commentaires créés au même instant pour stabiliser la pagination.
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
