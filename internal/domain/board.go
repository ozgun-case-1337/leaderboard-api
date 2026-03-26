package domain

import (
	"errors"
	"time"
)

var (
	ErrBoardNotFound   = errors.New("board not found")
	ErrBoardExists     = errors.New("board already exists")
	ErrInvalidSchedule = errors.New("invalid schedule configuration")
)

type ScheduleType string

const ScheduleTypeInterval ScheduleType = "interval"

type Schedule struct {
	Type            ScheduleType `json:"type"`
	IntervalSeconds int          `json:"intervalSeconds"`
}

type Board struct {
	ID          string
	Name        string
	Description string
	CreatedAt   time.Time
	Schedule    *Schedule
	NextResetAt *time.Time
}
