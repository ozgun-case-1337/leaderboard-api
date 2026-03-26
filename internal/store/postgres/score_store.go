package postgres

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

// ScoreStore implements store.ScoreStore using PostgreSQL.
type ScoreStore struct {
	pool *pgxpool.Pool
}

// NewScoreStore creates a new ScoreStore.
func NewScoreStore(pool *pgxpool.Pool) *ScoreStore {
	return &ScoreStore{pool: pool}
}

func (s *ScoreStore) Upsert(ctx context.Context, boardID, userID string, score int64) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO scores (board_id, user_id, score, updated_at)
		VALUES ($1, $2, $3, NOW())
		ON CONFLICT (board_id, user_id) DO UPDATE
		SET score = EXCLUDED.score, updated_at = NOW()`,
		boardID, userID, score,
	)
	return err
}

func (s *ScoreStore) DeleteByBoard(ctx context.Context, boardID string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM scores WHERE board_id = $1`, boardID)
	return err
}
