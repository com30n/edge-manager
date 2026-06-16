package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/com30n/edge-manager/internal/config"
	"github.com/com30n/edge-manager/internal/kube"
	"github.com/com30n/edge-manager/internal/proxy"
	"github.com/com30n/edge-manager/internal/server"
)

func main() {
	cfg := config.Load()
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	client, err := kube.NewClient()
	if err != nil {
		logger.Error("create kubernetes client", "error", err)
		os.Exit(1)
	}

	proxyService := proxy.NewService(client, proxy.Options{
		Namespace:        cfg.Namespace,
		IngressClassName: cfg.IngressClassName,
		FieldManager:     cfg.FieldManager,
	})

	srv := &http.Server{
		Addr:         cfg.Addr,
		Handler:      server.New(proxyService, logger),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("starting edge-manager", "addr", cfg.Addr, "namespace", cfg.Namespace)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown failed", "error", err)
	}
}
