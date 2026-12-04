package service_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"marketplace/internal/dto"
	"marketplace/internal/model"
	"marketplace/internal/repository"
	"marketplace/internal/service"
)

type mockReviewRepository struct {
	agentExistsFn func(ctx context.Context, agentID uuid.UUID) (bool, error)
	listFn        func(ctx context.Context, agentID uuid.UUID) ([]model.AgentReview, error)
	createFn      func(ctx context.Context, r *model.AgentReview) (*model.AgentReview, error)
	getByIDFn     func(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error)
	updateFn      func(ctx context.Context, reviewID uuid.UUID, stars *int16, comment *string) (*model.AgentReview, error)
	deleteFn      func(ctx context.Context, reviewID uuid.UUID) error
}

func (m *mockReviewRepository) AgentExists(ctx context.Context, agentID uuid.UUID) (bool, error) {
	return m.agentExistsFn(ctx, agentID)
}
func (m *mockReviewRepository) ListByAgent(ctx context.Context, agentID uuid.UUID) ([]model.AgentReview, error) {
	return m.listFn(ctx, agentID)
}
func (m *mockReviewRepository) Create(ctx context.Context, r *model.AgentReview) (*model.AgentReview, error) {
	return m.createFn(ctx, r)
}
func (m *mockReviewRepository) GetByID(ctx context.Context, agentID, reviewID uuid.UUID) (*model.AgentReview, error) {
	return m.getByIDFn(ctx, agentID, reviewID)
}
func (m *mockReviewRepository) Update(ctx context.Context, reviewID uuid.UUID, stars *int16, comment *string) (*model.AgentReview, error) {
	return m.updateFn(ctx, reviewID, stars, comment)
}
func (m *mockReviewRepository) Delete(ctx context.Context, reviewID uuid.UUID) error {
	return m.deleteFn(ctx, reviewID)
}

func agentExists(exists bool) func(context.Context, uuid.UUID) (bool, error) {
	return func(context.Context, uuid.UUID) (bool, error) { return exists, nil }
}

func TestReviewService_List(t *testing.T) {
	ctx := context.Background()
	agentID := uuid.New()

	t.Run("Succès - moyenne arrondie au dixième", func(t *testing.T) {
		repo := &mockReviewRepository{
			agentExistsFn: agentExists(true),
			listFn: func(context.Context, uuid.UUID) ([]model.AgentReview, error) {
				return []model.AgentReview{{Stars: 5}, {Stars: 4}, {Stars: 4}}, nil
			},
		}

		res, err := service.NewReviewService(repo).List(ctx, agentID)
		require.NoError(t, err)
		assert.Equal(t, 3, res.Count)
		require.NotNil(t, res.AverageStars)
		assert.Equal(t, 4.3, *res.AverageStars)
	})

	t.Run("Succès - aucune review : moyenne nulle", func(t *testing.T) {
		repo := &mockReviewRepository{
			agentExistsFn: agentExists(true),
			listFn:        func(context.Context, uuid.UUID) ([]model.AgentReview, error) { return []model.AgentReview{}, nil },
		}

		res, err := service.NewReviewService(repo).List(ctx, agentID)
		require.NoError(t, err)
		assert.Equal(t, 0, res.Count)
		assert.Nil(t, res.AverageStars)
	})

	t.Run("Erreur - agent inconnu", func(t *testing.T) {
		repo := &mockReviewRepository{agentExistsFn: agentExists(false)}
		_, err := service.NewReviewService(repo).List(ctx, agentID)
		assert.ErrorIs(t, err, service.ErrAgentNotFound)
	})
}

