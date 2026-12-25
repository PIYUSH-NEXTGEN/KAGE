package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/PIYUSH-NEXTGEN/KAGE/backend/go-api/internal/config"
)

func testServer(t *testing.T, configure func(*config.Config)) (*Server, *bytes.Buffer) {
	t.Helper()
	cfg := config.Config{
		Env:                 config.EnvDevelopment,
		Port:                8080,
		AllowedOrigins:      []string{"http://localhost:5173"},
		LogLevel:            slog.LevelInfo,
		MaxRequestBodyBytes: 65536,
		ShutdownTimeout:     time.Second,
	}
	if configure != nil {
		configure(&cfg)
	}
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return New(cfg, logger), &logs
}

func decodeJSON(t *testing.T, body []byte, target any) {
	t.Helper()
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("invalid JSON response %q: %v", body, err)
	}
}

func decodeError(t *testing.T, body []byte) errorBody {
	t.Helper()
	var resp errorResponse
	decodeJSON(t, body, &resp)
	return resp.Error
}

func decodeLogLines(t *testing.T, logs *bytes.Buffer) []map[string]any {
	t.Helper()
	var entries []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(logs.String()), "\n") {
		if line == "" {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}
		entries = append(entries, entry)
	}
	return entries
}

func TestHealthEndpoints(t *testing.T) {
	tests := []struct {
		path      string
		routeName string
		want      map[string]string
	}{
		{path: "/healthz", routeName: "healthz", want: map[string]string{"status": "ok"}},
		{path: "/readyz", routeName: "readyz", want: map[string]string{"status": "ready"}},
		{path: "/api/v1/health", routeName: "api_v1_health", want: map[string]string{"status": "ok", "api_version": "v1"}},
	}

	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			server, logs := testServer(t, nil)
			req := httptest.NewRequest(http.MethodGet, tt.path, nil)
			rec := httptest.NewRecorder()

			server.Handler().ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Errorf("Cache-Control = %q, want no-store", got)
			}
			if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
				t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
			}
			if got := rec.Header().Get("X-Request-ID"); !strings.HasPrefix(got, "req_") || len(got) <= len("req_") {
				t.Errorf("X-Request-ID = %q, want req_ prefix", got)
			}

			got := map[string]string{}
			decodeJSON(t, rec.Body.Bytes(), &got)
			if len(got) != len(tt.want) {
				t.Fatalf("body = %v, want %v", got, tt.want)
			}
			for key, want := range tt.want {
				if got[key] != want {
					t.Errorf("body[%q] = %q, want %q", key, got[key], want)
				}
			}

			entries := decodeLogLines(t, logs)
			if len(entries) != 1 {
				t.Fatalf("log lines = %d, want 1", len(entries))
			}
			if entries[0]["route"] != tt.routeName {
				t.Errorf("log route = %v, want %q", entries[0]["route"], tt.routeName)
			}
		})
	}
}

func TestReadyzFollowsReadyState(t *testing.T) {
	server, _ := testServer(t, nil)
	server.SetReady(false)

	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	var ready readyResponse
	decodeJSON(t, rec.Body.Bytes(), &ready)
	if ready.Status != "not_ready" {
		t.Errorf("status field = %q, want not_ready", ready.Status)
	}

	// Liveness must still answer while shutting down.
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("healthz status = %d, want 200", rec.Code)
	}

	server.SetReady(true)
	rec = httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("readyz status = %d, want 200", rec.Code)
	}
}

func TestRouteNotFoundDoesNotLeakOrLogRequest(t *testing.T) {
	server, logs := testServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/does-not-exist?q=canary-query-value", strings.NewReader("canary-body-value"))
	req.Header.Set("Authorization", "Bearer canary-header-value")
	req.Header.Set("Origin", "https://canary-origin.test")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.Code != "ROUTE_NOT_FOUND" {
		t.Errorf("code = %q, want ROUTE_NOT_FOUND", errBody.Code)
	}
	if errBody.Message != messageRouteNotFound {
		t.Errorf("message = %q", errBody.Message)
	}
	requestID := rec.Header().Get("X-Request-ID")
	if errBody.RequestID == "" || errBody.RequestID != requestID {
		t.Errorf("request_id = %q, header = %q, want equal non-empty", errBody.RequestID, requestID)
	}

	for _, canary := range []string{"canary", "does-not-exist"} {
		if strings.Contains(rec.Body.String(), canary) {
			t.Errorf("response body contains %q", canary)
		}
		if strings.Contains(logs.String(), canary) {
			t.Errorf("logs contain %q: %s", canary, logs.String())
		}
	}

	entries := decodeLogLines(t, logs)
	if len(entries) != 1 {
		t.Fatalf("log lines = %d, want 1", len(entries))
	}
	if entries[0]["route"] != "not_found" || entries[0]["status"] != float64(http.StatusNotFound) {
		t.Errorf("log entry = %v", entries[0])
	}
}

