package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/PIYUSH-NEXTGEN/KAGE/backend/go-api/internal/config"
)

func TestPanicRecoveryReturnsSafeError(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))

	panicHandler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("panic canary secret value")
	})
	handler := withRequestID(withLogging(logger, withRecovery(logger, panicHandler)))

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.Code != "INTERNAL_ERROR" || errBody.Message != messageInternalError {
		t.Errorf("error = %+v", errBody)
	}
	if errBody.RequestID == "" || errBody.RequestID != rec.Header().Get("X-Request-ID") {
		t.Errorf("request_id = %q, header = %q", errBody.RequestID, rec.Header().Get("X-Request-ID"))
	}

	raw := logs.String()
	if strings.Contains(raw, "panic canary") || strings.Contains(raw, "/boom") {
		t.Errorf("logs leak panic value or path: %s", raw)
	}
	if !strings.Contains(raw, "panic_recovered") {
		t.Errorf("logs do not record the recovery: %s", raw)
	}
	if !strings.Contains(raw, `"status":500`) {
		t.Errorf("request log does not record status 500: %s", raw)
	}
}

func TestBodyLimitRejectsDeclaredOversizedBody(t *testing.T) {
	handlerCalled := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		handlerCalled = true
		writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
	})
	handler := withRequestID(withBodyLimit(10, next))

	req := httptest.NewRequest(http.MethodPost, "/anything", strings.NewReader("01234567890"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if handlerCalled {
		t.Error("handler ran for an oversized body")
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.Code != "PAYLOAD_TOO_LARGE" || errBody.Message != messagePayloadTooLarge {
		t.Errorf("error = %+v", errBody)
	}
	if rec.Body.Len() > 0 && strings.Contains(rec.Body.String(), "0123456789") {
		t.Error("response echoed request body")
	}
}

func TestBodyLimitStopsChunkedBody(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				writeError(w, r, http.StatusRequestEntityTooLarge, codePayloadTooLarge, messagePayloadTooLarge)
				return
			}
			writeError(w, r, http.StatusBadRequest, "INVALID_REQUEST", "The request could not be processed.")
			return
		}
		writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
	})
	handler := withRequestID(withBodyLimit(10, next))

	req := httptest.NewRequest(http.MethodPost, "/anything", strings.NewReader("01234567890"))
	req.ContentLength = -1 // unknown length, like a chunked request
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	errBody := decodeError(t, rec.Body.Bytes())
	if errBody.Code != "PAYLOAD_TOO_LARGE" {
		t.Errorf("code = %q, want PAYLOAD_TOO_LARGE", errBody.Code)
	}

	// A body exactly at the limit passes.
	req = httptest.NewRequest(http.MethodPost, "/anything", strings.NewReader("0123456789"))
	req.ContentLength = -1
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("at-limit status = %d, want 200", rec.Code)
	}
}

func TestServerAppliesBodyLimitMiddleware(t *testing.T) {
	server, _ := testServer(t, func(cfg *config.Config) {
		cfg.MaxRequestBodyBytes = 10
	})
	req := httptest.NewRequest(http.MethodGet, "/healthz", strings.NewReader("01234567890"))
	rec := httptest.NewRecorder()

	server.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}
