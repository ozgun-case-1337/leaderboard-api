package domain_test

import (
	"math"
	"testing"
	"time"

	"github.com/leaderboard/api/internal/domain"
)

func TestCompositeScore_IsNegative(t *testing.T) {
	score := domain.CompositeScore(1500, time.Now())
	if score >= 0 {
		t.Errorf("expected negative score for ZSET descending order, got %f", score)
	}
}

func TestCompositeScore_FractionLessThanOne(t *testing.T) {
	score := domain.CompositeScore(1500, time.Now())
	// The fractional part of abs(score) must be < 1
	abs := math.Abs(score)
	frac := abs - math.Floor(abs)
	if frac >= 1 || frac < 0 {
		t.Errorf("expected fractional part in [0,1), got %f", frac)
	}
}

func TestCompositeScore_TieBreaking(t *testing.T) {
	t1 := time.Now()
	t2 := t1.Add(time.Second)

	score1 := domain.CompositeScore(1500, t1) // earlier
	score2 := domain.CompositeScore(1500, t2) // later

	// In Redis ZSET (ascending), earlier user should have lower score (more negative).
	if score1 >= score2 {
		t.Errorf("earlier timestamp should produce a more negative score: score1=%f, score2=%f", score1, score2)
	}
}

func TestCompositeScore_HigherScoreRanksHigher(t *testing.T) {
	now := time.Now()
	low := domain.CompositeScore(500, now)
	high := domain.CompositeScore(1500, now)

	// Higher game score → more negative Redis score → lower ZSET index → better rank
	if high >= low {
		t.Errorf("higher game score should produce a more negative score: high=%f, low=%f", high, low)
	}
}

func TestExtractGameScore_RoundTrip(t *testing.T) {
	cases := []int64{0, 1, 500, 1500, 9999, 100000}
	now := time.Now()
	for _, gameScore := range cases {
		composite := domain.CompositeScore(gameScore, now)
		extracted := domain.ExtractGameScore(composite)
		if extracted != gameScore {
			t.Errorf("expected %d, got %d (composite=%f)", gameScore, extracted, composite)
		}
	}
}
