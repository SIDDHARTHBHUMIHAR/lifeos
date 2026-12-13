// Command api runs the LifeOS HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/hibiken/asynq"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/httpapi"
	"github.com/siddharth/lifeos/backend/internal/modules/notifications"
	"github.com/siddharth/lifeos/backend/internal/modules/system"
	"github.com/siddharth/lifeos/backend/internal/platform/buildinfo"
	"github.com/siddharth/lifeos/backend/internal/platform/cache"
	"github.com/siddharth/lifeos/backend/internal/platform/database"
	"github.com/siddharth/lifeos/backend/internal/platform/encryption"
	"github.com/siddharth/lifeos/backend/internal/platform/logger"
	"github.com/siddharth/lifeos/backend/internal/platform/mailer"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"github.com/siddharth/lifeos/backend/internal/providers"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api exited with error", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logger.New(cfg.Env, cfg.LogLevel)
	slog.SetDefault(log)

	db, err := database.Connect(ctx, cfg.Database)
	if err != nil {
		return err
	}
	if sqlDB, err := db.DB(); err == nil {
		defer sqlDB.Close()
	}

	rdb, err := cache.Connect(ctx, cfg.Redis.URL)
	if err != nil {
		return err
	}
	defer rdb.Close()

	keyring, err := encryption.ParseKeyring(cfg.EncryptionKeys)
	if err != nil {
		return err
	}
	redisOpt, err := asynq.ParseRedisURI(cfg.Redis.URL)
	if err != nil {
		return err
	}
	queue := asynq.NewClient(redisOpt)
	defer queue.Close()

	notificationsSvc := notifications.NewService(db, queue, mailer.New(mailer.Config(cfg.SMTP)), cfg.FrontendURL, log)
	if cfg.Push.Enabled() {
		notificationsSvc.SetPush(notifications.PushOptions{PublicKey: cfg.Push.PublicKey, PrivateKey: cfg.Push.PrivateKey, Subject: cfg.Push.Subject})
	}

	srv := &http.Server{
		Addr: fmt.Sprintf(":%d", cfg.HTTP.Port),
		Handler: httpapi.NewRouter(httpapi.Deps{
			Config: cfg, Log: log, DB: db, Redis: rdb,
			Keyring: keyring, Queue: queue, Providers: providers.Build(cfg, db, notificationsSvc),
			Notifications: notificationsSvc,
		}),
		ReadTimeout:  cfg.HTTP.ReadTimeout,
		WriteTimeout: cfg.HTTP.WriteTimeout,
	}

	// Internal listener: metrics, plus the Alertmanager webhook that turns alerts into
	// notifications for the owners.
	metrics.SetBuild(buildinfo.Version)
	if sqlDB, err := db.DB(); err == nil {
		metrics.RegisterDB(sqlDB, "lifeos")
	}
	metrics.Gauges("lifeos_dependency_up", "1 when a dependency answers a ping, else 0.", []string{"dependency"},
		func(ctx context.Context) ([]metrics.Sample, error) {
			up := func(err error) float64 {
				if err != nil {
					return 0
				}
				return 1
			}
			pg := func() error {
				sqlDB, err := db.DB()
				if err != nil {
					return err
				}
				return sqlDB.PingContext(ctx)
			}()
			return []metrics.Sample{{Labels: []string{"postgres"}, Value: up(pg)}, {Labels: []string{"redis"}, Value: up(rdb.Ping(ctx).Err())}}, nil
		})
	alerts := system.NewService(db, cfg.OwnerEmails, notificationsSvc, log)
	stopMetrics := metrics.Serve(cfg.MetricsAddr, log, map[string]http.Handler{"/alerts": alerts.AlertWebhook(cfg.AlertWebhookToken)})

	errCh := make(chan error, 1)
	go func() {
		log.Info("api listening", "addr", srv.Addr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	stopMetrics(shutdownCtx)
	return srv.Shutdown(shutdownCtx)
}
