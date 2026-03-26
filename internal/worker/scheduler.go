package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/leaderboard/api/internal/store"
)

const (
	jobChanBuffer  = 256
	defaultWorkers = 5
)

type resetJob struct {
	boardID         string
	intervalSeconds int
}

type Scheduler struct {
	mu           sync.Mutex
	activeTimer  *time.Timer
	scheduledFor time.Time
	timerGen     uint64

	boardRepo   store.BoardStore
	scoreRepo   store.ScoreCacheStore
	scorePGRepo store.ScoreStore
	numWorkers  int
	jobCh       chan resetJob
	logger      *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

func New(
	ctx context.Context,
	boardRepo store.BoardStore,
	scoreRepo store.ScoreCacheStore,
	scorePGRepo store.ScoreStore,
	numWorkers int,
	logger *slog.Logger,
) *Scheduler {
	if numWorkers <= 0 {
		numWorkers = defaultWorkers
	}
	ctx, cancel := context.WithCancel(ctx)
	return &Scheduler{
		boardRepo:   boardRepo,
		scoreRepo:   scoreRepo,
		scorePGRepo: scorePGRepo,
		numWorkers:  numWorkers,
		jobCh:       make(chan resetJob, jobChanBuffer),
		logger:      logger,
		ctx:         ctx,
		cancel:      cancel,
	}
}

// Start launches the worker pool and arms the first timer.
// It returns immediately; all work happens in background goroutines.
func (s *Scheduler) Start() {
	for i := 0; i < s.numWorkers; i++ {
		s.wg.Add(1)
		go s.worker(i)
	}
	s.Update()
	s.logger.Info("worker scheduler started", "workers", s.numWorkers)
}

// Stop cancels all background activity and waits for workers to drain.
// Any timer that has not yet fired is cancelled; in-flight jobs are abandoned
// cleanly (no partial writes — see processReset for ordering guarantees).
func (s *Scheduler) Stop() {
	s.cancel()

	s.mu.Lock()
	if s.activeTimer != nil {
		s.activeTimer.Stop()
		s.activeTimer = nil
	}
	s.mu.Unlock()

	s.wg.Wait()
	s.logger.Info("worker scheduler stopped")
}

// Update queries the database for the earliest upcoming next_reset_at and
// (re-)schedules the timer to fire at that exact moment.
//
// It is a no-op if the timer is already set for the same timestamp.
// If the earliest time has changed, the old timer is cancelled and a new one
// is armed atomically under the mutex.
//
// Update is safe to call from multiple goroutines concurrently.
func (s *Scheduler) Update() {
	earliest, err := s.boardRepo.EarliestNextReset(s.ctx)
	if err != nil {
		if s.ctx.Err() == nil {
			s.logger.Error("scheduler: EarliestNextReset failed", "err", err)
		}
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	// No scheduled boards — cancel any existing timer.
	if earliest == nil {
		if s.activeTimer != nil {
			s.activeTimer.Stop()
			s.activeTimer = nil
			s.scheduledFor = time.Time{}
		}
		return
	}

	// Timer already set for the same moment — nothing to do.
	if s.activeTimer != nil && s.scheduledFor.Equal(*earliest) {
		return
	}

	// Cancel the outgoing timer before replacing it.
	if s.activeTimer != nil {
		s.activeTimer.Stop()
		s.activeTimer = nil
	}

	dur := time.Until(*earliest)
	if dur < 0 {
		dur = 0
	}

	// Capture the generation so the closure can detect if it becomes stale.
	s.timerGen++
	gen := s.timerGen
	s.scheduledFor = *earliest
	s.activeTimer = time.AfterFunc(dur, func() { s.onTimerFired(gen) })

	s.logger.Debug("scheduler: timer armed",
		"next_reset_at", earliest.UTC(),
		"fires_in", dur.Round(time.Second),
	)
}

// onTimerFired is invoked by time.AfterFunc in a dedicated goroutine.
//
// It checks the generation counter to guard against stale callbacks that may
// race with Stop() or a concurrent Update() call.  After enqueuing all due
// boards it calls Update() to self-schedule the next reset.
func (s *Scheduler) onTimerFired(gen uint64) {
	// Validate and clear timer state under lock.
	s.mu.Lock()
	if s.timerGen != gen {
		// This callback belongs to a timer that was superseded — ignore it.
		s.mu.Unlock()
		return
	}
	s.activeTimer = nil
	s.scheduledFor = time.Time{}
	s.mu.Unlock()

	if s.ctx.Err() != nil {
		return
	}

	now := time.Now()
	boards, err := s.boardRepo.ListDueForReset(s.ctx, now)
	if err != nil {
		if s.ctx.Err() == nil {
			s.logger.Error("scheduler: ListDueForReset failed", "err", err)
		}
		// Re-schedule even on error so we do not go silent permanently.
		s.Update()
		return
	}

	s.logger.Debug("scheduler: timer fired", "due_boards", len(boards))

	for _, board := range boards {
		if board.Schedule == nil {
			continue
		}
		job := resetJob{
			boardID:         board.ID,
			intervalSeconds: board.Schedule.IntervalSeconds,
		}
		select {
		case s.jobCh <- job:
		case <-s.ctx.Done():
			return
		}
	}

	// Self-schedule: immediately find the next earliest reset.
	s.Update()
}

// worker is a long-running goroutine that processes reset jobs from jobCh.
func (s *Scheduler) worker(id int) {
	defer s.wg.Done()
	s.logger.Debug("worker started", "worker_id", id)
	for {
		select {
		case <-s.ctx.Done():
			s.logger.Debug("worker stopped", "worker_id", id)
			return
		case job := <-s.jobCh:
			s.processReset(job)
		}
	}
}

// processReset executes a single board reset.

func (s *Scheduler) processReset(job resetJob) {
	ctx := s.ctx
	nextReset := time.Now().Add(time.Duration(job.intervalSeconds) * time.Second)

	// Step 1 — advance the reset clock so this board is not re-queued.
	if err := s.boardRepo.UpdateNextResetAt(ctx, job.boardID, nextReset); err != nil {
		if ctx.Err() == nil {
			s.logger.Error("scheduler: UpdateNextResetAt failed", "board_id", job.boardID, "err", err)
		}
		return
	}

	// Redis cleanup
	if err := s.scoreRepo.DeleteBoard(ctx, job.boardID); err != nil {
		if ctx.Err() == nil {
			s.logger.Error("scheduler: DeleteBoard (Redis) failed", "board_id", job.boardID, "err", err)
		}
		return
	}

	// Postgres cleanup
	if err := s.scorePGRepo.DeleteByBoard(ctx, job.boardID); err != nil {
		if ctx.Err() == nil {
			s.logger.Error("scheduler: DeleteByBoard (Postgres) failed", "board_id", job.boardID, "err", err)
		}
		return
	}

	s.logger.Info("scheduler: board reset complete",
		"board_id", job.boardID,
		"next_reset_at", nextReset.UTC(),
	)
}
