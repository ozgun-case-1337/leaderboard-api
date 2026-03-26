package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/service"
	"github.com/leaderboard/api/internal/store"
)

// --- Shared mock stores (also used by board_test.go) ---

type mockBoardStore struct {
	boards map[string]*domain.Board
}

func newMockBoardStore() *mockBoardStore {
	return &mockBoardStore{boards: make(map[string]*domain.Board)}
}

func (m *mockBoardStore) Create(ctx context.Context, board *domain.Board) error {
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
	return nil, nil
}

func (m *mockBoardStore) EarliestNextReset(ctx context.Context) (*time.Time, error) {
	return nil, nil
}

type mockScorePGStore struct{}

func (m *mockScorePGStore) Upsert(_ context.Context, _, _ string, _ int64) error { return nil }
func (m *mockScorePGStore) DeleteByBoard(_ context.Context, _ string) error      { return nil }

type mockScoreStore struct {
	scores map[string]map[string]float64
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

func (m *mockScoreStore) sortedEntries(boardID string) []store.ScoreEntry {
	board := m.scores[boardID]
	entries := make([]store.ScoreEntry, 0, len(board))
	for uid, score := range board {
		entries = append(entries, store.ScoreEntry{UserID: uid, Score: score})
	}
	for i := 0; i < len(entries); i++ {
		for j := i + 1; j < len(entries); j++ {
			if entries[j].Score < entries[i].Score {
				entries[i], entries[j] = entries[j], entries[i]
			}
		}
	}
	return entries
}

// createBoardViaHTTP is a test helper that creates a board and returns its ID.
func createBoardViaHTTP(t *testing.T, router http.Handler, name string) string {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q}`, name)
	req := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("expected 201 creating board, got %d: %s", rr.Code, rr.Body.String())
	}
	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	return resp["boardId"].(string)
}

// --- Tests ---

func TestSetScore_HTTP_200(t *testing.T) {
	router, _, _ := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "ScoreBoard")

	body := `{"userId":"user1","score":1500}`
	req := httptest.NewRequest(http.MethodPost, "/boards/"+boardID+"/scores", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["score"].(float64) != 1500 {
		t.Errorf("expected score 1500, got %v", resp["score"])
	}
}

func TestSetScore_HTTP_404_BoardNotFound(t *testing.T) {
	router, _, _ := newTestRouter(t)

	body := `{"userId":"user1","score":100}`
	req := httptest.NewRequest(http.MethodPost, "/boards/noboard/scores", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestGetTopN_HTTP_200(t *testing.T) {
	router, _, _ := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "TopNBoard")

	// Add scores
	for _, u := range []struct {
		user  string
		score int
	}{{"alice", 5000}, {"bob", 3000}, {"carol", 1000}} {
		body := fmt.Sprintf(`{"userId":%q,"score":%d}`, u.user, u.score)
		req := httptest.NewRequest(http.MethodPost, "/boards/"+boardID+"/scores", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(httptest.NewRecorder(), req)
	}

	req := httptest.NewRequest(http.MethodGet, "/boards/"+boardID+"/scores?n=3", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var scores []map[string]any
	json.NewDecoder(rr.Body).Decode(&scores)
	if len(scores) != 3 {
		t.Fatalf("expected 3 scores, got %d", len(scores))
	}
	if scores[0]["userId"] != "alice" {
		t.Errorf("expected alice at rank 1, got %v", scores[0]["userId"])
	}
}

func TestGetTopN_HTTP_400_InvalidN(t *testing.T) {
	router, _, _ := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "Board400")

	req := httptest.NewRequest(http.MethodGet, "/boards/"+boardID+"/scores?n=0", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

func TestGetTopN_HTTP_404_BoardNotFound(t *testing.T) {
	router, _, _ := newTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/boards/noboard/scores?n=10", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestGetSurroundings_HTTP_404_UserNotOnBoard(t *testing.T) {
	router, _, _ := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "SurrBoard")

	req := httptest.NewRequest(http.MethodGet, "/boards/"+boardID+"/scores/ghost/surroundings?n=2", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestMockPopulate_HTTP_200(t *testing.T) {
	router, _, _ := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "MockBoard")

	req := httptest.NewRequest(http.MethodPost, "/boards/"+boardID+"/mock?n=20", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	if resp["populated"].(float64) != 20 {
		t.Errorf("expected populated=20, got %v", resp["populated"])
	}
}

func TestGetSurroundings_HTTP_200(t *testing.T) {
	router, boardStore, scoreStore := newTestRouter(t)
	boardID := createBoardViaHTTP(t, router, "SurrBoard2")

	// Use service directly to add scores
	boardSvc := service.NewBoardService(boardStore)
	scoreSvc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)
	_ = boardSvc

	ctx := context.Background()
	for i, score := range []int64{5000, 4000, 3000, 2000, 1000} {
		userID := fmt.Sprintf("user_%d", i+1)
		scoreSvc.SetScore(ctx, boardID, userID, score)
	}

	req := httptest.NewRequest(http.MethodGet, "/boards/"+boardID+"/scores/user_3/surroundings?n=1", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)

	user := resp["user"].(map[string]any)
	if user["score"].(float64) != 3000 {
		t.Errorf("expected user score 3000, got %v", user["score"])
	}
}
