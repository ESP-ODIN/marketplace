package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"marketplace/internal/model"
)

type agentSaveRepositoryImpl struct {
	db *pgxpool.Pool
}

func NewAgentSaveRepository(db *pgxpool.Pool) AgentSaveRepository {
	return &agentSaveRepositoryImpl{db: db}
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
