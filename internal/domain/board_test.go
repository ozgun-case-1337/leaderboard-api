package domain_test

import (
	"testing"
	"time"

	"github.com/leaderboard/api/internal/domain"
)

func TestBoard_NextResetAt_Nil_WhenNoSchedule(t *testing.T) {
	b := &domain.Board{}
	if b.NextResetAt != nil {
		t.Error("expected nil NextResetAt when no schedule")
	}
}

func TestBoard_NextResetAt_DirectField(t *testing.T) {
	next := time.Date(2026, 1, 8, 12, 0, 0, 0, time.UTC)
	b := &domain.Board{
		Schedule:    &domain.Schedule{Type: domain.ScheduleTypeInterval, IntervalSeconds: 3600},
		NextResetAt: &next,
	}
	if b.NextResetAt == nil {
		t.Fatal("expected non-nil NextResetAt")
	}
	if !b.NextResetAt.Equal(next) {
		t.Errorf("expected %v, got %v", next, *b.NextResetAt)
	}
}
