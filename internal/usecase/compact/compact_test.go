package compact_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/collect"
	"github.com/harzoglups/velouse/internal/usecase/compact"
)

// End-to-end through the real SQLite store: observations → series → read back.
func TestPendingCompactsCompleteDays(t *testing.T) {
	ctx := context.Background()
	loc, _ := time.LoadLocation("Europe/Paris")
	store, err := sqlite.Open(filepath.Join(t.TempDir(), "t.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	open := domain.Status{Installed: true, Renting: true, Returning: true, Connected: true}
	start := time.Date(2026, 12, 7, 22, 0, 0, 0, loc)
	// poll every minute from Dec 7 22:00 to Dec 9 01:00; station 1 has 3 bikes,
	// becomes empty at Dec 8 08:00.
	for t0 := start; t0.Before(time.Date(2026, 12, 9, 1, 0, 0, 0, loc)); t0 = t0.Add(time.Minute) {
		if err := store.RecordRun(ctx, collect.Run{At: t0, OK: true}); err != nil {
			t.Fatal(err)
		}
	}
	s1 := open
	s1.Mech = 3
	store.SaveObservations(ctx, start, map[domain.StationID]domain.Status{"1": s1})
	s1.Mech = 0
	store.SaveObservations(ctx, time.Date(2026, 12, 8, 8, 0, 20, 0, loc), map[domain.StationID]domain.Status{"1": s1})

	c := &compact.Compactor{Store: store, Loc: loc}
	n, err := c.Pending(ctx, time.Date(2026, 12, 9, 3, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 { // Dec 7 (partial) and Dec 8; not Dec 9 (today)
		t.Fatalf("want 2 days compacted, got %d", n)
	}
	if n, _ := c.Pending(ctx, time.Date(2026, 12, 9, 4, 0, 0, 0, loc)); n != 0 {
		t.Errorf("second run should do nothing, did %d", n)
	}

	got, err := store.Series(ctx, []domain.StationID{"1"}, "2026-12-08", "2026-12-08", nil)
	if err != nil {
		t.Fatal(err)
	}
	ds := got["2026-12-08"]["1"]
	if ds == nil || ds.Source != domain.SourceLive || ds.Resolution != 60 {
		t.Fatalf("series: %+v", ds)
	}
	if m := ds.Minutes[7*60+59]; !m.Known() || m.Mech != 3 {
		t.Errorf("07:59 = %+v", m)
	}
	if m := ds.Minutes[8*60]; !m.Known() || m.Mech != 0 {
		t.Errorf("08:00 = %+v", m)
	}
	// Dec 7 before 22:00 is unknown
	if ds7 := mustDay(t, store, "2026-12-07"); ds7.Minutes[21*60].Known() || !ds7.Minutes[22*60+5].Known() {
		t.Error("Dec 7 coverage wrong")
	}
}

func mustDay(t *testing.T, s *sqlite.Store, day string) *domain.DaySeries {
	t.Helper()
	got, err := s.Series(context.Background(), []domain.StationID{"1"}, day, day, nil)
	if err != nil || got[day]["1"] == nil {
		t.Fatalf("missing %s: %v", day, err)
	}
	return got[day]["1"]
}

func TestLiveWinsOverArchive(t *testing.T) {
	ctx := context.Background()
	store, _ := sqlite.Open(filepath.Join(t.TempDir(), "t.db"), false)
	defer store.Close()
	a := domain.DaySeries{Station: "1", Day: "2026-12-08", Source: domain.SourceArchive, Resolution: 900}
	l := domain.DaySeries{Station: "1", Day: "2026-12-08", Source: domain.SourceLive, Resolution: 60}
	a.Minutes[0].Mech, l.Minutes[0].Mech = 1, 2
	if err := store.SaveSeries(ctx, []domain.DaySeries{a, l}); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Series(ctx, []domain.StationID{"1"}, "2026-12-08", "2026-12-08", nil)
	if ds := got["2026-12-08"]["1"]; ds.Source != domain.SourceLive || ds.Minutes[0].Mech != 2 {
		t.Errorf("got %+v", ds.Source)
	}
	got, _ = store.Series(ctx, []domain.StationID{"1"}, "2026-12-08", "2026-12-08", []string{domain.SourceArchive})
	if ds := got["2026-12-08"]["1"]; ds.Source != domain.SourceArchive {
		t.Errorf("source filter: %+v", ds.Source)
	}
}
