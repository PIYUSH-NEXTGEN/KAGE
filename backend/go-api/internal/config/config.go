// Package config loads and validates the API configuration from the
// environment. All settings have safe defaults so the API can start with no
// environment variables in local development.
package config

import (
	"errors"
	"log/slog"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	EnvDevelopment = "development"
	EnvProduction  = "production"

	DefaultPort                = 8080
	DefaultAllowedOrigin       = "http://localhost:5173"
	DefaultMaxRequestBodyBytes = 65536
	DefaultShutdownTimeout     = 10 * time.Second
)

// Config holds the validated API settings.
type Config struct {
	Env                 string
	Port                int
	AllowedOrigins      []string
	LogLevel            slog.Level
	MaxRequestBodyBytes int64
	ShutdownTimeout     time.Duration
}

// Load reads the configuration with lookup and returns it with all
// validation problems joined. Error messages name the variable and the
// expected form, but never echo the value. Values could contain secrets.
func Load(lookup func(key string) (string, bool)) (Config, error) {
	cfg := Config{
		Env:                 EnvDevelopment,
		Port:                DefaultPort,
		AllowedOrigins:      []string{DefaultAllowedOrigin},
		LogLevel:            slog.LevelInfo,
		MaxRequestBodyBytes: DefaultMaxRequestBodyBytes,
		ShutdownTimeout:     DefaultShutdownTimeout,
	}

	var problems []error

	if raw, ok := lookup("APP_ENV"); ok {
		switch value := strings.ToLower(strings.TrimSpace(raw)); value {
		case EnvDevelopment, EnvProduction:
			cfg.Env = value
		default:
			problems = append(problems, errors.New("APP_ENV must be development or production"))
		}
	}

	if raw, ok := lookup("PORT"); ok {
		port, err := parsePort(raw)
		if err != nil {
			problems = append(problems, err)
		} else {
			cfg.Port = port
		}
	}

	if raw, ok := lookup("LOG_LEVEL"); ok {
		level, err := parseLogLevel(raw)
		if err != nil {
			problems = append(problems, err)
		} else {
			cfg.LogLevel = level
		}
	}

	if raw, ok := lookup("ALLOWED_ORIGINS"); ok {
		origins, err := parseOrigins(raw)
		if err != nil {
			problems = append(problems, err)
		} else {
			cfg.AllowedOrigins = origins
		}
	}

	if raw, ok := lookup("MAX_REQUEST_BODY_BYTES"); ok {
		limit, err := parsePositiveInt64("MAX_REQUEST_BODY_BYTES", raw)
		if err != nil {
			problems = append(problems, err)
		} else {
			cfg.MaxRequestBodyBytes = limit
		}
	}

	if raw, ok := lookup("SHUTDOWN_TIMEOUT_SECONDS"); ok {
		seconds, err := parsePositiveInt64("SHUTDOWN_TIMEOUT_SECONDS", raw)
		if err != nil {
			problems = append(problems, err)
		} else {
			cfg.ShutdownTimeout = time.Duration(seconds) * time.Second
		}
	}

	if len(problems) > 0 {
		return Config{}, errors.Join(problems...)
	}
	return cfg, nil
}

func parsePort(raw string) (int, error) {
	port, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New("PORT must be an integer from 1 to 65535")
	}
	return port, nil
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, errors.New("LOG_LEVEL must be debug, info, warn or error")
	}
}

func parsePositiveInt64(name, raw string) (int64, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || value < 1 {
		return 0, errors.New(name + " must be a positive integer")
	}
	return value, nil
}

// parseOrigins reads a comma-separated list of browser origins. An empty
// value means "no cross-origin requests are allowed".
func parseOrigins(raw string) ([]string, error) {
	origins := make([]string, 0)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		origin, ok := normalizeOrigin(part)
		if !ok {
			return nil, errors.New("ALLOWED_ORIGINS must be a comma-separated list of origins like http://localhost:5173")
		}
		origins = append(origins, origin)
	}
	return origins, nil
}

// normalizeOrigin accepts only scheme://host[:port] with http or https.
func normalizeOrigin(raw string) (string, bool) {
	raw = strings.TrimSuffix(raw, "/")
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	if u.Host == "" || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}
