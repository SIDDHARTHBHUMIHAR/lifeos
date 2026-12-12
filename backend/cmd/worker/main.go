// Command worker runs background jobs: integration syncs and the scheduler that queues them.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/hibiken/asynq"

	"github.com/siddharth/lifeos/backend/internal/config"
	"github.com/siddharth/lifeos/backend/internal/modules/assistant"
	"github.com/siddharth/lifeos/backend/internal/modules/finance"
	"github.com/siddharth/lifeos/backend/internal/modules/integrations"
	"github.com/siddharth/lifeos/backend/internal/modules/knowledge"
	"github.com/siddharth/lifeos/backend/internal/modules/notifications"
	"github.com/siddharth/lifeos/backend/internal/platform/cache"
	"github.com/siddharth/lifeos/backend/internal/platform/database"
	"github.com/siddharth/lifeos/backend/internal/platform/encryption"
	"github.com/siddharth/lifeos/backend/internal/platform/llm"
	"github.com/siddharth/lifeos/backend/internal/platform/logger"
	"github.com/siddharth/lifeos/backend/internal/platform/mailer"
	"github.com/siddharth/lifeos/backend/internal/platform/metrics"
	"github.com/siddharth/lifeos/backend/internal/providers"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker exited with error", "error", err)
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
	log := logger.New(cfg.Env, cfg.LogLevel).With("component", "worker")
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
	svc := integrations.NewService(integrations.NewRepository(db),
		integrations.NewRegistry(providers.Build(cfg, db, notificationsSvc)...), keyring, queue, rdb, log, cfg.SyncInterval)
	svc.SetNotifier(notificationsSvc)

	mux := asynq.NewServeMux()
	mux.Use(metrics.Jobs)
	stopMetrics := metrics.Serve(cfg.MetricsAddr, log)
	defer stopMetrics(context.Background())
	mux.HandleFunc(integrations.TypeSync, svc.HandleSyncTask)
	mux.HandleFunc(integrations.TypeEnqueueDue, svc.HandleEnqueueDue)
	mux.HandleFunc(notifications.TypeEmail, notificationsSvc.HandleEmail)
	mux.HandleFunc(notifications.TypeScan, notificationsSvc.HandleScan)
	mux.HandleFunc(notifications.TypeDigest, notificationsSvc.HandleDigest)
	mux.HandleFunc(notifications.TypePush, notificationsSvc.HandlePush)
	financeSvc := finance.NewService(db, notificationsSvc)
	mux.HandleFunc(finance.TypeRenewals, financeSvc.HandleRenewals)
	var aiClient *llm.Client
	if cfg.AI.Enabled() {
		aiClient = llm.New(llm.Config{BaseURL: cfg.AI.BaseURL, APIKey: cfg.AI.APIKey, Model: cfg.AI.Model, Temperature: 0.3, ReasoningEffort: cfg.AI.ReasoningEffort})
	}
	reporter := assistant.NewReporter(db, aiClient, knowledge.NewService(db), notificationsSvc, log)
	mux.HandleFunc(assistant.TypeWeeklyReports, reporter.HandleWeeklyReports)

	server := asynq.NewServer(redisOpt, asynq.Config{
		Concurrency:     cfg.WorkerConcurrency,
		RetryDelayFunc:  integrations.RetryDelay,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
		Logger:          asynqLogger{log},
		ErrorHandler: asynq.ErrorHandlerFunc(func(_ context.Context, t *asynq.Task, err error) {
			log.Warn("task failed", "type", t.Type(), "error", err)
		}),
	})

	// Every 5 minutes, queue syncs for integrations older than SYNC_INTERVAL. Running several
	// workers is safe: each sync task is unique per integration.
	scheduler := asynq.NewScheduler(redisOpt, &asynq.SchedulerOpts{Logger: asynqLogger{log}})
	if _, err := scheduler.Register("@every 5m", asynq.NewTask(integrations.TypeEnqueueDue, nil),
		asynq.Unique(4*time.Minute)); err != nil {
		return err
	}

	// Reminders are checked every minute; digests hourly (each user picks their local hour).
	for spec, task := range map[string]string{"@every 1m": notifications.TypeScan, "0 * * * *": notifications.TypeDigest, "5 * * * *": finance.TypeRenewals, "10 * * * *": assistant.TypeWeeklyReports} {
		if _, err := scheduler.Register(spec, asynq.NewTask(task, nil), asynq.Unique(50*time.Second), asynq.MaxRetry(1)); err != nil {
			return err
		}
	}

	if err := server.Start(mux); err != nil {
		return err
	}
	if err := scheduler.Start(); err != nil {
		server.Shutdown()
		return err
	}
	log.Info("worker started", "concurrency", cfg.WorkerConcurrency, "sync_interval", cfg.SyncInterval)

	<-ctx.Done()
	log.Info("shutting down")
	scheduler.Shutdown()
	server.Shutdown()
	return nil
}

// asynqLogger routes asynq's internal logs through slog.
type asynqLogger struct{ l *slog.Logger }

func (a asynqLogger) Debug(args ...any) { a.l.Debug(fmt.Sprint(args...)) }
func (a asynqLogger) Info(args ...any)  { a.l.Info(fmt.Sprint(args...)) }
func (a asynqLogger) Warn(args ...any)  { a.l.Warn(fmt.Sprint(args...)) }
func (a asynqLogger) Error(args ...any) { a.l.Error(fmt.Sprint(args...)) }
func (a asynqLogger) Fatal(args ...any) { a.l.Error(fmt.Sprint(args...)); os.Exit(1) }
