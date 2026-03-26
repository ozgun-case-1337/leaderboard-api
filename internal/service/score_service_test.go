package service_test

import (
	"context"
	"errors"
	"testing"

	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/service"
	"github.com/leaderboard/api/internal/store"
)

// --- Mock ScorePGStore ---

type mockScorePGStore struct{}

func (m *mockScorePGStore) Upsert(_ context.Context, _, _ string, _ int64) error { return nil }
func (m *mockScorePGStore) DeleteByBoard(_ context.Context, _ string) error      { return nil }

// --- Mock ScoreCacheStore ---

type mockScoreStore struct {
	scores map[string]map[string]float64 // boardID -> userID -> score
}

func newMockScoreStore() *mockScoreStore {
	return &mockScoreStore{scores: make(map[string]map[string]float64)}
}

func (m *mockScoreStore) Set(ctx context.Context, boardID, userID string, score float64) error {
	if _, ok := m.scores[boardID]; !ok {
		m.scores[boardID] = make(map[string]float64)
	}
	m.scores[boardID][userID] = score
	return nil
}

func (m *mockScoreStore) TopN(ctx context.Context, boardID string, n int) ([]store.ScoreEntry, error) {
	entries := m.sortedEntries(boardID)
	if n < len(entries) {
		entries = entries[:n]
	}
	return entries, nil
}

func (m *mockScoreStore) Rank(ctx context.Context, boardID, userID string) (int64, float64, error) {
	entries := m.sortedEntries(boardID)
	for i, e := range entries {
		if e.UserID == userID {
			return int64(i), e.Score, nil
		}
	}
	return 0, 0, domain.ErrUserNotOnBoard
}

func (m *mockScoreStore) RangeByRank(ctx context.Context, boardID string, start, stop int64) ([]store.ScoreEntry, error) {
	entries := m.sortedEntries(boardID)
	if start >= int64(len(entries)) {
		return nil, nil
	}
	if stop >= int64(len(entries)) {
		stop = int64(len(entries)) - 1
	}
	return entries[start : stop+1], nil
}

func (m *mockScoreStore) DeleteBoard(ctx context.Context, boardID string) error {
	delete(m.scores, boardID)
	return nil
}

// sortedEntries returns entries sorted by score ascending (most negative first = highest game score).
func (m *mockScoreStore) sortedEntries(boardID string) []store.ScoreEntry {
	board := m.scores[boardID]
	entries := make([]store.ScoreEntry, 0, len(board))
	for uid, score := range board {
		entries = append(entries, store.ScoreEntry{UserID: uid, Score: score})
	}
	// Sort ascending by score (most negative = highest rank)
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].Score < entries[i].Score {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	return entries
}

// --- Helpers ---

func mustCreateBoard(t *testing.T, boardStore *mockBoardStore, name string) *domain.Board {
	t.Helper()
	svc := service.NewBoardService(boardStore)
	b, err := svc.CreateBoard(context.Background(), service.CreateBoardInput{Name: name})
	if err != nil {
		t.Fatalf("failed to create board: %v", err)
	}
	return b
}

// --- Tests ---

func TestSetScore_BoardNotFound(t *testing.T) {
	boardStore := newMockBoardStore()
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	_, err := svc.SetScore(context.Background(), "nonexistent", "user1", 100)
	if !errors.Is(err, domain.ErrBoardNotFound) {
		t.Errorf("expected ErrBoardNotFound, got %v", err)
	}
}

func TestSetScore_Success(t *testing.T) {
	boardStore := newMockBoardStore()
	board := mustCreateBoard(t, boardStore, "Test")
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	score, err := svc.SetScore(context.Background(), board.ID, "user1", 1500)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if score.GameScore != 1500 {
		t.Errorf("expected score 1500, got %d", score.GameScore)
	}
}

func TestGetTopN_InvalidN(t *testing.T) {
	boardStore := newMockBoardStore()
	board := mustCreateBoard(t, boardStore, "Test")
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	_, err := svc.GetTopN(context.Background(), board.ID, 0)
	if !errors.Is(err, domain.ErrInvalidArgument) {
		t.Errorf("expected ErrInvalidArgument for n=0, got %v", err)
	}
}

func TestGetTopN_OrderedByScore(t *testing.T) {
	boardStore := newMockBoardStore()
	board := mustCreateBoard(t, boardStore, "Test")
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	ctx := context.Background()
	svc.SetScore(ctx, board.ID, "user_low", 100)
	svc.SetScore(ctx, board.ID, "user_high", 5000)
	svc.SetScore(ctx, board.ID, "user_mid", 2500)

	scores, err := svc.GetTopN(ctx, board.ID, 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(scores) != 3 {
		t.Fatalf("expected 3 scores, got %d", len(scores))
	}
	if scores[0].GameScore != 5000 {
		t.Errorf("expected rank 1 score=5000, got %d", scores[0].GameScore)
	}
	if scores[1].GameScore != 2500 {
		t.Errorf("expected rank 2 score=2500, got %d", scores[1].GameScore)
	}
	if scores[2].GameScore != 100 {
		t.Errorf("expected rank 3 score=100, got %d", scores[2].GameScore)
	}
}

func TestGetSurroundings_UserNotOnBoard(t *testing.T) {
	boardStore := newMockBoardStore()
	board := mustCreateBoard(t, boardStore, "Test")
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	_, _, _, err := svc.GetSurroundings(context.Background(), board.ID, "ghost_user", 2)
	if !errors.Is(err, domain.ErrUserNotOnBoard) {
		t.Errorf("expected ErrUserNotOnBoard, got %v", err)
	}
}

func TestGetSurroundings_ClampedWindow(t *testing.T) {
	boardStore := newMockBoardStore()
	board := mustCreateBoard(t, boardStore, "Test")
	scoreStore := newMockScoreStore()
	svc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	ctx := context.Background()
	// Add 5 users with scores 5000, 4000, 3000, 2000, 1000
	for i, score := range []int64{5000, 4000, 3000, 2000, 1000} {
		svc.SetScore(ctx, board.ID, "user_"+string(rune('A'+i)), score)
	}

	// Ask for surroundings of rank 1 user (top user) with n=3
	// Should return 0 entries above and up to 3 below
	user, above, below, err := svc.GetSurroundings(ctx, board.ID, "user_A", 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if user.GameScore != 5000 {
		t.Errorf("expected user score 5000, got %d", user.GameScore)
	}
	if len(above) != 0 {
		t.Errorf("expected 0 above for top user, got %d", len(above))
	}
	if len(below) == 0 {
		t.Error("expected entries below for top user")
	}
}
