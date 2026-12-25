package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type contextKey int

const (
	requestIDKey contextKey = iota
	routeInfoKey
)

// routeInfo is a pointer in the request context so a route can record its
// name for the logging middleware, which runs outside the route.
type routeInfo struct {
	name string
}

var requestIDFallbackCounter atomic.Uint64

// withRequestID always creates a new ID. A client-supplied X-Request-ID is
// ignored so logs cannot be spoofed or filled with arbitrary text.
func withRequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newRequestID()
		w.Header().Set("X-Request-ID", id)
		ctx := context.WithValue(r.Context(), requestIDKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func newRequestID() string {
	var buf [12]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return "req_" + hex.EncodeToString(buf[:])
	}
	// crypto/rand failure is extremely rare. Do not fail the request; use a
	// time and counter value that is unique within this process.
	fallback := strconv.FormatInt(time.Now().UnixNano(), 36) + strconv.FormatUint(requestIDFallbackCounter.Add(1), 36)
	return "req_" + fallback
}

func requestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey).(string)
	return id
}

func routeNameFromContext(ctx context.Context) string {
	info, _ := ctx.Value(routeInfoKey).(*routeInfo)
	if info == nil || info.name == "" {
		return "unmatched"
	}
	return info.name
}

// statusRecorder captures the status code and response size for logging.
func statusRecorder(w http.ResponseWriter) *recorder {
	return &recorder{ResponseWriter: w}
}

type recorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (r *recorder) WriteHeader(status int) {
	if r.status != 0 {
		return
	}
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

func (r *recorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(data)
	r.bytes += n
	return n, err
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *recorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// withLogging writes one structured log line per request. It logs only
// operational metadata: never the path, query, headers, body or matched text.
func withLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		info := &routeInfo{name: "unmatched"}
		r = r.WithContext(context.WithValue(r.Context(), routeInfoKey, info))

		rec := statusRecorder(w)
		next.ServeHTTP(rec, r)

		status := rec.status
		if status == 0 {
			status = http.StatusOK
		}
		logger.LogAttrs(r.Context(), slog.LevelInfo, "http_request",
			slog.String("request_id", requestIDFromContext(r.Context())),
			slog.String("method", r.Method),
			slog.String("route", info.name),
			slog.Int("status", status),
			slog.Int("response_bytes", rec.bytes),
			slog.Int64("duration_ms", time.Since(start).Milliseconds()),
		)
	})
}

// withRecovery turns a panic into a safe JSON 500 response. The panic value
// is not logged because it could contain submitted text.
func withRecovery(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recover() != nil {
				logger.LogAttrs(r.Context(), slog.LevelError, "panic_recovered",
					slog.String("request_id", requestIDFromContext(r.Context())),
					slog.String("route", routeNameFromContext(r.Context())),
				)
				writeError(w, r, http.StatusInternalServerError, codeInternalError, messageInternalError)
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// withSecurityHeaders sets low-risk headers on every response.
func withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// Responses may contain submitted text in later phases. Do not cache.
		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// withCORS allows cross-origin browser requests only from configured origins.
func withCORS(allowedOrigins []string, next http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		allowed[strings.ToLower(origin)] = struct{}{}
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if _, ok := allowed[strings.ToLower(origin)]; ok {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				if r.Method == http.MethodOptions {
					if info, ok := r.Context().Value(routeInfoKey).(*routeInfo); ok {
						info.name = "cors_preflight"
					}
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
					w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
					w.Header().Set("Access-Control-Max-Age", "600")
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// withBodyLimit rejects a declared oversized body and wraps the reader so a
// chunked body also stops at the limit. Handlers that read a body map
// *http.MaxBytesError to PAYLOAD_TOO_LARGE.
func withBodyLimit(limit int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > limit {
			writeError(w, r, http.StatusRequestEntityTooLarge, codePayloadTooLarge, messagePayloadTooLarge)
			return
		}
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		next.ServeHTTP(w, r)
	})
}
