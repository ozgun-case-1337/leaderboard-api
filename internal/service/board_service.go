package service

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/store"
)

// BoardService handles business logic for leaderboard boards.
type BoardService struct {
	repo store.BoardStore
}

// NewBoardService creates a new BoardService.
func NewBoardService(repo store.BoardStore) *BoardService {
	return &BoardService{repo: repo}
}

// CreateBoardInput holds the input for creating a board.
type CreateBoardInput struct {
	Name        string
	Description string
	Schedule    *domain.Schedule
}

// CreateBoard creates a new leaderboard board.
func (s *BoardService) CreateBoard(ctx context.Context, input CreateBoardInput) (*domain.Board, error) {
	if input.Name == "" {
		return nil, domain.ErrInvalidArgument
	}
	if input.Schedule != nil {
		if input.Schedule.Type != domain.ScheduleTypeInterval {
			return nil, domain.ErrInvalidSchedule
		}
		if input.Schedule.IntervalSeconds <= 0 {
			return nil, domain.ErrInvalidSchedule
		}
	}

	now := time.Now().UTC()
	board := &domain.Board{
		ID:          uuid.NewString(),
		Name:        input.Name,
		Description: input.Description,
		CreatedAt:   now,
		Schedule:    input.Schedule,
	}

	if input.Schedule != nil {
		nextReset := now.Add(time.Duration(input.Schedule.IntervalSeconds) * time.Second)
		board.NextResetAt = &nextReset
	}

	if err := s.repo.Create(ctx, board); err != nil {
		return nil, err
	}
	return board, nil
}

// ListBoards returns all boards.
func (s *BoardService) ListBoards(ctx context.Context) ([]*domain.Board, error) {
	return s.repo.List(ctx)
}

// GetBoard returns a board by ID.
func (s *BoardService) GetBoard(ctx context.Context, boardID string) (*domain.Board, error) {
	return s.repo.GetByID(ctx, boardID)
}
