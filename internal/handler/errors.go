package handler

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/leaderboard/api/internal/domain"
)

func respondNotFound(w http.ResponseWriter, err error) {
	writeJSONError(w, http.StatusNotFound, err.Error())
}

func respondConflict(w http.ResponseWriter, err error) {
	writeJSONError(w, http.StatusConflict, err.Error())
}

func respondBadRequest(w http.ResponseWriter, err error) {
	writeJSONError(w, http.StatusBadRequest, err.Error())
}

func respondInternalError(w http.ResponseWriter, err error, logger *slog.Logger) {
	logger.Error("internal server error", "err", err)
	writeJSONError(w, http.StatusInternalServerError, "internal server error")
}

func respondError(w http.ResponseWriter, err error, logger *slog.Logger) {
	switch {
	case errors.Is(err, domain.ErrBoardNotFound), errors.Is(err, domain.ErrUserNotOnBoard):
		respondNotFound(w, err)
	case errors.Is(err, domain.ErrBoardExists):
		respondConflict(w, err)
	case errors.Is(err, domain.ErrInvalidSchedule), errors.Is(err, domain.ErrInvalidArgument):
		respondBadRequest(w, err)
	default:
		respondInternalError(w, err, logger)
	}
}
