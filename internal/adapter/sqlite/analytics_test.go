package sqlite

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/harzoglups/velouse/internal/usecase/analytics"
)

func TestAnalyticsStore(t *testing.T) {
	ctx := context.Background()
	s, err := OpenAnalytics(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	k := analytics.Key{Metric: "pageview", Key: "/"}
	s.Add(ctx, "2026-12-09", map[analytics.Key]int64{k: 2})
	s.Add(ctx, "2026-12-09", map[analytics.Key]int64{k: 3})
	rows, _ := s.Counters(ctx, "2026-12-01", "2026-12-31")
	if len(rows) != 1 || rows[0].N != 5 {
		t.Fatalf("rows %+v", rows)
	}
	salt, _ := s.Salt(ctx, "2026-12-09")
	again, _ := s.Salt(ctx, "2026-12-09")
	if string(salt) != string(again) || len(salt) != 32 {
		t.Error("salt must be stable within the day")
	}
	if ok, _ := s.AddVisitor(ctx, "2026-12-09", []byte("h")); !ok {
		t.Error("first visitor")
	}
	if ok, _ := s.AddVisitor(ctx, "2026-12-09", []byte("h")); ok {
		t.Error("duplicate visitor")
	}
	next, _ := s.Salt(ctx, "2026-12-10")
	if string(next) == string(salt) {
		t.Error("new day, new salt")
	}
	var n int
	s.db.QueryRow(`SELECT count(*) FROM day_visitors`).Scan(&n)
	var m int
	s.db.QueryRow(`SELECT count(*) FROM day_salt`).Scan(&m)
	if n != 0 || m != 1 {
		t.Errorf("old fingerprints/salts must be deleted: visitors=%d salts=%d", n, m)
	}
}
