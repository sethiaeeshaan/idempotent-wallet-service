package api

import (
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/sethiaeeshaan/idempotent-wallet-service/internal/store"
)

func NewRouter(s *store.Store) http.Handler {
	h := handler{store: s}
	mux := http.NewServeMux()
	register := func(method, path string, serve http.HandlerFunc) {
		mux.HandleFunc(method+" "+path, serve)
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			allow := method
			if method == http.MethodGet {
				allow = "GET, HEAD"
			}
			w.Header().Set("Allow", allow)
			writeProblem(w, http.StatusMethodNotAllowed, "method_not_allowed", "method not allowed")
		})
	}
	register("POST", "/accounts", h.create)
	register("GET", "/accounts/{id}", h.account)
	register("POST", "/accounts/{id}/deposits", h.deposit)
	register("POST", "/transfers", h.transfer)
	register("GET", "/healthz", h.health)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeProblem(w, http.StatusNotFound, "not_found", "route not found")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		response := &statusWriter{ResponseWriter: w}
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Error("request panic", "panic", recovered, "stack", string(debug.Stack()))
				if response.status == 0 {
					writeProblem(response, http.StatusInternalServerError, "internal", "internal server error")
				}
			}
			slog.Info("request", "method", r.Method, "path", r.URL.Path, "status", response.status, "duration", time.Since(start))
		}()
		mux.ServeHTTP(response, r)
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
