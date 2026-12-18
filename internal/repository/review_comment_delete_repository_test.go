package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type commentDeleteTx struct {
	commentUpdateTx
	exec func(string, ...any) (pgconn.CommandTag, error)
}

func (t commentDeleteTx) Exec(_ context.Context, query string, args ...any) (pgconn.CommandTag, error) {
	return t.exec(query, args...)
}

func TestReviewCommentRepository_Delete(t *testing.T) {
	agentID, reviewID, commentID, authorID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	failure := errors.New("database failure")
	for _, tc := range []struct {
		name                                               string
		beginErr, lockErr, deleteErr, commitErr, wantErr   error
		forbidden, noRows                                  bool
		wantLocks, wantDeletes, wantCommits, wantRollbacks int
	}{
		{name: "succes", wantLocks: 1, wantDeletes: 1, wantCommits: 1, wantRollbacks: 1},
		{name: "begin erreur", beginErr: failure, wantErr: failure},
		{name: "chemin absent", lockErr: pgx.ErrNoRows, wantErr: ErrReviewCommentNotFound, wantLocks: 1, wantRollbacks: 1},
		{name: "lecture erreur", lockErr: failure, wantErr: failure, wantLocks: 1, wantRollbacks: 1},
		{name: "autre auteur", forbidden: true, wantErr: ErrReviewCommentForbidden, wantLocks: 1, wantRollbacks: 1},
		{name: "delete sans ligne", noRows: true, wantErr: ErrReviewCommentNotFound, wantLocks: 1, wantDeletes: 1, wantRollbacks: 1},
		{name: "delete erreur", deleteErr: failure, wantErr: failure, wantLocks: 1, wantDeletes: 1, wantRollbacks: 1},
		{name: "commit erreur", commitErr: failure, wantErr: failure, wantLocks: 1, wantDeletes: 1, wantCommits: 1, wantRollbacks: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			locks, deletes, commits, rollbacks := 0, 0, 0, 0
			locked, pending := false, false
			comments := map[uuid.UUID]bool{commentID: true, uuid.New(): true}
			var events []string
			tx := commentDeleteTx{
				commentUpdateTx: commentUpdateTx{
					query: func(query string, args ...any) pgx.Row {
						locks++
						events = append(events, "lock")
						assert.Equal(t, "SELECT c.author_id FROM agent_review r JOIN review_comment c ON c.review_id = r.id WHERE r.agent_id = $1 AND r.id = $2 AND c.id = $3 FOR UPDATE OF r, c;", strings.Join(strings.Fields(query), " "))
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
					},
					commit: func() error {
						commits++
						events = append(events, "commit")
						require.True(t, locked)
						require.True(t, pending)
						if tc.commitErr != nil {
							return tc.commitErr
						}
						delete(comments, commentID)
						pending = false
						return nil
					},
					rollback: func() error { rollbacks++; events = append(events, "rollback"); pending = false; return nil },
				},
				exec: func(query string, args ...any) (pgconn.CommandTag, error) {
					deletes++
					events = append(events, "delete")
					require.True(t, locked)
					require.False(t, tc.forbidden)
					assert.Zero(t, commits)
					assert.Zero(t, rollbacks)
					assert.Equal(t, "DELETE FROM review_comment WHERE id = $1 AND review_id = $2 AND author_id = $3;", strings.Join(strings.Fields(query), " "))
					assert.Equal(t, []any{commentID, reviewID, authorID}, args)
					if tc.deleteErr != nil {
						return pgconn.CommandTag{}, tc.deleteErr
					}
					if tc.noRows {
						return pgconn.NewCommandTag("DELETE 0"), nil
					}
					pending = true
					return pgconn.NewCommandTag("DELETE 1"), nil
				},
			}
			repo := &reviewCommentRepositoryImpl{db: commentUpdateDB{tx: tx, err: tc.beginErr}}
			err := repo.Delete(context.Background(), agentID, reviewID, commentID, authorID)
			if tc.wantErr != nil {
				assert.ErrorIs(t, err, tc.wantErr)
				assert.Len(t, comments, 2)
			} else {
				require.NoError(t, err)
				assert.NotContains(t, comments, commentID)
				assert.Len(t, comments, 1)
				assert.Equal(t, []string{"lock", "delete", "commit", "rollback"}, events)
			}
			assert.False(t, pending)
			assert.Equal(t, tc.wantLocks, locks)
			assert.Equal(t, tc.wantDeletes, deletes)
			assert.Equal(t, tc.wantCommits, commits)
			assert.Equal(t, tc.wantRollbacks, rollbacks)
		})
	}
}
