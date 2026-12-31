package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bensuskins/family-hub/internal/adapters/apns"
	"github.com/bensuskins/family-hub/internal/adapters/sqlite"
	notifications "github.com/bensuskins/family-hub/internal/application/notifications"
	"github.com/bensuskins/family-hub/internal/cleanup"
	"github.com/bensuskins/family-hub/internal/config"
	"github.com/bensuskins/family-hub/internal/server"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	connection, err := sqlite.Open(cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer cleanup.Close(connection)

	if err := sqlite.Migrate(connection); err != nil {
		return fmt.Errorf("running migrations: %w", err)
	}

	rootContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv, workers, err := compose(rootContext, connection, cfg, time.Now)
	if err != nil {
		return fmt.Errorf("configuring server: %w", err)
	}
	return serve(rootContext, srv, workers, 30*time.Second)
}

func compose(
	ctx context.Context,
	database *sql.DB,
	cfg config.Config,
	now func() time.Time,
) (*server.Server, []worker, error) {
	var reminderSender notifications.ReminderSender
	var messageSender notifications.MessageSender
	var widgetSender notifications.WidgetSender
	if cfg.PushConfigured() {
		key, err := os.ReadFile(cfg.APNsKeyPath)
		if err != nil {
			return nil, nil, errors.New("reading APNs signing key failed")
		}
		sender, err := apns.NewSender(cfg.APNsKeyID, cfg.APNsTeamID, cfg.APNsTopic, key, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("configuring APNs: %w", err)
		}
		reminderSender = sender
		messageSender = sender
		widgetSender = sender
	}
	srv, composedWorkers := server.Compose(
		ctx,
		database,
		cfg,
		server.Dependencies{
			Now:            now,
			ReminderSender: reminderSender,
			MessageSender:  messageSender,
			WidgetSender:   widgetSender,
		},
	)
	workers := make([]worker, len(composedWorkers))
	for index, job := range composedWorkers {
		workers[index] = worker{name: job.Name, interval: job.Interval, timeout: job.Timeout, run: job.Run}
	}

	return srv, workers, nil
}
