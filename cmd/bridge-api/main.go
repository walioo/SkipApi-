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

	"example.com/skip-bridge/internal/config"
	"example.com/skip-bridge/internal/httpapi"
	"example.com/skip-bridge/internal/policy"
	"example.com/skip-bridge/internal/skipclient"
	"example.com/skip-bridge/internal/store/memory"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config failed", "err", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: cfg.LogLevel,
	}))
	slog.SetDefault(logger)

	skip := skipclient.New(skipclient.Config{
		BaseURL:    cfg.SkipBaseURL,
		APIKey:     cfg.SkipAPIKey,
		AuthHeader: cfg.SkipAuthHeader,
		AuthFormat: cfg.SkipAuthFormat,
		Timeout:    cfg.SkipTimeout,
	})

	pol := policy.New(policy.Config{
		RequireOneTx: cfg.RequireOneTx,
	})

	routeStore := memory.NewRouteStore()

	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:     cfg,
		Skip:       skip,
		Policy:     pol,
		RouteStore: routeStore,
	})

	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           srv.Handler(),
		ReadTimeout:       60 * time.Second,  // 限制整个请求读取时间
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      90 * time.Second,  // 给足时间处理大响应（如 /v1/meta）
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20, // 1MB
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		slog.Info("bridge-api listening", "addr", cfg.ListenAddr)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("http server failed", "err", err)
			stop()
		}
	}()

	<-ctx.Done()
	slog.Info("shutdown signal received")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		slog.Error("http server shutdown failed", "err", err)
	}

	// 关闭 RouteStore 后台清理协程
	routeStore.Close()

	slog.Info("bye")
}
