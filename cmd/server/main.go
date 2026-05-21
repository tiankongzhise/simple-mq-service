package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/tiankongzhise/simple-mq-service/internal/auth"
	"github.com/tiankongzhise/simple-mq-service/internal/config"
	appdb "github.com/tiankongzhise/simple-mq-service/internal/db"
	"github.com/tiankongzhise/simple-mq-service/internal/http/internalapi"
	"github.com/tiankongzhise/simple-mq-service/internal/http/public"
	"github.com/tiankongzhise/simple-mq-service/internal/queue"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load(".env")
	if err != nil {
		logger.Error("load config failed", "error", err)
		os.Exit(1)
	}

	database, err := appdb.Open(cfg.Database)
	if err != nil {
		logger.Error("connect database failed", "error", err)
		os.Exit(1)
	}
	defer database.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if cfg.AutoMigrate {
		if err := appdb.Migrate(ctx, database); err != nil {
			logger.Error("database migration failed", "error", err)
			os.Exit(1)
		}
	}

	if err := appdb.CheckPGMQ(ctx, database); err != nil {
		logger.Error("pgmq is unavailable", "error", err)
		os.Exit(1)
	}

	authService := auth.NewService(database, cfg.InviteCode, cfg.SessionSecret)
	queueService := queue.NewService(database)
	publicHandler := public.NewServer(authService, queueService, cfg.CookieSecure).Routes()
	internalHandler := internalapi.NewServer(authService, queueService).Routes()

	publicServer := &http.Server{
		Addr:              cfg.PublicAddr,
		Handler:           publicHandler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	internalServer := &http.Server{
		Addr:              cfg.InternalAddr,
		Handler:           internalHandler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("public server started", "addr", cfg.PublicAddr)
		if err := publicServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("public server failed", "error", err)
			stop()
		}
	}()
	go func() {
		logger.Info("internal server started", "addr", cfg.InternalAddr)
		if err := internalServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("internal server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := publicServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("public server shutdown failed", "error", err)
	}
	if err := internalServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("internal server shutdown failed", "error", err)
	}
}