func TestMethodNotAllowed(t *testing.T) {
	server, logs := testServer(t, nil)
	req := httptest.NewRequest(http.MethodPost, "/healthz", strings.NewReader("{}"))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
	if got := rec.Header().Get("Allow"); got != http.MethodGet {
		t.Errorf("Allow = %q, want GET", got)
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.Code != "METHOD_NOT_ALLOWED" || errBody.Message != messageMethodNotAllowed {
		t.Errorf("error = %+v", errBody)
	}
	if errBody.RequestID != rec.Header().Get("X-Request-ID") {
		t.Errorf("request_id does not match X-Request-ID header")
	}
	entries := decodeLogLines(t, logs)
	if len(entries) != 1 || entries[0]["route"] != "healthz" || entries[0]["status"] != float64(http.StatusMethodNotAllowed) {
		t.Errorf("log entries = %v", entries)
	}
}

func TestClientRequestIDIsIgnored(t *testing.T) {
	server, logs := testServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/missing", nil)
	req.Header.Set("X-Request-ID", "client-canary-id")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	gotID := rec.Header().Get("X-Request-ID")
	if gotID == "client-canary-id" {
		t.Fatal("server accepted a client-supplied request ID")
	}
	if !strings.HasPrefix(gotID, "req_") {
		t.Errorf("X-Request-ID = %q, want req_ prefix", gotID)
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.RequestID != gotID {
		t.Errorf("request_id = %q, header = %q", errBody.RequestID, gotID)
	}
	if strings.Contains(logs.String(), "client-canary-id") {
		t.Errorf("logs contain client-supplied request ID")
	}
}

func TestCORS(t *testing.T) {
	allowedOrigin := "http://localhost:5173"

	t.Run("allowed origin gets CORS header", func(t *testing.T) {
		server, _ := testServer(t, nil)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		req.Header.Set("Origin", allowedOrigin)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
			t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, allowedOrigin)
		}
		if got := rec.Header().Get("Vary"); got != "Origin" {
			t.Errorf("Vary = %q, want Origin", got)
		}
	})

	t.Run("disallowed origin gets no CORS header", func(t *testing.T) {
		server, _ := testServer(t, nil)
		req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
		req.Header.Set("Origin", "https://evil.example.test")
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
		}
	})

	t.Run("preflight from allowed origin returns 204", func(t *testing.T) {
		server, logs := testServer(t, nil)
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/health", nil)
		req.Header.Set("Origin", allowedOrigin)
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
			t.Errorf("Access-Control-Allow-Origin = %q", got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Methods"); !strings.Contains(got, http.MethodGet) {
			t.Errorf("Access-Control-Allow-Methods = %q, want GET", got)
		}
		if got := rec.Header().Get("Access-Control-Allow-Headers"); got != "Content-Type" {
			t.Errorf("Access-Control-Allow-Headers = %q, want Content-Type", got)
		}
		if rec.Body.Len() != 0 {
			t.Errorf("preflight body = %q, want empty", rec.Body.String())
		}
		entries := decodeLogLines(t, logs)
		if len(entries) != 1 || entries[0]["route"] != "cors_preflight" {
			t.Errorf("log entries = %v, want route cors_preflight", entries)
		}
	})

	t.Run("preflight from disallowed origin is rejected", func(t *testing.T) {
		server, _ := testServer(t, nil)
		req := httptest.NewRequest(http.MethodOptions, "/api/v1/health", nil)
		req.Header.Set("Origin", "https://evil.example.test")
		req.Header.Set("Access-Control-Request-Method", http.MethodGet)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
		}
	})

	t.Run("empty allowed origins allows none", func(t *testing.T) {
		server, _ := testServer(t, func(cfg *config.Config) {
			cfg.AllowedOrigins = nil
		})
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		req.Header.Set("Origin", allowedOrigin)
		rec := httptest.NewRecorder()

		server.Handler().ServeHTTP(rec, req)

		if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
			t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
		}
	})
}

func TestLoggingHasOnlyOperationalFields(t *testing.T) {
	server, logs := testServer(t, nil)
	req := httptest.NewRequest(http.MethodGet, "/healthz?token=canary-query", nil)
	req.Header.Set("Authorization", "Bearer canary-header")
	req.Header.Set("X-Canary", "canary-header-two")
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	raw := logs.String()
	for _, forbidden := range []string{"canary", "token", "Bearer", "?token"} {
		if strings.Contains(raw, forbidden) {
			t.Errorf("logs contain %q: %s", forbidden, raw)
		}
	}

	entries := decodeLogLines(t, logs)
	if len(entries) != 1 {
		t.Fatalf("log lines = %d, want 1", len(entries))
	}
	wantKeys := []string{
		"time", "level", "msg", "request_id", "method", "route",
		"status", "response_bytes", "duration_ms",
	}
	if len(entries[0]) != len(wantKeys) {
		t.Errorf("log keys = %v, want exactly %v", entries[0], wantKeys)
	}
	for _, key := range wantKeys {
		if _, ok := entries[0][key]; !ok {
			t.Errorf("log entry is missing key %q", key)
		}
	}
	if entries[0]["msg"] != "http_request" {
		t.Errorf("msg = %v, want http_request", entries[0]["msg"])
	}
	if entries[0]["method"] != http.MethodGet {
		t.Errorf("method = %v, want GET", entries[0]["method"])
	}
	if entries[0]["route"] != "healthz" {
		t.Errorf("route = %v, want healthz", entries[0]["route"])
	}
	if entries[0]["status"] != float64(http.StatusOK) {
		t.Errorf("status = %v, want 200", entries[0]["status"])
	}
	if bytesOnWire, ok := entries[0]["response_bytes"].(float64); !ok || bytesOnWire <= 0 {
		t.Errorf("response_bytes = %v, want > 0", entries[0]["response_bytes"])
	}
	if entries[0]["request_id"] != rec.Header().Get("X-Request-ID") {
		t.Errorf("log request_id does not match response header")
	}
}

func TestResponseRecorderPreservesInterfaces(t *testing.T) {
	inner := httptest.NewRecorder()
	rec := statusRecorder(inner)
	if _, err := io.WriteString(rec, "ok"); err != nil {
		t.Fatalf("write error: %v", err)
	}
	if rec.status != http.StatusOK || rec.bytes != 2 {
		t.Errorf("status = %d, bytes = %d, want 200 and 2", rec.status, rec.bytes)
	}
	if rec.Unwrap() != inner {
		t.Error("Unwrap did not return the wrapped writer")
	}
}
