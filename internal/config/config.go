package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

const defaultMaxBodyBytes = 5 << 20 // 5 MiB

type Config struct {
	DatabaseURL      string
	RootToken        string
	HTTPAddr         string
	MaxBodyBytes     int64
	HookRequireField string // optional: enables the example require-field publish hook
}

// Load reads configuration from environment variables and fails fast on
// missing or invalid required values. Secret values must never be logged.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:      os.Getenv("EDIGO_DATABASE_URL"),
		RootToken:        os.Getenv("EDIGO_ROOT_TOKEN"),
		HTTPAddr:         os.Getenv("EDIGO_HTTP_ADDR"),
		MaxBodyBytes:     defaultMaxBodyBytes,
		HookRequireField: os.Getenv("EDIGO_HOOK_REQUIRE_FIELD"),
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("EDIGO_DATABASE_URL is required")
	}
	if len(cfg.RootToken) < 32 {
		return Config{}, errors.New("EDIGO_ROOT_TOKEN is required and must be at least 32 characters")
	}
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
	}
	if v := os.Getenv("EDIGO_MAX_BODY_BYTES"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return Config{}, fmt.Errorf("EDIGO_MAX_BODY_BYTES must be a positive integer, got %q", v)
		}
		cfg.MaxBodyBytes = n
	}
	return cfg, nil
}
