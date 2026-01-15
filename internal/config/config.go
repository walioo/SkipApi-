package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Config struct {
	// Server
	ListenAddr string
	LogLevel   slog.Level

	// CORS
	CORSAllowOrigins string // 允许的来源，多个用逗号分隔，"*" 表示允许所有
	CORSEnabled      bool   // 是否启用 CORS

	// Skip API
	SkipBaseURL    string
	SkipAPIKey     string
	SkipAuthHeader string // 鉴权头名称，默认 Authorization
	SkipAuthFormat string // 鉴权值格式：raw（直接填 key）、bearer（Bearer <key>）
	SkipTimeout    time.Duration

	// Product / Policy
	RequireOneTx                    bool
	DefaultSlippageTolerancePercent string
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:  envString("BRIDGE_LISTEN_ADDR", ":8080"),
		LogLevel:    mustParseLogLevel(envString("BRIDGE_LOG_LEVEL", "INFO")),
		SkipBaseURL: envString("SKIP_BASE_URL", "https://api.skip.build"),
		SkipAPIKey:  os.Getenv("SKIP_API_KEY"),
		// Skip 官方要求 Authorization: <key>（raw 格式），但部分场景可能需要 Bearer 或 x-api-key
		SkipAuthHeader: envString("SKIP_AUTH_HEADER", "Authorization"),
		SkipAuthFormat: envString("SKIP_AUTH_FORMAT", "raw"), // raw | bearer
		// NOTE: /v2/fungible/assets 响应体很大，10s 在一些网络环境下容易超时；
		// 默认 30s 更稳，生产环境仍建议按链路质量单独调优。
		SkipTimeout:                     envDuration("SKIP_TIMEOUT", 30*time.Second),
		RequireOneTx:                    envBool("BRIDGE_REQUIRE_ONE_TX", true),
		DefaultSlippageTolerancePercent: envString("BRIDGE_DEFAULT_SLIPPAGE_TOLERANCE_PERCENT", "1"),
		// CORS 配置，默认启用并允许所有来源（开发环境友好，生产环境建议限制）
		CORSEnabled:      envBool("BRIDGE_CORS_ENABLED", true),
		CORSAllowOrigins: envString("BRIDGE_CORS_ALLOW_ORIGINS", "*"),
	}

	if cfg.SkipBaseURL == "" {
		return Config{}, fmt.Errorf("SKIP_BASE_URL is required")
	}
	return cfg, nil
}

func envString(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envBool(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return def
	}
	return b
}

func envDuration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return def
	}
	return d
}

func mustParseLogLevel(s string) slog.Level {
	switch s {
	case "DEBUG":
		return slog.LevelDebug
	case "INFO":
		return slog.LevelInfo
	case "WARN", "WARNING":
		return slog.LevelWarn
	case "ERROR":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
