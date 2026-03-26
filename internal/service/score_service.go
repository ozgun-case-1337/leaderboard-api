package service

import (
	"context"
	"fmt"
	"math/rand"
	"time"

	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/store"
)

const (
	maxTopN      = 1000
	defaultSurrN = 5
)

// ScoreService handles business logic for leaderboard scores.
type ScoreService struct {
	scoreRepo   store.ScoreCacheStore
	scorePGRepo store.ScoreStore
	boardRepo   store.BoardStore
}

// NewScoreService creates a new ScoreService.
func NewScoreService(
	scoreRepo store.ScoreCacheStore,
	scorePGRepo store.ScoreStore,
	boardRepo store.BoardStore,
) *ScoreService {
	return &ScoreService{
		scoreRepo:   scoreRepo,
		scorePGRepo: scorePGRepo,
		boardRepo:   boardRepo,
	}
}

// SetScore creates or updates a user's score on a board.
// The score is written to both Redis (for ranking) and PostgreSQL (for durability).
func (s *ScoreService) SetScore(ctx context.Context, boardID, userID string, gameScore int64) (*domain.Score, error) {
	if _, err := s.boardRepo.GetByID(ctx, boardID); err != nil {
		return nil, err
	}

	composite := domain.CompositeScore(gameScore, time.Now())
	if err := s.scoreRepo.Set(ctx, boardID, userID, composite); err != nil {
		return nil, err
	}

	if err := s.scorePGRepo.Upsert(ctx, boardID, userID, gameScore); err != nil {
		return nil, err
	}

	return &domain.Score{
		UserID:    userID,
		BoardID:   boardID,
		GameScore: gameScore,
	}, nil
}

// GetTopN returns the top n users by score.
func (s *ScoreService) GetTopN(ctx context.Context, boardID string, n int) ([]*domain.Score, error) {
	if _, err := s.boardRepo.GetByID(ctx, boardID); err != nil {
		return nil, err
	}

	if n <= 0 {
		return nil, domain.ErrInvalidArgument
	}
	if n > maxTopN {
		n = maxTopN
	}

	entries, err := s.scoreRepo.TopN(ctx, boardID, n)
	if err != nil {
		return nil, err
	}

	scores := make([]*domain.Score, len(entries))
	for i, e := range entries {
		scores[i] = &domain.Score{
			UserID:    e.UserID,
			BoardID:   boardID,
			GameScore: domain.ExtractGameScore(e.Score),
		}
	}
	return scores, nil
}

// GetSurroundings returns the user's score along with n entries above and n below.
func (s *ScoreService) GetSurroundings(ctx context.Context, boardID, userID string, n int) (user *domain.Score, above, below []*domain.Score, err error) {
	if _, err = s.boardRepo.GetByID(ctx, boardID); err != nil {
		return
	}

	if n <= 0 {
		n = defaultSurrN
	}

	rank, rawScore, err := s.scoreRepo.Rank(ctx, boardID, userID)
	if err != nil {
		return
	}

	user = &domain.Score{
		UserID:    userID,
		BoardID:   boardID,
		GameScore: domain.ExtractGameScore(rawScore),
	}

	start := rank - int64(n)
	if start < 0 {
		start = 0
	}
	stop := rank + int64(n)

	entries, err := s.scoreRepo.RangeByRank(ctx, boardID, start, stop)
	if err != nil {
		return
	}

	for i, e := range entries {
		absoluteRank := start + int64(i) + 1
		sc := &domain.Score{
			UserID:    e.UserID,
			BoardID:   boardID,
			GameScore: domain.ExtractGameScore(e.Score),
		}
		switch {
		case absoluteRank < rank+1:
			above = append(above, sc)
		case absoluteRank > rank+1:
			below = append(below, sc)
		}
	}

	return
}

// MockPopulate populates a board with n mock users with random scores.
// Both Redis and PostgreSQL are written to keep the stores in sync.
func (s *ScoreService) MockPopulate(ctx context.Context, boardID string, n int) error {
	if _, err := s.boardRepo.GetByID(ctx, boardID); err != nil {
		return err
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	for i := 0; i < n; i++ {
		userID := fmt.Sprintf("user_%d", i+1)
		gameScore := int64(rng.Intn(10000))

		composite := domain.CompositeScore(gameScore, time.Now())
		if err := s.scoreRepo.Set(ctx, boardID, userID, composite); err != nil {
			return err
		}
		if err := s.scorePGRepo.Upsert(ctx, boardID, userID, gameScore); err != nil {
			return err
		}
	}
	return nil
}
