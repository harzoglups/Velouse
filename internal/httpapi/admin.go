package httpapi

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// --- authentication of /admin ---

// AdminAuth protects /admin with HTTP Basic authentication. Only a bcrypt
// hash of the password is known (ADMIN_PASSWORD_HASH, base64-encoded).
type AdminAuth struct {
	User string
	Hash []byte // bcrypt

	mu    sync.Mutex
	fails map[string][]time.Time // per client, recent failures
}

// DecodeHash decodes a base64-encoded bcrypt hash (as printed by `velouse hash-password`).
func DecodeHash(b64 string) ([]byte, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(b64))
	if err != nil {
		return nil, err
	}
	if _, err := bcrypt.Cost(b); err != nil {
		return nil, err
	}
	return b, nil
}

const (
	maxFailures  = 10
	failureSpan  = 15 * time.Minute
	failureDelay = 700 * time.Millisecond
)

func (a *AdminAuth) blocked(client string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	recent := a.fails[client][:0]
	for _, t := range a.fails[client] {
		if now.Sub(t) < failureSpan {
			recent = append(recent, t)
		}
	}
	a.fails[client] = recent
	return len(recent) >= maxFailures
}

func (a *AdminAuth) fail(client string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fails[client] = append(a.fails[client], now)
}

// Wrap requires valid credentials; without configuration /admin does not exist.
func (a *AdminAuth) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a == nil || a.User == "" || len(a.Hash) == 0 {
			http.NotFound(w, r)
			return
		}
		a.mu.Lock()
		if a.fails == nil {
			a.fails = map[string][]time.Time{}
		}
		a.mu.Unlock()
		client := clientIP(r)
		now := time.Now()
		if a.blocked(client, now) {
			http.Error(w, "too many attempts, try again later", http.StatusTooManyRequests)
			return
		}
		user, pass, ok := r.BasicAuth()
		userOK := subtle.ConstantTimeCompare(sha(user), sha(a.User)) == 1
		if !ok || bcrypt.CompareHashAndPassword(a.Hash, []byte(pass)) != nil || !userOK {
			if ok {
				a.fail(client, now)
				time.Sleep(failureDelay)
			}
			w.Header().Set("WWW-Authenticate", `Basic realm="Velouse admin", charset="UTF-8"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Robots-Tag", "noindex")
		next.ServeHTTP(w, r)
	})
}

func sha(s string) []byte {
	h := sha256.Sum256([]byte(s))
	return h[:]
}

// --- statistics ---

type keyCount struct {
	Key string `json:"key"`
	N   int64  `json:"n"`
}

type dayStats struct {
	Day     string           `json:"day"`
	Metrics map[string]int64 `json:"metrics"`
}

type apiStat struct {
	Endpoint string  `json:"endpoint"`
	Calls    int64   `json:"calls"`
	Errors   int64   `json:"errors"`
	P50      string  `json:"p50_ms"`
	P95      string  `json:"p95_ms"`
	CacheHit float64 `json:"cache_hit"` // share of cached answers, -1 if not cached
}

// dailyMetrics are summed per day (charts, totals and comparisons).
var dailyMetrics = []string{"visitors", "visit", "pageview", "trip", "station", "place", "map"}

// topMetrics are ranked by key over the period.
var topMetrics = []string{"pageview", "referrer", "device", "browser", "os", "screen", "standalone", "hour", "trip_pair", "station", "place", "map", "option"}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	days, err := intParam(r.URL.Query(), "days", 30, 1, 730)
	if err != nil {
		s.fail(w, err)
		return
	}
	today := s.Now().In(s.Loc)
	to := today.Format("2006-01-02")
	from := today.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	prevTo := today.AddDate(0, 0, -days).Format("2006-01-02")
	prevFrom := today.AddDate(0, 0, -(2*days - 1)).Format("2006-01-02")

	// include what is not flushed yet
	if err := s.Analytics.Flush(r.Context()); err != nil {
		s.Log.Error("analytics flush", "err", err)
	}
	rows, err := s.Analytics.Store.Counters(r.Context(), prevFrom, to)
	if err != nil {
		s.fail(w, err)
		return
	}

	byDay := map[string]map[string]int64{}
	totals, prev := map[string]int64{}, map[string]int64{}
	tops := map[string]map[string]int64{}
	api := map[string]*apiAgg{}
	isDaily := set(dailyMetrics)
	isTop := set(topMetrics)
	for _, row := range rows {
		current := row.Day >= from
		if isDaily[row.Metric] {
			if current {
				totals[row.Metric] += row.N
				if byDay[row.Day] == nil {
					byDay[row.Day] = map[string]int64{}
				}
				byDay[row.Day][row.Metric] += row.N
			} else {
				prev[row.Metric] += row.N
			}
		}
		if !current {
			continue
		}
		if isTop[row.Metric] && row.Key != "" {
			if tops[row.Metric] == nil {
				tops[row.Metric] = map[string]int64{}
			}
			tops[row.Metric][row.Key] += row.N
		}
		if strings.HasPrefix(row.Metric, "api") {
			ep, detail, _ := strings.Cut(row.Key, "|")
			agg := api[ep]
			if agg == nil {
				agg = &apiAgg{ms: map[string]int64{}, cache: map[string]int64{}}
				api[ep] = agg
			}
			switch row.Metric {
			case "api":
				agg.calls += row.N
			case "api_err":
				agg.errors += row.N
			case "api_ms":
				agg.ms[detail] += row.N
			case "api_cache":
				agg.cache[detail] += row.N
			}
		}
	}

	series := make([]dayStats, 0, days)
	for d := 0; d < days; d++ {
		day := today.AddDate(0, 0, -(days - 1 - d)).Format("2006-01-02")
		series = append(series, dayStats{Day: day, Metrics: byDay[day]})
	}
	topOut := map[string][]keyCount{}
	for metric, keys := range tops {
		list := make([]keyCount, 0, len(keys))
		for k, n := range keys {
			list = append(list, keyCount{k, n})
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].N != list[j].N {
				return list[i].N > list[j].N
			}
			return list[i].Key < list[j].Key
		})
		if metric != "hour" && len(list) > 20 {
			list = list[:20]
		}
		topOut[metric] = list
	}
	apiOut := make([]apiStat, 0, len(api))
	for ep, agg := range api {
		apiOut = append(apiOut, agg.stat(ep))
	}
	sort.Slice(apiOut, func(i, j int) bool { return apiOut[i].Calls > apiOut[j].Calls })

	writeJSON(w, http.StatusOK, map[string]any{
		"from": from, "to": to, "prev_from": prevFrom, "prev_to": prevTo,
		"series": series, "totals": totals, "prev_totals": prev,
		"tops": topOut, "api": apiOut,
		"system": s.system(r.Context()),
	})
}

type apiAgg struct {
	calls, errors int64
	ms            map[string]int64
	cache         map[string]int64
}

func (a *apiAgg) stat(ep string) apiStat {
	st := apiStat{Endpoint: ep, Calls: a.calls, Errors: a.errors, CacheHit: -1}
	var total int64
	for _, n := range a.ms {
		total += n
	}
	bounds := append(append([]string{}, bucketNames()...), "inf")
	pct := func(p float64) string {
		var cum int64
		for _, b := range bounds {
			cum += a.ms[b]
			if total > 0 && float64(cum) >= p*float64(total) {
				if b == "inf" {
					return "> 2500"
				}
				return "< " + b
			}
		}
		return ""
	}
	st.P50, st.P95 = pct(0.5), pct(0.95)
	if hit, miss := a.cache["hit"], a.cache["miss"]; hit+miss > 0 {
		st.CacheHit = float64(hit) / float64(hit+miss)
	}
	return st
}

func bucketNames() []string {
	out := make([]string, len(latencyBuckets))
	for i, b := range latencyBuckets {
		out[i] = strconv.Itoa(b)
	}
	return out
}

func set(xs []string) map[string]bool {
	m := make(map[string]bool, len(xs))
	for _, x := range xs {
		m[x] = true
	}
	return m
}

// --- system status ---

func (s *Server) system(ctx context.Context) map[string]any {
	out := map[string]any{"version": s.Version}
	if st, err := s.Status.CollectorStatus(ctx, s.Now()); err == nil {
		out["collector"] = st
	}
	if s.DataRange != nil {
		if first, last, err := s.DataRange(ctx); err == nil {
			out["data_first_day"], out["data_last_day"] = first, last
		}
	}
	if s.Rides != nil {
		if m := s.Rides.Matrix(); m != nil {
			out["ride_matrix"] = map[string]any{"generated": m.Generated, "stations": len(m.IDs)}
		}
	}
	if s.Places != nil {
		out["places"] = s.Places.Len()
	}
	if s.DataDir != "" {
		sizes := map[string]int64{}
		for _, name := range []string{"velouse.db", "velouse.db-wal", "analytics.db", "raw", "backups", "tiles", "osrm", "ride"} {
			sizes[name] = dirSize(filepath.Join(s.DataDir, name))
		}
		out["sizes"] = sizes
		var st syscall.Statfs_t
		if syscall.Statfs(s.DataDir, &st) == nil {
			out["disk_free"] = uint64(st.Bavail) * uint64(st.Bsize)
			out["disk_total"] = uint64(st.Blocks) * uint64(st.Bsize)
		}
	}
	return out
}

func dirSize(path string) int64 {
	fi, err := os.Stat(path)
	if err != nil {
		return 0
	}
	if !fi.IsDir() {
		return fi.Size()
	}
	var total int64
	filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
