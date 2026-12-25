package httpapi

import (
	"log/slog"
	"net/http"
	"sync/atomic"

	"github.com/PIYUSH-NEXTGEN/KAGE/backend/go-api/internal/config"
)

// Server owns the API routes and the readiness state.
type Server struct {
	cfg    config.Config
	logger *slog.Logger
	ready  atomic.Bool
}

// New builds a Server. It starts ready.
func New(cfg config.Config, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{cfg: cfg, logger: logger}
	s.ready.Store(true)
	return s
}

// SetReady marks the server ready or not ready. Readiness returns 503 while
// the process is shutting down so load balancers stop sending requests.
func (s *Server) SetReady(ready bool) {
	s.ready.Store(ready)
}

// Handler returns the HTTP handler with all middleware applied.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/healthz", getOnly("healthz", s.handleHealthz))
	mux.Handle("/readyz", getOnly("readyz", s.handleReadyz))
	mux.Handle("/api/v1/health", getOnly("api_v1_health", s.handleAPIHealth))
	mux.Handle("/", named("not_found", http.HandlerFunc(handleNotFound)))

	return withRequestID(
		withLogging(s.logger,
			withSecurityHeaders(
				withRecovery(s.logger,
					withCORS(s.cfg.AllowedOrigins,
						withBodyLimit(s.cfg.MaxRequestBodyBytes, mux))))))
}

// named records a route name for the log line. The raw URL path is not logged.
func named(name string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if info, ok := r.Context().Value(routeInfoKey).(*routeInfo); ok {
			info.name = name
		}
		next.ServeHTTP(w, r)
	})
}

func getOnly(name string, handler http.HandlerFunc) http.Handler {
	return named(name, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeError(w, r, http.StatusMethodNotAllowed, codeMethodNotAllowed, messageMethodNotAllowed)
			return
		}
		handler(w, r)
	}))
}

type statusResponse struct {
	Status string `json:"status"`
}

type readyResponse struct {
	Status string `json:"status"`
}

type apiHealthResponse struct {
	Status     string `json:"status"`
	APIVersion string `json:"api_version"`
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, statusResponse{Status: "ok"})
}

func (s *Server) handleReadyz(w http.ResponseWriter, _ *http.Request) {
	if !s.ready.Load() {
		writeJSON(w, http.StatusServiceUnavailable, readyResponse{Status: "not_ready"})
		return
	}
	writeJSON(w, http.StatusOK, readyResponse{Status: "ready"})
}

func (s *Server) handleAPIHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, apiHealthResponse{Status: "ok", APIVersion: "v1"})
}

func handleNotFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, http.StatusNotFound, codeRouteNotFound, messageRouteNotFound)
}
