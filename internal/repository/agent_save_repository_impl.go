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

type agentSaveRepositoryImpl struct {
	db *pgxpool.Pool
}

func NewAgentSaveRepository(db *pgxpool.Pool) AgentSaveRepository {
	return &agentSaveRepositoryImpl{db: db}
}

func (r *agentSaveRepositoryImpl) Create(ctx context.Context, userID, agentID uuid.UUID) (model.AgentSave, error) {
	var save model.AgentSave
	err := r.db.QueryRow(ctx,
		`INSERT INTO agent_save (user_id, agent_id) VALUES ($1, $2) RETURNING user_id, agent_id, created_at`,
		userID, agentID,
	).Scan(&save.UserID, &save.AgentID, &save.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) {
			switch pgErr.Code {
			case "23505":
				return model.AgentSave{}, ErrAlreadySaved
			case "23503":
				return model.AgentSave{}, ErrAgentNotFound
			}
		}
		return model.AgentSave{}, fmt.Errorf("agentSaveRepository.Create: %w", err)
	}
	return save, nil
}

func (r *agentSaveRepositoryImpl) Delete(ctx context.Context, userID, agentID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM agent_save WHERE user_id = $1 AND agent_id = $2`, userID, agentID)
	if err != nil {
		return fmt.Errorf("agentSaveRepository.Delete: %w", err)
	}
	return nil
}

func (r *agentSaveRepositoryImpl) ListByUserID(ctx context.Context, userID uuid.UUID) ([]model.Agent, error) {
	query := agentSelectFrom + `
		JOIN agent_save s ON s.agent_id = a.id
		WHERE s.user_id = $1
		ORDER BY s.created_at DESC;
	`

	rows, err := r.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("agentSaveRepository.ListByUserID: %w", err)
	}
	defer rows.Close()

	agents := make([]model.Agent, 0)
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, fmt.Errorf("agentSaveRepository.ListByUserID scan: %w", err)
		}
		agents = append(agents, a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("agentSaveRepository.ListByUserID: %w", err)
	}

	return agents, nil
}
