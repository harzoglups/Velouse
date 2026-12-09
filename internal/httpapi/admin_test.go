package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/usecase/analytics"
)

const browserUA = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 Version/18.0 Mobile/15E148 Safari/604.1"

func analyticsServer(t *testing.T) (*Server, *sqlite.AnalyticsStore) {
	t.Helper()
	store, err := sqlite.OpenAnalytics(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	s := testServer()
	s.Loc, _ = time.LoadLocation("Europe/Paris")
	s.Analytics = &analytics.Recorder{Store: store, Loc: s.Loc, Now: s.Now}
	hash, _ := bcrypt.GenerateFromPassword([]byte("s3cret"), bcrypt.MinCost)
	s.Admin = &AdminAuth{User: "me", Hash: hash}
	return s, store
}

func post(h http.Handler, body string, headers map[string]string) {
	req := httptest.NewRequest(http.MethodPost, "/api/hit", strings.NewReader(body))
	req.Header.Set("User-Agent", browserUA)
	req.RemoteAddr = "172.18.0.2:1234" // the reverse proxy
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	h.ServeHTTP(httptest.NewRecorder(), req)
}

func counters(t *testing.T, s *Server, store *sqlite.AnalyticsStore) map[string]int64 {
	t.Helper()
	s.Analytics.Flush(context.Background())
	rows, _ := store.Counters(context.Background(), "2000-01-01", "2100-01-01")
	out := map[string]int64{}
	for _, r := range rows {
		out[r.Metric+"|"+r.Key] += r.N
	}
	return out
}

func TestHitCountsAnonymously(t *testing.T) {
	s, store := analyticsServer(t)
	h := s.Handler()
	post(h, `{"k":"pv","p":"/","entry":true,"r":"https://www.google.com/search?q=velo","w":390}`, nil)
	post(h, `{"k":"pv","p":"/carte"}`, nil)
	post(h, `{"k":"ev","e":"trip","d":{"dep":"158,159","arr":"387","period":"12m","type":"electric","min":"9","ride":"auto"}}`, nil)
	post(h, `{"k":"ev","e":"station","d":{"id":"158"}}`, nil)
	// ignored: unknown page, opted out, bot, bad station id
	post(h, `{"k":"pv","p":"/secret"}`, nil)
	post(h, `{"k":"pv","p":"/"}`, map[string]string{"Sec-Gpc": "1"})
	post(h, `{"k":"pv","p":"/"}`, map[string]string{"User-Agent": "Googlebot/2.1"})
	post(h, `{"k":"ev","e":"station","d":{"id":"drop table"}}`, nil)

	c := counters(t, s, store)
	want := map[string]int64{
		"pageview|/": 1, "pageview|/carte": 1, "visitors|": 1, "visit|": 1,
		"referrer|google.com": 1, "device|mobile": 1, "browser|Safari": 1, "os|iOS": 1,
		"screen|< 480 px": 1, "trip|": 1, "trip_pair|158,159 → 387": 1,
		"option|period:12m": 1, "option|type:electric": 1, "option|ride:auto": 1, "station|158": 1,
	}
	for k, n := range want {
		if c[k] != n {
			t.Errorf("%s = %d, want %d", k, c[k], n)
		}
	}
	for k := range c {
		if strings.Contains(k, "secret") || strings.Contains(k, "drop") || strings.Contains(k, "min:9") || strings.Contains(k, "203.0.113") {
			t.Errorf("unexpected counter %s", k)
		}
	}
}

func TestAPIMetrics(t *testing.T) {
	s, store := analyticsServer(t)
	h := s.Handler()
	get(t, h, "/api/stations/158/heatmap")
	get(t, h, "/api/availability") // 400
	c := counters(t, s, store)
	if c["api|/api/stations/:id/heatmap"] != 1 || c["api_err|/api/availability|4xx"] != 1 || c["api_cache|/api/stations/:id/heatmap|miss"] != 1 {
		t.Errorf("api metrics: %v", c)
	}
}

func TestAdminAuthAndStats(t *testing.T) {
	s, _ := analyticsServer(t)
	h := s.Handler()
	req := func(user, pass string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/admin/api/stats?days=7", nil)
		if user != "" {
			r.SetBasicAuth(user, pass)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		return rec
	}
	if rec := req("", ""); rec.Code != 401 || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "Basic") {
		t.Fatalf("no credentials: %d", rec.Code)
	}
	if rec := req("me", "wrong"); rec.Code != 401 {
		t.Fatalf("bad password: %d", rec.Code)
	}
	rec := req("me", "s3cret")
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("good credentials: %d %s", rec.Code, rec.Body)
	}
	var body struct {
		Series []any          `json:"series"`
		System map[string]any `json:"system"`
	}
	json.Unmarshal(rec.Body.Bytes(), &body)
	if len(body.Series) != 7 || body.System == nil {
		t.Errorf("stats: %s", rec.Body)
	}
	if rec := get(t, h, "/admin"); rec.Code != 401 {
		t.Errorf("admin page must require auth: %d", rec.Code)
	}
}

func TestAdminLockout(t *testing.T) {
	a := &AdminAuth{User: "me", Hash: []byte("$2a$04$invalidinvalidinvalidinvalidinvalidinvalidinvalidinva")}
	a.fails = map[string][]time.Time{}
	now := time.Now()
	for i := 0; i < maxFailures; i++ {
		a.fail("x", now)
	}
	if !a.blocked("x", now) || a.blocked("y", now) {
		t.Error("lockout per client")
	}
	if a.blocked("x", now.Add(failureSpan+time.Second)) {
		t.Error("lockout must expire")
	}
}

func TestAdminDisabledWithoutCredentials(t *testing.T) {
	s, _ := analyticsServer(t)
	s.Admin = nil
	if rec := get(t, s.Handler(), "/admin"); rec.Code != 404 {
		t.Errorf("admin without credentials must not exist: %d", rec.Code)
	}
}

func TestDecodeHash(t *testing.T) {
	h, _ := bcrypt.GenerateFromPassword([]byte("x"), bcrypt.MinCost)
	if got, err := DecodeHash(base64.StdEncoding.EncodeToString(h)); err != nil || string(got) != string(h) {
		t.Errorf("decode: %v", err)
	}
	if _, err := DecodeHash("bm90IGEgaGFzaA=="); err == nil {
		t.Error("not a bcrypt hash must be rejected")
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "8.8.8.8:1"
	r.Header.Set("X-Forwarded-For", "1.1.1.1")
	if clientIP(r) != "8.8.8.8" {
		t.Error("headers from a public peer must be ignored")
	}
	r.RemoteAddr = "172.18.0.2:1"
	if clientIP(r) != "1.1.1.1" {
		t.Error("headers from the proxy must be used")
	}
}
