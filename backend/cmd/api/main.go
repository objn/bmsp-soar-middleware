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

	"bmsp-soar-middleware/internal/config"
	"bmsp-soar-middleware/internal/modules/auth"
	"bmsp-soar-middleware/internal/modules/webhook"
	"bmsp-soar-middleware/internal/platform/database"
	"bmsp-soar-middleware/internal/platform/router"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("application stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	db, err := database.Open(cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer db.Close()
	initCtx, initCancel := context.WithTimeout(context.Background(), 20*time.Second)
	initErr := database.Migrate(initCtx, db)
	initCancel()
	if initErr != nil {
		return errors.New("database initialization failed; check DATABASE_URL and schema permissions")
	}
	slog.Info("database schema ready")
	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router.New(webhook.NewHandler(webhook.NewService(webhook.NewRepository(db))), auth.New(db, cfg.FrontendOrigin, cfg.AppEnv == "production", cfg.SetupSecret)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	serverErr := make(chan error, 1)
	go func() {
		slog.Info("starting API", "port", cfg.Port, "environment", cfg.AppEnv)
		serverErr <- server.ListenAndServe()
	}()
	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			_ = server.Close()
			return err
		}
		return nil
	}
}
