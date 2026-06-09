package config

import (
	"strings"
	"testing"
)

func setBase(t *testing.T) {
	t.Helper()
	t.Setenv("EDIGO_DATABASE_URL", "postgres://x")
	t.Setenv("EDIGO_ROOT_TOKEN", strings.Repeat("r", 32))
	t.Setenv("EDIGO_S3_ENDPOINT", "localhost:9000")
	t.Setenv("EDIGO_S3_ACCESS_KEY", "ak")
	t.Setenv("EDIGO_S3_SECRET_KEY", "sk")
	t.Setenv("EDIGO_S3_BUCKET", "edigo-assets")
	t.Setenv("EDIGO_IMGPROXY_URL", "")
	t.Setenv("EDIGO_IMGPROXY_KEY", "")
	t.Setenv("EDIGO_IMGPROXY_SALT", "")
}

func TestLoadDefaults(t *testing.T) {
	setBase(t)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxBodyBytes != defaultMaxBodyBytes || cfg.MaxAssetBytes != defaultMaxAssetBytes {
		t.Fatalf("defaults wrong: %+v", cfg)
	}
	if cfg.ImgproxyEnabled() {
		t.Fatal("imgproxy must be disabled when unset")
	}
}

func TestLoadRejects(t *testing.T) {
	hex32 := strings.Repeat("ab", 16) // 16 bytes
	cases := []struct {
		name   string
		mutate func(t *testing.T)
	}{
		{"short root token", func(t *testing.T) { t.Setenv("EDIGO_ROOT_TOKEN", "short") }},
		{"missing s3", func(t *testing.T) { t.Setenv("EDIGO_S3_BUCKET", "") }},
		{"bad asset bytes", func(t *testing.T) { t.Setenv("EDIGO_MAX_ASSET_BYTES", "-1") }},
		{"partial imgproxy url only", func(t *testing.T) { t.Setenv("EDIGO_IMGPROXY_URL", "http://imgproxy:8081") }},
		{"partial imgproxy missing salt", func(t *testing.T) {
			t.Setenv("EDIGO_IMGPROXY_URL", "http://imgproxy:8081")
			t.Setenv("EDIGO_IMGPROXY_KEY", hex32)
		}},
		{"imgproxy key not hex", func(t *testing.T) {
			t.Setenv("EDIGO_IMGPROXY_URL", "http://imgproxy:8081")
			t.Setenv("EDIGO_IMGPROXY_KEY", "zz-not-hex")
			t.Setenv("EDIGO_IMGPROXY_SALT", hex32)
		}},
		{"imgproxy key too short", func(t *testing.T) {
			t.Setenv("EDIGO_IMGPROXY_URL", "http://imgproxy:8081")
			t.Setenv("EDIGO_IMGPROXY_KEY", "abcd")
			t.Setenv("EDIGO_IMGPROXY_SALT", hex32)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			setBase(t)
			tc.mutate(t)
			if _, err := Load(); err == nil {
				t.Fatal("expected load error")
			}
		})
	}
}

func TestLoadImgproxyComplete(t *testing.T) {
	setBase(t)
	hex32 := strings.Repeat("ab", 16)
	t.Setenv("EDIGO_IMGPROXY_URL", "http://127.0.0.1:8081")
	t.Setenv("EDIGO_IMGPROXY_KEY", hex32)
	t.Setenv("EDIGO_IMGPROXY_SALT", hex32)
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ImgproxyEnabled() {
		t.Fatal("imgproxy must be enabled")
	}
}
