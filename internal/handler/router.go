package handler

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// NewRouter builds and returns the chi router wired with all handlers.
func NewRouter(bh *BoardHandler, sh *ScoreHandler, logger *slog.Logger) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)

	r.Post("/boards", bh.CreateBoard)
	r.Get("/boards", bh.ListBoards)
	r.Get("/boards/{boardId}", bh.GetBoard)

	r.Post("/boards/{boardId}/scores", sh.SetScore)
	r.Get("/boards/{boardId}/scores", sh.GetTopN)
	r.Get("/boards/{boardId}/scores/{userId}/surroundings", sh.GetSurroundings)

	r.Post("/boards/{boardId}/mock", sh.MockPopulate)

	return r
}
