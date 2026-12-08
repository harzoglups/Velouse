package httpapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/adapter/sqlite"
)

type fakeStatus struct {
	st  sqlite.CollectorStatus
	err error
}

func (f fakeStatus) CollectorStatus(context.Context, time.Time) (sqlite.CollectorStatus, error) {
	return f.st, f.err
}

func get(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestHealthz(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	cases := []struct {
		name string
		st   fakeStatus
		code int
	}{
		{"fresh", fakeStatus{st: sqlite.CollectorStatus{LastSuccess: now.Add(-time.Minute)}}, 200},
		{"stale", fakeStatus{st: sqlite.CollectorStatus{LastSuccess: now.Add(-10 * time.Minute)}}, 503},
		{"empty", fakeStatus{}, 503},
		{"error", fakeStatus{err: errors.New("db")}, 503},
	}
	for _, c := range cases {
		s := &Server{Status: c.st, Now: func() time.Time { return now }}
		if rec := get(t, s.Handler(), "/healthz"); rec.Code != c.code {
			t.Errorf("%s: want %d, got %d (%s)", c.name, c.code, rec.Code, rec.Body)
		}
	}
}

func TestIndexAndCollector(t *testing.T) {
	s := &Server{Status: fakeStatus{st: sqlite.CollectorStatus{Stations: 466}}}
	h := s.Handler()
	if rec := get(t, h, "/"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Velouse") {
		t.Errorf("index: %d", rec.Code)
	}
	rec := get(t, h, "/api/collector")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"stations":466`) {
		t.Errorf("collector: %d %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Error("missing security header")
	}
}
