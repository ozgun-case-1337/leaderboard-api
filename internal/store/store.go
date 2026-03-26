package store

import (
	"context"
	"time"

	"github.com/leaderboard/api/internal/domain"
)

// ScoreEntry holds a user ID and their Redis composite score.
type ScoreEntry struct {
	UserID string
	Score  float64
}

// BoardStore is the persistence contract for leaderboard boards.
type BoardStore interface {
	Create(ctx context.Context, board *domain.Board) error
	GetByID(ctx context.Context, id string) (*domain.Board, error)
	List(ctx context.Context) ([]*domain.Board, error)
	UpdateNextResetAt(ctx context.Context, boardID string, t time.Time) error
	ListDueForReset(ctx context.Context, now time.Time) ([]*domain.Board, error)
	EarliestNextReset(ctx context.Context) (*time.Time, error)
}

type ScoreStore interface {
	Upsert(ctx context.Context, boardID, userID string, score int64) error
	DeleteByBoard(ctx context.Context, boardID string) error
}

type ScoreCacheStore interface {
	Set(ctx context.Context, boardID, userID string, score float64) error
	TopN(ctx context.Context, boardID string, n int) ([]ScoreEntry, error)
	Rank(ctx context.Context, boardID, userID string) (int64, float64, error)
	RangeByRank(ctx context.Context, boardID string, start, stop int64) ([]ScoreEntry, error)
	DeleteBoard(ctx context.Context, boardID string) error
}
