package redis

import (
	"context"
	"fmt"

	"github.com/leaderboard/api/internal/domain"
	"github.com/leaderboard/api/internal/store"
	goredis "github.com/redis/go-redis/v9"
)

// ScoreStore implements store.ScoreCacheStore using Redis ZSET.
type ScoreStore struct {
	client *goredis.Client
}

// NewScoreStore creates a new ScoreStore.
func NewScoreStore(client *goredis.Client) *ScoreStore {
	return &ScoreStore{client: client}
}

func boardKey(boardID string) string {
	return fmt.Sprintf("board:%s:scores", boardID)
}

func (s *ScoreStore) Set(ctx context.Context, boardID, userID string, score float64) error {
	return s.client.ZAdd(ctx, boardKey(boardID), goredis.Z{
		Score:  score,
		Member: userID,
	}).Err()
}

func (s *ScoreStore) TopN(ctx context.Context, boardID string, n int) ([]store.ScoreEntry, error) {
	zs, err := s.client.ZRangeWithScores(ctx, boardKey(boardID), 0, int64(n-1)).Result()
	if err != nil {
		return nil, err
	}
	return toEntries(zs), nil
}

func (s *ScoreStore) Rank(ctx context.Context, boardID, userID string) (int64, float64, error) {
	rank, err := s.client.ZRank(ctx, boardKey(boardID), userID).Result()
	if err != nil {
		if err == goredis.Nil {
			return 0, 0, domain.ErrUserNotOnBoard
		}
		return 0, 0, err
	}
	score, err := s.client.ZScore(ctx, boardKey(boardID), userID).Result()
	if err != nil {
		return 0, 0, err
	}
	return rank, score, nil
}

func (s *ScoreStore) RangeByRank(ctx context.Context, boardID string, start, stop int64) ([]store.ScoreEntry, error) {
	zs, err := s.client.ZRangeWithScores(ctx, boardKey(boardID), start, stop).Result()
	if err != nil {
		return nil, err
	}
	return toEntries(zs), nil
}

func (s *ScoreStore) DeleteBoard(ctx context.Context, boardID string) error {
	return s.client.Del(ctx, boardKey(boardID)).Err()
}

func toEntries(zs []goredis.Z) []store.ScoreEntry {
	entries := make([]store.ScoreEntry, len(zs))
	for i, z := range zs {
		entries[i] = store.ScoreEntry{
			UserID: z.Member.(string),
			Score:  z.Score,
		}
	}
	return entries
}
