package domain

import (
	"errors"
	"math"
	"time"
)

var (
	ErrUserNotOnBoard  = errors.New("user not found on board")
	ErrInvalidArgument = errors.New("invalid argument")
)

// MaxConstant is 1 year in milliseconds. Used as the tie-breaking window.
// now.UnixMilli() is taken modulo MaxConstant to get the position within the
// current 1-year cycle, keeping invertedFraction in [0, 1).
const MaxConstant = int64(365 * 24 * 60 * 60 * 1000) // 31_536_000_000 ms

// Score represents a user's score on a leaderboard.
type Score struct {
	UserID    string
	BoardID   string
	GameScore int64
}

// CompositeScore returns the negative float64 to store in Redis ZSET.
//
// Score format: -(gameScore + invertedFraction)
//
// Earlier timestamp → larger fraction → more negative Redis score → lower ZSET index → higher rank.
// This implements tie-breaking: equal game scores are ranked by who achieved the score first.
func CompositeScore(gameScore int64, now time.Time) float64 {
	ms := now.UnixMilli() % MaxConstant
	invertedFraction := float64(MaxConstant-1-ms) / float64(MaxConstant)
	composite := float64(gameScore) + invertedFraction
	return -composite
}

// ExtractGameScore extracts the integer game score from a stored Redis composite score.
func ExtractGameScore(redisScore float64) int64 {
	return int64(math.Abs(redisScore))
}
