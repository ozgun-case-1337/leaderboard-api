package handler

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/service"
)

// BoardHandler handles HTTP requests for board operations.
type BoardHandler struct {
	service *service.BoardService
	logger  *slog.Logger
}

// NewBoardHandler creates a new BoardHandler.
func NewBoardHandler(svc *service.BoardService, logger *slog.Logger) *BoardHandler {
	return &BoardHandler{service: svc, logger: logger}
}

// --- Request / Response types ---

type scheduleRequest struct {
	Type            string `json:"type"`
	IntervalSeconds int    `json:"intervalSeconds"`
}

type createBoardRequest struct {
	Name        string           `json:"name"`
	Description string           `json:"description"`
	Schedule    *scheduleRequest `json:"schedule"`
}

type scheduleResponse struct {
	Type            string `json:"type"`
	IntervalSeconds int    `json:"intervalSeconds"`
}

type createBoardResponse struct {
	BoardID     string            `json:"boardId"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	Schedule    *scheduleResponse `json:"schedule,omitempty"`
}

type listBoardItem struct {
	BoardID string `json:"boardId"`
	Name    string `json:"name"`
}

type getBoardResponse struct {
	BoardID     string            `json:"boardId"`
	Name        string            `json:"name"`
	Description string            `json:"description,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
	Schedule    *scheduleResponse `json:"schedule,omitempty"`
	NextResetAt *time.Time        `json:"nextResetAt,omitempty"`
}

// CreateBoard handles POST /boards
func (h *BoardHandler) CreateBoard(w http.ResponseWriter, r *http.Request) {
	var req createBoardRequest
	if err := readJSON(w, r, &req); err != nil {
		respondError(w, domain.ErrInvalidArgument, h.logger)
		return
	}

	input := service.CreateBoardInput{
		Name:        req.Name,
		Description: req.Description,
	}
	if req.Schedule != nil {
		input.Schedule = &domain.Schedule{
			Type:            domain.ScheduleType(req.Schedule.Type),
			IntervalSeconds: req.Schedule.IntervalSeconds,
		}
	}

	board, err := h.service.CreateBoard(r.Context(), input)
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	resp := createBoardResponse{
		BoardID:     board.ID,
		Name:        board.Name,
		Description: board.Description,
	}
	if board.Schedule != nil {
		resp.Schedule = &scheduleResponse{
			Type:            string(board.Schedule.Type),
			IntervalSeconds: board.Schedule.IntervalSeconds,
		}
	}
	writeJSON(w, http.StatusCreated, resp)
}

// ListBoards handles GET /boards
func (h *BoardHandler) ListBoards(w http.ResponseWriter, r *http.Request) {
	boards, err := h.service.ListBoards(r.Context())
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	items := make([]listBoardItem, len(boards))
	for i, b := range boards {
		items[i] = listBoardItem{BoardID: b.ID, Name: b.Name}
	}
	writeJSON(w, http.StatusOK, items)
}

// GetBoard handles GET /boards/{boardId}
func (h *BoardHandler) GetBoard(w http.ResponseWriter, r *http.Request) {
	boardID := chi.URLParam(r, "boardId")

	board, err := h.service.GetBoard(r.Context(), boardID)
	if err != nil {
		respondError(w, err, h.logger)
		return
	}

	resp := getBoardResponse{
		BoardID:     board.ID,
		Name:        board.Name,
		Description: board.Description,
		CreatedAt:   board.CreatedAt,
		NextResetAt: board.NextResetAt,
	}
	if board.Schedule != nil {
		resp.Schedule = &scheduleResponse{
			Type:            string(board.Schedule.Type),
			IntervalSeconds: board.Schedule.IntervalSeconds,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}
