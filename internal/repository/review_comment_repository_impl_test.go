package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/model"
)

type commentUpdateDB struct {
	reviewCommentDB
	tx  pgx.Tx
	err error
}

func (d commentUpdateDB) Begin(context.Context) (pgx.Tx, error) { return d.tx, d.err }

type commentUpdateTx struct {
	pgx.Tx
	query    func(string, ...any) pgx.Row
	commit   func() error
	rollback func() error
}

func (t commentUpdateTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	return t.query(query, args...)
}
func (t commentUpdateTx) Commit(context.Context) error   { return t.commit() }
func (t commentUpdateTx) Rollback(context.Context) error { return t.rollback() }

type commentUpdateRow func(...any) error

func (r commentUpdateRow) Scan(dest ...any) error { return r(dest...) }

func TestReviewCommentRepository_Update(t *testing.T) {
	agentID, reviewID, commentID, authorID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	failure := errors.New("database failure")
	for _, tc := range []struct {
		name                                             string
		beginErr, lockErr, updateErr, commitErr, wantErr error
		forbidden                                        bool
		wantQueries, wantCommits, wantRollbacks          int
	}{
		{name: "succes", wantQueries: 2, wantCommits: 1, wantRollbacks: 1},
		{name: "begin erreur", beginErr: failure, wantErr: failure},
		{name: "chemin absent ou modifie avant verrou", lockErr: pgx.ErrNoRows, wantErr: ErrReviewCommentNotFound, wantQueries: 1, wantRollbacks: 1},
		{name: "lecture erreur", lockErr: failure, wantErr: failure, wantQueries: 1, wantRollbacks: 1},
		{name: "auteur different sous verrou", forbidden: true, wantErr: ErrReviewCommentForbidden, wantQueries: 1, wantRollbacks: 1},
		{name: "update sans ligne", updateErr: pgx.ErrNoRows, wantErr: ErrReviewCommentNotFound, wantQueries: 2, wantRollbacks: 1},
		{name: "update erreur", updateErr: failure, wantErr: failure, wantQueries: 2, wantRollbacks: 1},
		{name: "commit erreur", commitErr: failure, wantErr: failure, wantQueries: 2, wantCommits: 1, wantRollbacks: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queries, commits, rollbacks := 0, 0, 0
			locked := false
			createdAt := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
			want := model.ReviewComment{ID: commentID, ReviewID: reviewID, AuthorID: authorID, Content: "Modifie", CreatedAt: createdAt, UpdatedAt: createdAt.Add(time.Hour)}
			tx := commentUpdateTx{
				query: func(query string, args ...any) pgx.Row {
					queries++
					assert.Zero(t, commits)
					assert.Zero(t, rollbacks)
					query = strings.Join(strings.Fields(query), " ")
					if queries == 1 {
						assert.Contains(t, query, "JOIN review_comment c ON c.review_id = r.id")
						assert.Contains(t, query, "WHERE r.agent_id = $1 AND r.id = $2 AND c.id = $3 FOR UPDATE OF r, c")
						assert.Equal(t, []any{agentID, reviewID, commentID}, args)
						return commentUpdateRow(func(dest ...any) error {
							if tc.lockErr != nil {
								return tc.lockErr
							}
							locked = true
							owner := authorID
							if tc.forbidden {
								owner = uuid.New()
							}
							*dest[0].(*uuid.UUID) = owner
							return nil
						})
					}
					require.True(t, locked, "aucune écriture avant acquisition des verrous")
					require.False(t, tc.forbidden, "aucune écriture pour un autre auteur")
					assert.Contains(t, query, "SET content = $4, updated_at = clock_timestamp() WHERE")
					assert.Contains(t, query, "WHERE id = $1 AND review_id = $2 AND author_id = $3")
					assert.Contains(t, query, "RETURNING id, review_id, author_id, content, created_at, updated_at")
					assert.Equal(t, []any{commentID, reviewID, authorID, "Modifie"}, args)
					return commentUpdateRow(func(dest ...any) error {
						if tc.updateErr != nil {
							return tc.updateErr
						}
						*dest[0].(*uuid.UUID) = want.ID
						*dest[1].(*uuid.UUID) = want.ReviewID
						*dest[2].(*uuid.UUID) = want.AuthorID
						*dest[3].(*string) = want.Content
						*dest[4].(*time.Time) = want.CreatedAt
						*dest[5].(*time.Time) = want.UpdatedAt
						return nil
					})
				},
				commit:   func() error { commits++; assert.True(t, locked); assert.Equal(t, 2, queries); return tc.commitErr },
				rollback: func() error { rollbacks++; return nil },
			}
			repo := &reviewCommentRepositoryImpl{db: commentUpdateDB{tx: tx, err: tc.beginErr}}
			got, err := repo.Update(context.Background(), agentID, reviewID, commentID, authorID, "Modifie")
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Nil(t, got)
			} else {
				require.NoError(t, err)
				assert.Equal(t, &want, got)
			}
			assert.Equal(t, tc.wantQueries, queries)
			assert.Equal(t, tc.wantCommits, commits)
			assert.Equal(t, tc.wantRollbacks, rollbacks)
		})
	}
}
