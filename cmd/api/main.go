package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leaderboard/api/internal/config"
	goredis "github.com/redis/go-redis/v9"

	"github.com/leaderboard/api/internal/handler"
	"github.com/leaderboard/api/internal/migrate"
	"github.com/leaderboard/api/internal/service"
	"github.com/leaderboard/api/internal/store/postgres"
	"github.com/leaderboard/api/internal/store/redis"
	"github.com/leaderboard/api/internal/worker"
)

func main() {
	// Structured JSON logger
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "err", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// PostgreSQL connection
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("failed to connect to postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		logger.Error("postgres ping failed", "err", err)
		os.Exit(1)
	}
	logger.Info("connected to postgres")

	// Migrations
	if err := migrate.Run(ctx, cfg.DatabaseURL); err != nil {
		logger.Error("migration failed", "err", err)
		os.Exit(1)
	}
	logger.Info("migrations applied")

	// Redis connection
	redisClient := goredis.NewClient(&goredis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPass,
		DB:       cfg.RedisDB,
	})
	defer redisClient.Close()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Error("redis ping failed", "err", err)
		os.Exit(1)
	}
	logger.Info("connected to redis")

	// Stores
	boardRepo := postgres.NewBoardStore(pool)
	scoreRepo := redis.NewScoreStore(redisClient)
	scorePGRepo := postgres.NewScoreStore(pool)

	// Services
	boardService := service.NewBoardService(boardRepo)
	scoreService := service.NewScoreService(scoreRepo, scorePGRepo, boardRepo)

	// Handlers
	boardHandler := handler.NewBoardHandler(boardService, logger)
	scoreHandler := handler.NewScoreHandler(scoreService, logger)

	// Router
	router := handler.NewRouter(boardHandler, scoreHandler, logger)

	// Self-scheduling worker
	resetWorker := worker.New(ctx, boardRepo, scoreRepo, scorePGRepo, 5, logger)
	resetWorker.Start()

	// HTTP server
	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in background
	serverErr := make(chan error, 1)
	go func() {
		logger.Info("server starting", "addr", server.Addr)
		serverErr <- server.ListenAndServe()
	}()

	// Wait for shutdown signal
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		logger.Error("server error", "err", err)
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig)
	}

	// Graceful shutdown
	cancel()
	resetWorker.Stop()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("server shutdown error", "err", err)
	}
	logger.Info("server stopped")
}
