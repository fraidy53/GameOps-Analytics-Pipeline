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

	"github.com/fraidy53/gameops-analytics-pipeline/internal/api"
	"github.com/fraidy53/gameops-analytics-pipeline/internal/config"
	"github.com/fraidy53/gameops-analytics-pipeline/internal/producer"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load()
	if err != nil {
		logger.Error("invalid configuration", "error", err)
		os.Exit(1)
	}

	kafka, err := producer.NewKafka(cfg.KafkaBrokers, cfg.KafkaTopic, cfg.MaxInflight)
	if err != nil {
		logger.Error("failed to create kafka producer", "error", err)
		os.Exit(1)
	}
	defer kafka.Close()

	handler := api.New(kafka, logger, cfg.KafkaTopic, cfg.MaxBodyBytes, cfg.PublishTimeout, cfg.MaxInflight)
	server := &http.Server{
		Addr: cfg.HTTPAddr, Handler: handler,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: cfg.PublishTimeout + 5*time.Second, IdleTimeout: 60 * time.Second,
	}

	shutdownSignal, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		logger.Info("http server started", "address", cfg.HTTPAddr, "topic", cfg.KafkaTopic)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-shutdownSignal.Done()
	logger.Info("shutdown started")
	ctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("shutdown complete")
}
