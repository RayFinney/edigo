package config

import (
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	defaultMaxBodyBytes  = 5 << 20   // 5 MiB (JSON routes)
	defaultMaxAssetBytes = 100 << 20 // 100 MiB (asset upload route)
	minHMACBytes         = 16
)

type Config struct {
	DatabaseURL      string
	RootToken        string
	HTTPAddr         string
	MaxBodyBytes     int64
	MaxAssetBytes    int64
	HookRequireField string // optional: enables the example require-field publish hook

	// Object storage (required).
	S3Endpoint  string
	S3AccessKey string
	S3SecretKey string // secret — never log
	S3Bucket    string
	S3UseSSL    bool

	// imgproxy (optional as a group: all set or none). When disabled,
	// transform requests return 501; raw delivery still works.
	ImgproxyURL  string
	ImgproxyKey  string // hex secret — never log
	ImgproxySalt string // hex secret — never log

	// Sessions. InsecureCookies drops the Secure flag — plain-HTTP dev
	// only; startup logs a WARN when set (U9).
	InsecureCookies bool
	SessionTTLHours int64

	// Outbound webhook/remote-hook posture (W14): both default false and
	// WARN at startup when enabled.
	AllowHTTPWebhooks    bool // permit http:// targets (dev)
	AllowPrivateWebhooks bool // permit loopback/private-range targets

	// Rate limiting (R1-R4): per-principal token buckets; RPS 0 disables.
	RateLimitRPS   int64
	RateLimitBurst int64

	// Retention janitor (R5-R8): interval 0 disables; day/count windows of 0
	// disable that prune type individually — 0 never means "delete now" (R7).
	JanitorIntervalMinutes int64
	JanitorOutboxDays      int64
	JanitorDeliveryDays    int64
	JanitorKeepSaves       int64
}

func (c Config) ImgproxyEnabled() bool { return c.ImgproxyURL != "" }

// Load reads configuration from environment variables and fails fast on
// missing or invalid required values. Secret values (DatabaseURL, RootToken,
// S3SecretKey, ImgproxyKey/Salt) must never be logged.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:          os.Getenv("EDIGO_DATABASE_URL"),
		RootToken:            os.Getenv("EDIGO_ROOT_TOKEN"),
		HTTPAddr:             os.Getenv("EDIGO_HTTP_ADDR"),
		MaxBodyBytes:         defaultMaxBodyBytes,
		MaxAssetBytes:        defaultMaxAssetBytes,
		HookRequireField:     os.Getenv("EDIGO_HOOK_REQUIRE_FIELD"),
		S3Endpoint:           os.Getenv("EDIGO_S3_ENDPOINT"),
		S3AccessKey:          os.Getenv("EDIGO_S3_ACCESS_KEY"),
		S3SecretKey:          os.Getenv("EDIGO_S3_SECRET_KEY"),
		S3Bucket:             os.Getenv("EDIGO_S3_BUCKET"),
		S3UseSSL:             os.Getenv("EDIGO_S3_USE_SSL") == "true",
		ImgproxyURL:          os.Getenv("EDIGO_IMGPROXY_URL"),
		ImgproxyKey:          os.Getenv("EDIGO_IMGPROXY_KEY"),
		ImgproxySalt:         os.Getenv("EDIGO_IMGPROXY_SALT"),
		InsecureCookies:      os.Getenv("EDIGO_INSECURE_COOKIES") == "true",
		AllowHTTPWebhooks:    os.Getenv("EDIGO_ALLOW_HTTP_WEBHOOKS") == "true",
		AllowPrivateWebhooks: os.Getenv("EDIGO_ALLOW_PRIVATE_WEBHOOKS") == "true",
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
	var err error
	if cfg.MaxBodyBytes, err = positiveInt64Env("EDIGO_MAX_BODY_BYTES", defaultMaxBodyBytes); err != nil {
		return Config{}, err
	}
	if cfg.MaxAssetBytes, err = positiveInt64Env("EDIGO_MAX_ASSET_BYTES", defaultMaxAssetBytes); err != nil {
		return Config{}, err
	}
	if cfg.SessionTTLHours, err = positiveInt64Env("EDIGO_SESSION_TTL_HOURS", 168); err != nil {
		return Config{}, err
	}
	if cfg.S3Endpoint == "" || cfg.S3AccessKey == "" || cfg.S3SecretKey == "" || cfg.S3Bucket == "" {
		return Config{}, errors.New("EDIGO_S3_ENDPOINT, EDIGO_S3_ACCESS_KEY, EDIGO_S3_SECRET_KEY and EDIGO_S3_BUCKET are required")
	}
	if err := validateImgproxy(&cfg); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitRPS, err = nonNegativeInt64Env("EDIGO_RATE_LIMIT_RPS", 50); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitBurst, err = nonNegativeInt64Env("EDIGO_RATE_LIMIT_BURST", 100); err != nil {
		return Config{}, err
	}
	if cfg.JanitorIntervalMinutes, err = nonNegativeInt64Env("EDIGO_JANITOR_INTERVAL_MINUTES", 60); err != nil {
		return Config{}, err
	}
	if cfg.JanitorOutboxDays, err = nonNegativeInt64Env("EDIGO_JANITOR_OUTBOX_DAYS", 7); err != nil {
		return Config{}, err
	}
	if cfg.JanitorDeliveryDays, err = nonNegativeInt64Env("EDIGO_JANITOR_DELIVERY_DAYS", 30); err != nil {
		return Config{}, err
	}
	if cfg.JanitorKeepSaves, err = nonNegativeInt64Env("EDIGO_JANITOR_KEEP_SAVES", 50); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validateImgproxy enforces the all-or-nothing group and key strength: a
// partially configured (and therefore unsigned) imgproxy must never run.
func validateImgproxy(cfg *Config) error {
	anySet := cfg.ImgproxyURL != "" || cfg.ImgproxyKey != "" || cfg.ImgproxySalt != ""
	allSet := cfg.ImgproxyURL != "" && cfg.ImgproxyKey != "" && cfg.ImgproxySalt != ""
	if !anySet {
		return nil
	}
	if !allSet {
		return errors.New("EDIGO_IMGPROXY_URL, EDIGO_IMGPROXY_KEY and EDIGO_IMGPROXY_SALT must be set together")
	}
	for name, val := range map[string]string{"EDIGO_IMGPROXY_KEY": cfg.ImgproxyKey, "EDIGO_IMGPROXY_SALT": cfg.ImgproxySalt} {
		decoded, err := hex.DecodeString(val)
		if err != nil {
			return fmt.Errorf("%s must be hex-encoded", name)
		}
		if len(decoded) < minHMACBytes {
			return fmt.Errorf("%s must decode to at least %d bytes", name, minHMACBytes)
		}
	}
	return nil
}

// nonNegativeInt64Env: 0 is valid and means "disabled" for the feature the
// variable gates (R7).
func nonNegativeInt64Env(name string, def int64) (int64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer, got %q", name, v)
	}
	return n, nil
}

func positiveInt64Env(name string, def int64) (int64, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s must be a positive integer, got %q", name, v)
	}
	return n, nil
}
