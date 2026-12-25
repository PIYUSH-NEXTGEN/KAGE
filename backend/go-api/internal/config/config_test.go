package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func lookupFrom(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := values[key]
		return value, ok
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(lookupFrom(nil))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.Env != EnvDevelopment {
		t.Errorf("Env = %q, want %q", cfg.Env, EnvDevelopment)
	}
	if cfg.Port != DefaultPort {
		t.Errorf("Port = %d, want %d", cfg.Port, DefaultPort)
	}
	if len(cfg.AllowedOrigins) != 1 || cfg.AllowedOrigins[0] != DefaultAllowedOrigin {
		t.Errorf("AllowedOrigins = %v, want [%s]", cfg.AllowedOrigins, DefaultAllowedOrigin)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want info", cfg.LogLevel)
	}
	if cfg.MaxRequestBodyBytes != DefaultMaxRequestBodyBytes {
		t.Errorf("MaxRequestBodyBytes = %d, want %d", cfg.MaxRequestBodyBytes, DefaultMaxRequestBodyBytes)
	}
	if cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Errorf("ShutdownTimeout = %v, want %v", cfg.ShutdownTimeout, DefaultShutdownTimeout)
	}
}

func TestLoadCustomValues(t *testing.T) {
	cfg, err := Load(lookupFrom(map[string]string{
		"APP_ENV":                  "Production",
		"PORT":                     "9090",
		"LOG_LEVEL":                "DEBUG",
		"ALLOWED_ORIGINS":          "https://KAGE.example.test, http://localhost:3000/",
		"MAX_REQUEST_BODY_BYTES":   "1024",
		"SHUTDOWN_TIMEOUT_SECONDS": "3",
	}))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}

	if cfg.Env != EnvProduction {
		t.Errorf("Env = %q, want %q", cfg.Env, EnvProduction)
	}
	if cfg.Port != 9090 {
		t.Errorf("Port = %d, want 9090", cfg.Port)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want debug", cfg.LogLevel)
	}
	wantOrigins := []string{"https://kage.example.test", "http://localhost:3000"}
	if len(cfg.AllowedOrigins) != len(wantOrigins) {
		t.Fatalf("AllowedOrigins = %v, want %v", cfg.AllowedOrigins, wantOrigins)
	}
	for i, want := range wantOrigins {
		if cfg.AllowedOrigins[i] != want {
			t.Errorf("AllowedOrigins[%d] = %q, want %q", i, cfg.AllowedOrigins[i], want)
		}
	}
	if cfg.MaxRequestBodyBytes != 1024 {
		t.Errorf("MaxRequestBodyBytes = %d, want 1024", cfg.MaxRequestBodyBytes)
	}
	if cfg.ShutdownTimeout != 3*time.Second {
		t.Errorf("ShutdownTimeout = %v, want 3s", cfg.ShutdownTimeout)
	}
}

func TestLoadEmptyAllowedOriginsMeansNone(t *testing.T) {
	cfg, err := Load(lookupFrom(map[string]string{"ALLOWED_ORIGINS": " , "}))
	if err != nil {
		t.Fatalf("Load returned error: %v", err)
	}
	if len(cfg.AllowedOrigins) != 0 {
		t.Errorf("AllowedOrigins = %v, want empty", cfg.AllowedOrigins)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name      string
		key       string
		value     string
		wantPart  string
		forbidRaw bool
	}{
		{name: "bad env", key: "APP_ENV", value: "staging-secret", wantPart: "APP_ENV", forbidRaw: true},
		{name: "port text", key: "PORT", value: "abc-secret", wantPart: "PORT", forbidRaw: true},
		{name: "port zero", key: "PORT", value: "0", wantPart: "PORT"},
		{name: "port high", key: "PORT", value: "70000", wantPart: "PORT"},
		{name: "bad log level", key: "LOG_LEVEL", value: "verbose-secret", wantPart: "LOG_LEVEL", forbidRaw: true},
		{name: "origin no scheme", key: "ALLOWED_ORIGINS", value: "secret-origin.test", wantPart: "ALLOWED_ORIGINS", forbidRaw: true},
		{name: "origin bad scheme", key: "ALLOWED_ORIGINS", value: "ftp://example.test", wantPart: "ALLOWED_ORIGINS"},
		{name: "origin with path", key: "ALLOWED_ORIGINS", value: "https://example.test/path", wantPart: "ALLOWED_ORIGINS"},
		{name: "origin with user", key: "ALLOWED_ORIGINS", value: "https://user@example.test", wantPart: "ALLOWED_ORIGINS"},
		{name: "body zero", key: "MAX_REQUEST_BODY_BYTES", value: "0", wantPart: "MAX_REQUEST_BODY_BYTES"},
		{name: "body negative", key: "MAX_REQUEST_BODY_BYTES", value: "-5", wantPart: "MAX_REQUEST_BODY_BYTES"},
		{name: "body text", key: "MAX_REQUEST_BODY_BYTES", value: "big-secret", wantPart: "MAX_REQUEST_BODY_BYTES", forbidRaw: true},
		{name: "shutdown zero", key: "SHUTDOWN_TIMEOUT_SECONDS", value: "0", wantPart: "SHUTDOWN_TIMEOUT_SECONDS"},
		{name: "shutdown text", key: "SHUTDOWN_TIMEOUT_SECONDS", value: "soon-secret", wantPart: "SHUTDOWN_TIMEOUT_SECONDS", forbidRaw: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(lookupFrom(map[string]string{tt.key: tt.value}))
			if err == nil {
				t.Fatalf("Load accepted %s=%q, want error", tt.key, tt.value)
			}
			if !strings.Contains(err.Error(), tt.wantPart) {
				t.Errorf("error %q does not name %s", err.Error(), tt.wantPart)
			}
			if tt.forbidRaw && strings.Contains(err.Error(), tt.value) {
				t.Errorf("error leaks the raw value: %q", err.Error())
			}
		})
	}
}