func TestReviewService_Create(t *testing.T) {
	ctx := context.Background()
	agentID, userID := uuid.New(), uuid.New()

	t.Run("Succès - commentaire nettoyé, utilisateur du JWT", func(t *testing.T) {
		comment := "  super agent  "
		repo := &mockReviewRepository{
			agentExistsFn: agentExists(true),
			createFn: func(_ context.Context, r *model.AgentReview) (*model.AgentReview, error) {
				assert.Equal(t, userID, r.UserID)
				assert.Equal(t, agentID, r.AgentID)
				assert.Equal(t, int16(4), r.Stars)
				require.NotNil(t, r.Comment)
				assert.Equal(t, "super agent", *r.Comment)
				r.ID = uuid.New()
				return r, nil
			},
		}

		created, err := service.NewReviewService(repo).Create(ctx, agentID, userID,
			dto.CreateReviewRequest{Stars: 4, Comment: &comment})
		require.NoError(t, err)
		assert.NotEqual(t, uuid.Nil, created.ID)
	})

	t.Run("Succès - commentaire vide enregistré comme NULL", func(t *testing.T) {
		empty := "   "
		repo := &mockReviewRepository{
			agentExistsFn: agentExists(true),
			createFn: func(_ context.Context, r *model.AgentReview) (*model.AgentReview, error) {
				assert.Nil(t, r.Comment)
				return r, nil
			},
		}
		_, err := service.NewReviewService(repo).Create(ctx, agentID, userID, dto.CreateReviewRequest{Stars: 3, Comment: &empty})
		require.NoError(t, err)
	})

	t.Run("Erreur - agent inconnu", func(t *testing.T) {
		repo := &mockReviewRepository{agentExistsFn: agentExists(false)}
		_, err := service.NewReviewService(repo).Create(ctx, agentID, userID, dto.CreateReviewRequest{Stars: 3})
		assert.ErrorIs(t, err, service.ErrAgentNotFound)
	})

	t.Run("Erreur - review déjà publiée", func(t *testing.T) {
		repo := &mockReviewRepository{
			agentExistsFn: agentExists(true),
			createFn: func(context.Context, *model.AgentReview) (*model.AgentReview, error) {
				return nil, repository.ErrReviewAlreadyExists
			},
		}
		_, err := service.NewReviewService(repo).Create(ctx, agentID, userID, dto.CreateReviewRequest{Stars: 3})
		assert.ErrorIs(t, err, service.ErrReviewAlreadyExists)
	})
}

func TestReviewService_UpdateDelete(t *testing.T) {
	ctx := context.Background()
	agentID, reviewID, ownerID := uuid.New(), uuid.New(), uuid.New()
	stars := int16(5)

	owned := func(context.Context, uuid.UUID, uuid.UUID) (*model.AgentReview, error) {
		return &model.AgentReview{ID: reviewID, AgentID: agentID, UserID: ownerID, Stars: 3}, nil
	}

	t.Run("Update - succès pour l'auteur", func(t *testing.T) {
		comment := " mis à jour "
		repo := &mockReviewRepository{
			getByIDFn: owned,
			updateFn: func(_ context.Context, id uuid.UUID, s *int16, c *string) (*model.AgentReview, error) {
				assert.Equal(t, reviewID, id)
				assert.Equal(t, &stars, s)
				require.NotNil(t, c)
				assert.Equal(t, "mis à jour", *c)
				return &model.AgentReview{ID: id, Stars: *s, Comment: c}, nil
			},
		}

		updated, err := service.NewReviewService(repo).Update(ctx, agentID, reviewID, ownerID,
			dto.UpdateReviewRequest{Stars: &stars, Comment: &comment})
		require.NoError(t, err)
		assert.Equal(t, int16(5), updated.Stars)
	})

	t.Run("Update - corps vide refusé", func(t *testing.T) {
		_, err := service.NewReviewService(&mockReviewRepository{}).Update(ctx, agentID, reviewID, ownerID, dto.UpdateReviewRequest{})
		assert.ErrorIs(t, err, service.ErrNothingToUpdate)
	})

	t.Run("Update - 403 si autre utilisateur", func(t *testing.T) {
		repo := &mockReviewRepository{getByIDFn: owned}
		_, err := service.NewReviewService(repo).Update(ctx, agentID, reviewID, uuid.New(), dto.UpdateReviewRequest{Stars: &stars})
		assert.ErrorIs(t, err, service.ErrReviewForbidden)
	})

	t.Run("Update - review inconnue", func(t *testing.T) {
		repo := &mockReviewRepository{
			getByIDFn: func(context.Context, uuid.UUID, uuid.UUID) (*model.AgentReview, error) { return nil, nil },
		}
		_, err := service.NewReviewService(repo).Update(ctx, agentID, reviewID, ownerID, dto.UpdateReviewRequest{Stars: &stars})
		assert.ErrorIs(t, err, service.ErrReviewNotFound)
	})

	t.Run("Delete - succès pour l'auteur", func(t *testing.T) {
		deleted := false
		repo := &mockReviewRepository{
			getByIDFn: owned,
			deleteFn: func(_ context.Context, id uuid.UUID) error {
				deleted = id == reviewID
				return nil
			},
		}
		require.NoError(t, service.NewReviewService(repo).Delete(ctx, agentID, reviewID, ownerID))
		assert.True(t, deleted)
	})

	t.Run("Delete - 403 si autre utilisateur, rien supprimé", func(t *testing.T) {
		repo := &mockReviewRepository{
			getByIDFn: owned,
			deleteFn: func(context.Context, uuid.UUID) error {
				t.Fatal("ne doit pas supprimer la review d'un autre utilisateur")
				return nil
			},
		}
		err := service.NewReviewService(repo).Delete(ctx, agentID, reviewID, uuid.New())
		assert.ErrorIs(t, err, service.ErrReviewForbidden)
	})
}
