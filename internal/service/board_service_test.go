package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/service"
)

// --- Mock BoardStore ---

type mockBoardStore struct {
	boards   map[string]*domain.Board
	createFn func(*domain.Board) error
}

func newMockBoardStore() *mockBoardStore {
	return &mockBoardStore{boards: make(map[string]*domain.Board)}
}

func (m *mockBoardStore) Create(ctx context.Context, board *domain.Board) error {
	if m.createFn != nil {
		return m.createFn(board)
	}
	for _, b := range m.boards {
		if b.Name == board.Name {
			return domain.ErrBoardExists
		}
	}
	m.boards[board.ID] = board
	return nil
}

func (m *mockBoardStore) GetByID(ctx context.Context, id string) (*domain.Board, error) {
	b, ok := m.boards[id]
	if !ok {
		return nil, domain.ErrBoardNotFound
	}
	return b, nil
}

func (m *mockBoardStore) List(ctx context.Context) ([]*domain.Board, error) {
	boards := make([]*domain.Board, 0, len(m.boards))
	for _, b := range m.boards {
		boards = append(boards, b)
	}
	return boards, nil
}

func (m *mockBoardStore) UpdateNextResetAt(ctx context.Context, boardID string, t time.Time) error {
	b, ok := m.boards[boardID]
	if !ok {
		return domain.ErrBoardNotFound
	}
	b.NextResetAt = &t
	return nil
}

func (m *mockBoardStore) ListDueForReset(ctx context.Context, now time.Time) ([]*domain.Board, error) {
	var due []*domain.Board
	for _, b := range m.boards {
		if b.NextResetAt != nil && b.NextResetAt.Before(now) {
			due = append(due, b)
		}
	}
	return due, nil
}

func (m *mockBoardStore) EarliestNextReset(ctx context.Context) (*time.Time, error) {
	var earliest *time.Time
	for _, b := range m.boards {
		if b.NextResetAt == nil {
			continue
		}
		if earliest == nil || b.NextResetAt.Before(*earliest) {
			t := *b.NextResetAt
			earliest = &t
		}
	}
	return earliest, nil
}

// --- Tests ---

func TestCreateBoard_Success(t *testing.T) {
	repo := newMockBoardStore()
	svc := service.NewBoardService(repo)

	board, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{
		Name:        "Test Board",
		Description: "A test",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if board.ID == "" {
		t.Error("expected non-empty board ID")
	}
	if board.Name != "Test Board" {
		t.Errorf("expected name 'Test Board', got %q", board.Name)
	}
	if board.Schedule != nil {
		t.Error("expected nil schedule")
	}
	if board.NextResetAt != nil {
		t.Error("expected nil NextResetAt when no schedule")
	}
}

func TestCreateBoard_WithSchedule_SetsNextResetAt(t *testing.T) {
	repo := newMockBoardStore()
	svc := service.NewBoardService(repo)

	board, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{
		Name: "Scheduled Board",
		Schedule: &domain.Schedule{
			Type:            domain.ScheduleTypeInterval,
			IntervalSeconds: 3600,
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if board.NextResetAt == nil {
		t.Error("expected NextResetAt to be set when schedule is set")
	}
}

func TestCreateBoard_EmptyName_Error(t *testing.T) {
	repo := newMockBoardStore()
	svc := service.NewBoardService(repo)

	_, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{Name: ""})
	if !errors.Is(err, domain.ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument, got %v", err)
	}
}

func TestCreateBoard_InvalidSchedule_ZeroInterval(t *testing.T) {
	repo := newMockBoardStore()
	svc := service.NewBoardService(repo)

	_, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{
		Name: "Board",
		Schedule: &domain.Schedule{
			Type:            domain.ScheduleTypeInterval,
			IntervalSeconds: 0,
		},
	})
	if !errors.Is(err, domain.ErrInvalidSchedule) {
		t.Errorf("expected ErrInvalidSchedule, got %v", err)
	}
}

func TestCreateBoard_DuplicateName_Error(t *testing.T) {
	repo := newMockBoardStore()
	svc := service.NewBoardService(repo)

	_, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{Name: "Dup"})
	if err != nil {
		t.Fatalf("first create failed: %v", err)
	}

	_, err = svc.CreateBoard(context.Background(), service.CreateBoardInput{Name: "Dup"})
	if !errors.Is(err, domain.ErrBoardExists) {
		t.Errorf("expected ErrBoardExists, got %v", err)
	}
}
