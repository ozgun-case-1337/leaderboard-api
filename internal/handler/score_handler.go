package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/service"
)

// ScoreHandler handles HTTP requests for score operations.
type ScoreHandler struct {
	service *service.ScoreService
	logger  *slog.Logger
}

// NewScoreHandler creates a new ScoreHandler.
func NewScoreHandler(svc *service.ScoreService, logger *slog.Logger) *ScoreHandler {
	return &ScoreHandler{service: svc, logger: logger}
}

// --- Request / Response types ---

type setScoreRequest struct {
	UserID string `json:"userId"`
	Score  int64  `json:"score"`
}

type setScoreResponse struct {
	BoardID string `json:"boardId"`
	UserID  string `json:"userId"`
	Score   int64  `json:"score"`
}

type scoreItem struct {
	UserID string `json:"userId"`
	Score  int64  `json:"score"`
}

type surroundingsResponse struct {
	User  scoreItem   `json:"user"`
	Above []scoreItem `json:"above"`
	Below []scoreItem `json:"below"`
}

// SetScore handles POST /boards/{boardId}/scores
func (h *ScoreHandler) SetScore(w http.ResponseWriter, r *http.Request) {
	boardID := chi.URLParam(r, "boardId")

	var req setScoreRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}
	if req.UserID == "" {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}

	score, err := h.service.SetScore(r.Context(), boardID, req.UserID, req.Score)
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	writeJSON(w, http.StatusOK, setScoreResponse{
		BoardID: score.BoardID,
		UserID:  score.UserID,
		Score:   score.GameScore,
	})
}

// GetTopN handles GET /boards/{boardId}/scores?n=10
func (h *ScoreHandler) GetTopN(w http.ResponseWriter, r *http.Request) {
	boardID := chi.URLParam(r, "boardId")

	n, err := parseQueryInt(r, "n", 10)
	if err != nil || n <= 0 {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}

	scores, err := h.service.GetTopN(r.Context(), boardID, n)
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	items := make([]scoreItem, len(scores))
	for i, s := range scores {
		items[i] = scoreItem{UserID: s.UserID, Score: s.GameScore}
	}
	writeJSON(w, http.StatusOK, items)
}

// GetSurroundings handles GET /boards/{boardId}/scores/{userId}/surroundings?n=5
func (h *ScoreHandler) GetSurroundings(w http.ResponseWriter, r *http.Request) {
	boardID := chi.URLParam(r, "boardId")
	userID := chi.URLParam(r, "userId")

	n, err := parseQueryInt(r, "n", 5)
	if err != nil || n <= 0 {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}

	user, above, below, err := h.service.GetSurroundings(r.Context(), boardID, userID, n)
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	resp := surroundingsResponse{
		User:  scoreItem{UserID: user.UserID, Score: user.GameScore},
		Above: toScoreItems(above),
		Below: toScoreItems(below),
	}
	writeJSON(w, http.StatusOK, resp)
}

// MockPopulate handles POST /boards/{boardId}/mock?n=100
func (h *ScoreHandler) MockPopulate(w http.ResponseWriter, r *http.Request) {
	boardID := chi.URLParam(r, "boardId")

	n, err := parseQueryInt(r, "n", 100)
	if err != nil || n <= 0 {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}
	if n > 10000 {
		n = 10000
	}

	if err := h.service.MockPopulate(r.Context(), boardID, n); err != nil {
		respondError(w, err, h.logger)
		return
	}

	writeJSON(w, http.StatusOK, map[string]int{"populated": n})
}

func parseQueryInt(r *http.Request, key string, defaultVal int) (int, error) {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return defaultVal, nil
	}
	return strconv.Atoi(raw)
}

func toScoreItems(scores []*domain.Score) []scoreItem {
	if scores == nil {
		return []scoreItem{}
	}
	items := make([]scoreItem, len(scores))
	for i, s := range scores {
		items[i] = scoreItem{UserID: s.UserID, Score: s.GameScore}
	}
	return items
}
