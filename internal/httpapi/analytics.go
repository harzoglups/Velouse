package httpapi

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/harzoglups/velouse/internal/usecase/analytics"
)

// --- client IP (behind the reverse proxy) ---

// clientIP returns the visitor's address. X-Forwarded-For / X-Real-IP are
// trusted only when the direct peer is a private address (the proxy).
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsPrivate() || peer.IsLoopback()) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			first, _, _ := strings.Cut(xff, ",")
			return strings.TrimSpace(first)
		}
		if xr := r.Header.Get("X-Real-Ip"); xr != "" {
			return xr
		}
	}
	return host
}

// optedOut reports Do Not Track / Global Privacy Control requests.
func optedOut(r *http.Request) bool {
	return r.Header.Get("Dnt") == "1" || r.Header.Get("Sec-Gpc") == "1"
}

// --- technical metrics of the API ---

var latencyBuckets = []int{10, 25, 50, 100, 250, 500, 1000, 2500}

func latencyBucket(d time.Duration) string {
	ms := int(d.Milliseconds())
	for _, b := range latencyBuckets {
		if ms < b {
			return strconv.Itoa(b)
		}
	}
	return "inf"
}

var idSegment = regexp.MustCompile(`/[0-9]+(/|$)`)

// endpoint normalises an API path: /api/stations/158/heatmap → /api/stations/:id/heatmap
func endpoint(p string) string { return idSegment.ReplaceAllString(p, "/:id$1") }

type statusWriter struct {
	http.ResponseWriter
	code int
}

func (w *statusWriter) WriteHeader(c int) {
	w.code = c
	w.ResponseWriter.WriteHeader(c)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

// withAPIMetrics counts calls, errors, latency and cache use per API endpoint
// (technical figures, nothing about the visitor).
func (s *Server) withAPIMetrics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.Analytics == nil || !strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/api/hit" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		ep := endpoint(r.URL.Path)
		s.Analytics.Count("api", ep, 1)
		if sw.code >= 400 {
			s.Analytics.Count("api_err", ep+"|"+strconv.Itoa(sw.code/100)+"xx", 1)
		}
		s.Analytics.Count("api_ms", ep+"|"+latencyBucket(time.Since(start)), 1)
		if c := w.Header().Get("X-Cache"); c != "" {
			s.Analytics.Count("api_cache", ep+"|"+c, 1)
		}
	})
}

// --- beacon sent by the pages ---

// hit is what a page sends: a page view or an event. Everything is checked
// against lists of allowed values; nothing free-form is stored.
type hit struct {
	Kind       string            `json:"k"` // "pv" or "ev"
	Path       string            `json:"p"`
	Entry      bool              `json:"entry"` // first page of this visit (page load)
	Referrer   string            `json:"r"`
	Width      int               `json:"w"`
	Standalone bool              `json:"s"` // installed app (PWA)
	Event      string            `json:"e"`
	Data       map[string]string `json:"d"`
}

var pages = map[string]bool{"/": true, "/carte": true, "/station": true, "/a-propos": true}

var optionValues = map[string]map[string]bool{
	"period": {"all": true, "12m": true, "6m": true, "3m": true, "1m": true, "1w": true},
	"days":   {"1-5": true, "6-7": true, "all": true},
	"type":   {"any": true, "electric": true},
	"min":    {"1": true, "2": true, "3": true, "4": true, "5": true},
	"ride":   {"auto": true, "manual": true},
	"back":   {"yes": true, "no": true},
}

var placeCategory = regexp.MustCompile(`^[\p{L} ,’'\-]{1,40}$`)

func screenBucket(w int) string {
	switch {
	case w <= 0:
		return ""
	case w < 480:
		return "< 480 px"
	case w < 768:
		return "480–767 px"
	case w < 1024:
		return "768–1023 px"
	case w < 1440:
		return "1024–1439 px"
	}
	return "≥ 1440 px"
}

func referrerHost(ref, self string) string {
	if ref == "" {
		return "direct"
	}
	u, err := url.Parse(ref)
	if err != nil || u.Host == "" {
		return "direct"
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if h == strings.TrimPrefix(strings.ToLower(self), "www.") || len(h) > 100 {
		return "direct"
	}
	return h
}

func (s *Server) hit(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNoContent) // never tell the page anything
	if s.Analytics == nil || optedOut(r) {
		return
	}
	ua := r.UserAgent()
	client := analytics.ParseUA(ua)
	if client.Bot {
		return
	}
	var h hit
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&h); err != nil {
		return
	}
	a := s.Analytics
	switch h.Kind {
	case "pv":
		if !pages[h.Path] {
			return
		}
		a.Count("pageview", h.Path, 1)
		a.Count("hour", s.Now().In(s.Loc).Format("15"), 1)
		a.Visitor(r.Context(), clientIP(r), ua)
		if h.Entry {
			a.Count("visit", "", 1)
			a.Count("referrer", referrerHost(h.Referrer, r.Host), 1)
			a.Count("device", client.Device, 1)
			a.Count("browser", client.Browser, 1)
			a.Count("os", client.OS, 1)
			if b := screenBucket(h.Width); b != "" {
				a.Count("screen", b, 1)
			}
			if h.Standalone {
				a.Count("standalone", "application installée", 1)
			} else {
				a.Count("standalone", "navigateur", 1)
			}
		}
	case "ev":
		switch h.Event {
		case "trip":
			dep, err1 := parseIDs(h.Data["dep"])
			arr, err2 := parseIDs(h.Data["arr"])
			if err1 != nil || err2 != nil {
				return
			}
			a.Count("trip", "", 1)
			a.Count("trip_pair", joinIDs(dep)+" → "+joinIDs(arr), 1)
			for name, allowed := range optionValues {
				if v := h.Data[name]; allowed[v] {
					a.Count("option", name+":"+v, 1)
				}
			}
		case "station":
			if ids, err := parseIDs(h.Data["id"]); err == nil && len(ids) == 1 {
				a.Count("station", string(ids[0]), 1)
			}
		case "place":
			if c := h.Data["category"]; placeCategory.MatchString(c) {
				a.Count("place", c, 1)
			}
		case "map":
			if p := h.Data["page"]; pages[p] {
				a.Count("map", p, 1)
			}
		}
	}
}

func joinIDs[T ~string](ids []T) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = string(id)
	}
	return strings.Join(parts, ",")
}
