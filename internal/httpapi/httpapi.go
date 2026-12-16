// Package httpapi serves the plugin's HTTP endpoints behind Nginx UI.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/peerless2012/plugin-goaccess/internal/config"
	"github.com/peerless2012/plugin-goaccess/internal/logs"
	"github.com/peerless2012/plugin-goaccess/internal/report"
)

// LogResolver lists access logs and maps ids to them.
type LogResolver interface {
	List(ctx context.Context) ([]logs.Entry, error)
	Find(ctx context.Context, id string) (logs.Entry, bool, error)
}

// Reporter checks goaccess and builds reports.
type Reporter interface {
	Status(ctx context.Context, cfg config.Config) report.Status
	Generate(ctx context.Context, req report.Request) (report.Result, error)
}

// Server holds the endpoint dependencies.
type Server struct {
	Logs   LogResolver
	Report Reporter
	Config func() config.Config
}

// Handler returns the endpoint mux. Authentication is done by Nginx UI and
// the SDK before a request reaches it.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.status)
	mux.HandleFunc("GET /logs", s.logs)
	mux.HandleFunc("GET /report", s.report)
	return mux
}

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	st := s.Report.Status(r.Context(), s.Config())
	writeJSON(w, http.StatusOK, map[string]any{"goaccess": st})
}

func (s *Server) logs(w http.ResponseWriter, r *http.Request) {
	entries, err := s.Logs.List(r.Context())
	if err != nil {
		log.Printf("goaccess: list logs failed: %v", err)
		writeError(w, http.StatusInternalServerError, "logs_unavailable", "could not list the nginx access logs")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": entries})
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	entry, ok, err := s.Logs.Find(r.Context(), q.Get("log"))
	if err != nil {
		log.Printf("goaccess: list logs failed: %v", err)
		writeError(w, http.StatusInternalServerError, "logs_unavailable", "could not list the nginx access logs")
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid_log", "unknown log")
		return
	}
	res, err := s.Report.Generate(r.Context(), report.Request{
		Entry:   entry,
		Refresh: q.Get("refresh") == "1",
		Config:  s.Config(),
	})
	if err != nil {
		var re *report.Error
		switch {
		case errors.As(err, &re):
			if re.Status >= 500 {
				log.Printf("goaccess: report failed: %s", re.Code)
			}
			writeError(w, re.Status, re.Code, re.Message)
		case errors.Is(err, context.Canceled):
			// The client went away.
		default:
			log.Printf("goaccess: report failed: %v", err)
			writeError(w, http.StatusInternalServerError, "goaccess_failed", "could not generate the report")
		}
		return
	}
	f, err := os.Open(res.Path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "goaccess_failed", "could not read the report")
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Report-Generated-At", res.Generated.Format(time.RFC3339))
	h.Set("Access-Control-Expose-Headers", "X-Report-Generated-At")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]string{"error": errCode, "message": msg})
}
