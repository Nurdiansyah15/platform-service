// Command worker mengirim event outbox ke endpoint webhook (spec §2.9):
// fan-out events → webhook_deliveries, lalu kirim delivery yang jatuh tempo
// dengan retry exponential backoff. Aman dijalankan lebih dari satu replika
// (klaim delivery memakai FOR UPDATE SKIP LOCKED + lease).
package main

import (
	"context"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"platform-service/internal/app/port"
	"platform-service/internal/app/usecase/mail"
	"platform-service/internal/app/usecase/subscription"
	"platform-service/internal/bootstrap"
	"platform-service/internal/config"
	"platform-service/internal/infrastructure/database"
	"platform-service/internal/logger"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("gagal load config: %v", err)
	}
	appLogger := logger.New(cfg.App.Env, cfg.App.LogFormat)
	slog.SetDefault(appLogger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	db, err := database.Open(ctx, cfg.Database)
	if err != nil {
		appLogger.Error("gagal koneksi database", slog.Any("error", err))
		os.Exit(1)
	}
	defer db.Close()

	dispatcher, err := bootstrap.NewDispatcher(cfg, db, appLogger, nil)
	if err != nil {
		appLogger.Error("gagal bootstrap worker", slog.Any("error", err))
		os.Exit(1)
	}

	// Terpisah dari siklus webhook agar keduanya tidak saling menahan.
	go runCleaner(ctx, "data auth", bootstrap.NewAuthDataCleaner(cfg, db), appLogger)
	go runCleaner(ctx, "jejak audit", bootstrap.NewAuditLogCleaner(cfg, db), appLogger)
	go runCleaner(ctx, "event", bootstrap.NewEventCleaner(cfg, db), appLogger)
	go runCleaner(ctx, "catatan pemakaian", bootstrap.NewUsageRecordCleaner(cfg, db), appLogger)

	// On-prem: langganan mengikuti license, tidak diperpanjang platform.
	if cfg.App.DeploymentMode == config.DeploymentCloud {
		lifecycle, err := bootstrap.NewSubscriptionLifecycle(cfg, db, appLogger)
		if err != nil {
			appLogger.Error("gagal bootstrap siklus langganan", slog.Any("error", err))
			os.Exit(1)
		}
		go runLifecycle(ctx, lifecycle, appLogger)
	}

	if cfg.Mail.Enabled {
		mailer, err := bootstrap.NewMailDispatcher(cfg, db, appLogger, nil)
		if err != nil {
			appLogger.Error("gagal bootstrap pengirim email", slog.Any("error", err))
			os.Exit(1)
		}
		go runMailer(ctx, mailer, cfg.Webhook.PollInterval, appLogger)
	}

	appLogger.Info("webhook worker berjalan",
		slog.Duration("poll_interval", cfg.Webhook.PollInterval),
		slog.Int("batch_size", cfg.Webhook.BatchSize))

	ticker := time.NewTicker(cfg.Webhook.PollInterval)
	defer ticker.Stop()
	for {
		// Siklus berjalan dengan context terpisah agar pengiriman yang sedang
		// berlangsung selesai (dan hasilnya tersimpan) saat shutdown.
		runCtx, cancel := context.WithTimeout(context.Background(), cfg.App.ShutdownTimeout+cfg.Webhook.Timeout)
		created, sent, err := dispatcher.RunOnce(runCtx)
		cancel()
		switch {
		case err != nil:
			appLogger.Error("siklus webhook gagal", slog.Any("error", err))
		case created > 0 || sent > 0:
			appLogger.Info("siklus webhook", slog.Int("deliveries_created", created), slog.Int("deliveries_sent", sent))
		}

		select {
		case <-ctx.Done():
			appLogger.Info("menghentikan worker...")
			return
		case <-ticker.C:
		}
	}
}

// cleanInterval — jeda pembersihan data auth dan data yang melewati masa simpan.
const cleanInterval = 10 * time.Minute

func runCleaner(ctx context.Context, name string, cleaner port.Cleaner, log *slog.Logger) {
	ticker := time.NewTicker(cleanInterval)
	defer ticker.Stop()
	for {
		if n, err := cleaner.Clean(ctx, time.Now()); err != nil && ctx.Err() == nil {
			log.Error("pembersihan gagal", slog.String("target", name), slog.Any("error", err))
		} else if n > 0 {
			log.Info("pembersihan", slog.String("target", name), slog.Int64("rows", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// lifecycleInterval — jeda pemeriksaan akhir periode dan trial.
const lifecycleInterval = time.Minute

func runLifecycle(ctx context.Context, l *subscription.Lifecycle, log *slog.Logger) {
	ticker := time.NewTicker(lifecycleInterval)
	defer ticker.Stop()
	for {
		now := time.Now()
		if n, err := l.RunDue(ctx, now); err != nil && ctx.Err() == nil {
			log.Error("akhir periode langganan gagal", slog.Int("processed", n), slog.Any("error", err))
		} else if n > 0 {
			log.Info("akhir periode langganan", slog.Int("processed", n))
		}
		if n, err := l.NotifyTimed(ctx, now); err != nil && ctx.Err() == nil {
			log.Error("pemberitahuan hak gagal", slog.Any("error", err))
		} else if n > 0 {
			log.Info("pemberitahuan hak", slog.Int("events", n))
		}
		if n, err := l.RemindTrials(ctx, now); err != nil && ctx.Err() == nil {
			log.Error("pemberitahuan trial gagal", slog.Any("error", err))
		} else if n > 0 {
			log.Info("pemberitahuan trial", slog.Int("emails", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runMailer(ctx context.Context, d *mail.Dispatcher, interval time.Duration, log *slog.Logger) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if n, err := d.RunOnce(ctx); err != nil && ctx.Err() == nil {
			log.Error("siklus email gagal", slog.Any("error", err))
		} else if n > 0 {
			log.Info("siklus email", slog.Int("processed", n))
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
