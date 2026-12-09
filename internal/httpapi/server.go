// Package httpapi exposes the HTTP API, the health check and the static site.
package httpapi

import (
	"context"
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"path/filepath"
	"time"

	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/usecase/analytics"
	"github.com/harzoglups/velouse/internal/usecase/search"
	"github.com/harzoglups/velouse/internal/usecase/stats"
)

//go:embed static
var static embed.FS

// StatusReader provides collection health figures.
type StatusReader interface {
	CollectorStatus(ctx context.Context, now time.Time) (sqlite.CollectorStatus, error)
}

// Server holds the HTTP dependencies.
type Server struct {
	Status       StatusReader
	StationsRepo StationReader
	Stats        *stats.Service
	Places       *search.Index  // optional: place search (/api/places)
	Rides        RideMatrix     // optional: ride matrix (/api/ride falls back to an estimate)
	Loc          *time.Location // local time zone (default UTC)
	MaxAge       time.Duration  // max age of the last successful collection for /healthz (default 5 min)
	Now          func() time.Time
	Log          *slog.Logger
	Version      string
	Site         fs.FS               // built site; nil = embedded placeholder page
	TilesDir     string              // map assets directory; empty or missing = no /tiles/
	Analytics    *analytics.Recorder // optional: anonymous audience measurement
	Admin        *AdminAuth          // optional: /admin (disabled without credentials)
	DataDir      string              // disk usage on /admin; <DataDir>/site: extra files served at the root
	DataRange    func(ctx context.Context) (first, last string, err error)

	cache     *responseCache
	summaries summaryCache
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	if s.MaxAge == 0 {
		s.MaxAge = 5 * time.Minute
	}
	if s.Now == nil {
		s.Now = time.Now
	}
	if s.Log == nil {
		s.Log = slog.Default()
	}
	if s.Loc == nil {
		s.Loc = time.UTC
	}
	s.cache = newResponseCache()
	site := s.Site
	if site == nil {
		site, _ = fs.Sub(static, "static")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /api/collector", s.collector)
	if s.Stats != nil && s.StationsRepo != nil {
		mux.HandleFunc("GET /api/stations", s.stations)
		mux.HandleFunc("GET /api/stations/{id}/heatmap", s.heatmap)
		mux.HandleFunc("GET /api/stations/{id}/monthly", s.monthly)
		mux.HandleFunc("GET /api/availability", s.availability)
		mux.HandleFunc("GET /api/trip", s.trip)
		mux.HandleFunc("GET /api/ride", s.ride)
	}
	if s.Places != nil {
		mux.HandleFunc("GET /api/places", s.places)
	}
	if s.TilesDir != "" && dirExists(s.TilesDir) {
		mux.Handle("GET /tiles/", tilesHandler(s.TilesDir))
	}
	extraDir := ""
	if s.DataDir != "" {
		extraDir = filepath.Join(s.DataDir, "site")
	}
	pages := siteHandler(site, func(r *http.Request) pageMeta {
		return s.pageFor(r.Context(), path.Clean(r.URL.Path), baseURL(r))
	}, extraDir)
	mux.HandleFunc("GET /sitemap.xml", s.sitemap)
	mux.HandleFunc("GET /robots.txt", robots)
	if s.Analytics != nil {
		pages := siteHandler(site, nil, "")
		mux.HandleFunc("POST /api/hit", s.hit)
		// /admin: the SPA page and its data, behind authentication
		mux.Handle("GET /admin", s.Admin.Wrap(pages))
		mux.Handle("GET /admin/{rest...}", s.Admin.Wrap(pages))
		mux.Handle("GET /admin/api/stats", s.Admin.Wrap(http.HandlerFunc(s.adminStats)))
	}
	mux.Handle("GET /", pages)
	return securityHeaders(withGzip(s.withAPIMetrics(mux)))
}

type health struct {
	Status      string    `json:"status"`
	LastSuccess time.Time `json:"last_success,omitzero"`
	AgeSeconds  int       `json:"age_s"`
	Version     string    `json:"version"`
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	st, err := s.Status.CollectorStatus(r.Context(), now)
	h := health{Status: "ok", Version: s.Version, AgeSeconds: -1}
	code := http.StatusOK
	switch {
	case err != nil:
		s.Log.Error("healthz", "err", err)
		h.Status, code = "error", http.StatusServiceUnavailable
	case st.LastSuccess.IsZero():
		h.Status, code = "no data yet", http.StatusServiceUnavailable
	default:
		h.LastSuccess = st.LastSuccess
		h.AgeSeconds = int(now.Sub(st.LastSuccess).Seconds())
		if now.Sub(st.LastSuccess) > s.MaxAge {
			h.Status, code = "stale", http.StatusServiceUnavailable
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, code, h)
}

func (s *Server) collector(w http.ResponseWriter, r *http.Request) {
	st, err := s.Status.CollectorStatus(r.Context(), s.Now())
	if err != nil {
		s.Log.Error("collector status", "err", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, st)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}
