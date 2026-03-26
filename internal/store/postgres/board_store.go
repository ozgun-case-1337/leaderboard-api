package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leaderboard/api/internal/domain"
)

// BoardStore implements store.BoardStore using PostgreSQL.
type BoardStore struct {
	pool *pgxpool.Pool
}

// NewBoardStore creates a new BoardStore.
func NewBoardStore(pool *pgxpool.Pool) *BoardStore {
	return &BoardStore{pool: pool}
}

func (s *BoardStore) Create(ctx context.Context, b *domain.Board) error {
	var schedType pgtype.Text
	var intervalSec pgtype.Int4
	var nextResetAt pgtype.Timestamptz

	if b.Schedule != nil {
		schedType = pgtype.Text{String: string(b.Schedule.Type), Valid: true}
		intervalSec = pgtype.Int4{Int32: int32(b.Schedule.IntervalSeconds), Valid: true}
	}
	if b.NextResetAt != nil {
		nextResetAt = pgtype.Timestamptz{Time: *b.NextResetAt, Valid: true}
	}

	tag, err := s.pool.Exec(ctx, `
		INSERT INTO boards (id, name, description, created_at, schedule_type, interval_seconds, next_reset_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (name) DO NOTHING`,
		b.ID, b.Name, b.Description, b.CreatedAt,
		schedType, intervalSec, nextResetAt,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrBoardExists
	}
	return nil
}

func (s *BoardStore) GetByID(ctx context.Context, id string) (*domain.Board, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, name, description, created_at, schedule_type, interval_seconds, next_reset_at
		FROM boards WHERE id = $1`, id)
	return scanBoard(row)
}

func (s *BoardStore) List(ctx context.Context) ([]*domain.Board, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, created_at, schedule_type, interval_seconds, next_reset_at
		FROM boards ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var boards []*domain.Board
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			return nil, err
		}
		boards = append(boards, b)
	}
	return boards, rows.Err()
}

func (s *BoardStore) UpdateNextResetAt(ctx context.Context, boardID string, t time.Time) error {
	_, err := s.pool.Exec(ctx,
		`UPDATE boards SET next_reset_at = $1 WHERE id = $2`, t, boardID)
	return err
}

func (s *BoardStore) ListDueForReset(ctx context.Context, now time.Time) ([]*domain.Board, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, description, created_at, schedule_type, interval_seconds, next_reset_at
		FROM boards
		WHERE next_reset_at IS NOT NULL AND next_reset_at <= $1`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var boards []*domain.Board
	for rows.Next() {
		b, err := scanBoard(rows)
		if err != nil {
			return nil, err
		}
		boards = append(boards, b)
	}
	return boards, rows.Err()
}

func (s *BoardStore) EarliestNextReset(ctx context.Context) (*time.Time, error) {
	var ts pgtype.Timestamptz
	err := s.pool.QueryRow(ctx,
		`SELECT MIN(next_reset_at) FROM boards WHERE next_reset_at IS NOT NULL`).Scan(&ts)
	if err != nil {
		return nil, err
	}
	if !ts.Valid {
		return nil, nil
	}
	t := ts.Time
	return &t, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanBoard(row scanner) (*domain.Board, error) {
	var (
		id, name    string
		description pgtype.Text
		createdAt   time.Time
		schedType   pgtype.Text
		intervalSec pgtype.Int4
		nextResetAt pgtype.Timestamptz
	)
	err := row.Scan(&id, &name, &description, &createdAt, &schedType, &intervalSec, &nextResetAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrBoardNotFound
		}
		return nil, err
	}

	b := &domain.Board{
		ID:        id,
		Name:      name,
		CreatedAt: createdAt,
	}
	if description.Valid {
		b.Description = description.String
	}
	if schedType.Valid && intervalSec.Valid {
		b.Schedule = &domain.Schedule{
			Type:            domain.ScheduleType(schedType.String),
			IntervalSeconds: int(intervalSec.Int32),
		}
	}
	if nextResetAt.Valid {
		t := nextResetAt.Time
		b.NextResetAt = &t
	}
	return b, nil
}
