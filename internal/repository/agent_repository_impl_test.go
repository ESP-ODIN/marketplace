package repository_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/model"
	"marketplace/internal/repository"
)

type fakeRowScanner struct {
	values []any
}

func (f fakeRowScanner) Scan(dest ...any) error {
	for i := range dest {
		switch d := dest[i].(type) {
		case *uuid.UUID:
			*d = f.values[i].(uuid.UUID)
		case *string:
			*d = f.values[i].(string)
		case **string:
			if f.values[i] != nil {
				s := f.values[i].(string)
				*d = &s
			}
		case *bool:
			*d = f.values[i].(bool)
		case *int:
			*d = f.values[i].(int)
		case **float64:
			if f.values[i] != nil {
				v := f.values[i].(float64)
				*d = &v
			}
		case **int64:
			if f.values[i] != nil {
				n := f.values[i].(int64)
				*d = &n
			}
		case *[]string:
			if f.values[i] != nil {
				*d = f.values[i].([]string)
			}
		case *[]byte:
			if f.values[i] != nil {
				*d = f.values[i].([]byte)
			}
		case *time.Time:
			*d = f.values[i].(time.Time)
		}
	}
	return nil
}

func TestScanAgent_ReadsDetailsAndMetadata(t *testing.T) {
	id := uuid.New()
	creatorID := uuid.New()
	now := time.Now().UTC()
	runtimeVer := "5.4.0"
	desc := "Description de test"
	avgRating := 4.7
	version := "1.2.0"
	sizeBytes := int64(20480)
	perms := []byte(`{"network":true,"filesystem":"read-only"}`)

	scanner := fakeRowScanner{
		values: []any{
			id,
			"odin-reviewer",
			creatorID,
			"devtools",
			"workflow",
			"typescript",
			runtimeVer,
			desc,
			nil,
			true,
			true,
			"published",
			4250,
			42,
			avgRating,
			15,
			[]string{"ci", "review"},
			version,
			sizeBytes,
			perms,
			now,
			now,
		},
	}

	got, err := repository.ScanAgentForTest(scanner)
	require.NoError(t, err)
	assert.Equal(t, id, got.ID)
	assert.Equal(t, "odin-reviewer", got.Name)
	require.NotNil(t, got.RuntimeVersion)
	assert.Equal(t, "5.4.0", *got.RuntimeVersion)
	assert.True(t, got.IsOfficialPick)
	assert.True(t, got.Secure)
	assert.Equal(t, "published", got.PublicationStatus)
	assert.Equal(t, 4250, got.DownloadsCount)
	assert.Equal(t, 42, got.LikesCount)
	require.NotNil(t, got.AverageRating)
	assert.Equal(t, 4.7, *got.AverageRating)
	assert.Equal(t, 15, got.RatingsCount)
	assert.Equal(t, []string{"ci", "review"}, got.Tags)
	require.NotNil(t, got.Version)
	assert.Equal(t, "1.2.0", *got.Version)
	require.NotNil(t, got.SizeBytes)
	assert.Equal(t, int64(20480), *got.SizeBytes)
	assert.JSONEq(t, `{"network":true,"filesystem":"read-only"}`, string(json.RawMessage(got.Permissions)))
}

func TestAgentRepository_Integration(t *testing.T) {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		t.Skip("DATABASE_URL non définie, skip du test d'intégration repository")
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dbURL)
	require.NoError(t, err)
	defer pool.Close()

	repo := repository.NewAgentRepository(pool)

	t.Run("Search", func(t *testing.T) {
		agents, err := repo.Search(ctx, "a")
		assert.NoError(t, err)
		assert.NotNil(t, agents)
	})

	t.Run("GetVersionByName - Inexistant", func(t *testing.T) {
		agent, ver, err := repo.GetVersionByName(ctx, "non-existent-agent-xyz-404", "latest")
		assert.NoError(t, err)
		assert.Nil(t, agent)
		assert.Nil(t, ver)
	})

	t.Run("GetByID - is_official_pick et downloads_count", func(t *testing.T) {
		creatorID := uuid.New()

		created, err := repo.Create(ctx, &model.Agent{
			Name:      "test-getbyid-" + uuid.NewString()[:8],
			CreatorID: creatorID,
			Category:  "test",
			AgentType: "tool",
			Runtime:   "go",
		})
		require.NoError(t, err)
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM agent WHERE id = $1`, created.ID)
		})

		_, err = pool.Exec(ctx,
			`UPDATE agent SET is_official_pick = true, downloads_count = 1337 WHERE id = $1`,
			created.ID,
		)
		require.NoError(t, err)

		fetched, err := repo.GetByID(ctx, created.ID)
		require.NoError(t, err)
		require.NotNil(t, fetched)
		assert.True(t, fetched.IsOfficialPick)
		assert.Equal(t, 1337, fetched.DownloadsCount)
	})
}
