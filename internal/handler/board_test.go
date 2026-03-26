package handler_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/leaderboard/api/internal/handler"
	"github.com/leaderboard/api/internal/service"
)

func newTestRouter(t *testing.T) (http.Handler, *mockBoardStore, *mockScoreStore) {
	t.Helper()
	boardStore := newMockBoardStore()
	scoreStore := newMockScoreStore()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	boardSvc := service.NewBoardService(boardStore)
	scoreSvc := service.NewScoreService(scoreStore, &mockScorePGStore{}, boardStore)

	bh := handler.NewBoardHandler(boardSvc, logger)
	sh := handler.NewScoreHandler(scoreSvc, logger)

	return handler.NewRouter(bh, sh, logger), boardStore, scoreStore
}

func TestCreateBoard_HTTP_201(t *testing.T) {
	router, _, _ := newTestRouter(t)

	body := `{"name":"Test Board","description":"desc"}`
	req := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&resp); err != nil {
		t.Fatal("failed to decode response:", err)
	}
	if resp["boardId"] == "" {
		t.Error("expected non-empty boardId in response")
	}
	if resp["name"] != "Test Board" {
		t.Errorf("expected name 'Test Board', got %v", resp["name"])
	}
}

func TestCreateBoard_HTTP_400_EmptyName(t *testing.T) {
	router, _, _ := newTestRouter(t)

	body := `{"name":""}`
	req := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

func TestCreateBoard_HTTP_400_InvalidSchedule(t *testing.T) {
	router, _, _ := newTestRouter(t)

	body := `{"name":"Board","schedule":{"type":"interval","intervalSeconds":0}}`
	req := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()

	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", rr.Code)
	}
}

func TestListBoards_HTTP_200(t *testing.T) {
	router, _, _ := newTestRouter(t)

	// Create a board first
	body := `{"name":"Board1"}`
	createReq := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	createReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(httptest.NewRecorder(), createReq)

	req := httptest.NewRequest(http.MethodGet, "/boards", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", rr.Code)
	}

	var boards []map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&boards); err != nil {
		t.Fatal("failed to decode response:", err)
	}
	if len(boards) == 0 {
		t.Error("expected at least one board")
	}
}

func TestGetBoard_HTTP_404(t *testing.T) {
	router, _, _ := newTestRouter(t)

	req := httptest.NewRequest(http.MethodGet, "/boards/nonexistent-id", nil)
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", rr.Code)
	}
}

func TestCreateBoard_WithSchedule_HTTP_201(t *testing.T) {
	router, _, _ := newTestRouter(t)

	body := `{"name":"Weekly","schedule":{"type":"interval","intervalSeconds":604800}}`
	req := httptest.NewRequest(http.MethodPost, "/boards", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated {
		t.Errorf("expected 201, got %d: %s", rr.Code, rr.Body.String())
	}

	var resp map[string]any
	json.NewDecoder(rr.Body).Decode(&resp)
	sched, ok := resp["schedule"].(map[string]any)
	if !ok {
		t.Fatal("expected schedule in response")
	}
	if sched["type"] != "interval" {
		t.Errorf("expected schedule type 'interval', got %v", sched["type"])
	}
}
