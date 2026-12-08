package importer

import (
	"context"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

type fakeSource map[string]Month

func (f fakeSource) Month(_ context.Context, start time.Time) (Month, error) {
	m, ok := f[start.Format("2006-01")]
	if !ok {
		return Month{}, ErrMonthMissing
	}
	return m, nil
}

type memStore struct{ series map[string]domain.DaySeries }

func (s *memStore) SaveSeries(_ context.Context, ss []domain.DaySeries) error {
	for _, d := range ss {
		s.series[string(d.Station)+" "+d.Day] = d
	}
	return nil
}

// month of snapshots every step, station "1" with bikes = f(t).
func makeMonth(from, to time.Time, step time.Duration, bikes func(time.Time) int) Month {
	m := Month{Samples: map[domain.StationID][]domain.Sample{}}
	for t := from; t.Before(to); t = t.Add(step) {
		m.Polls = append(m.Polls, t)
		m.Samples["1"] = append(m.Samples["1"], domain.Sample{At: t, Status: domain.Status{Mech: bikes(t), Installed: true, Renting: true, Returning: true}})
	}
	return m
}

func TestImportAcrossMonthBoundary(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Paris")
	oct := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	dec := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	src := fakeSource{
		"2026-10": makeMonth(oct, nov, 15*time.Minute, func(time.Time) int { return 1 }),
		"2026-11": makeMonth(nov, dec, 15*time.Minute, func(time.Time) int { return 2 }),
		// 2026-12 missing
	}
	store := &memStore{series: map[string]domain.DaySeries{}}
	im := &Importer{Source: src, Store: store, Loc: loc}
	if err := im.Run(context.Background(), oct, dec); err != nil {
		t.Fatal(err)
	}

	// Nov 1 local starts on Oct 31 23:00 UTC: first hour comes from October's tail.
	ds, ok := store.series["1 2026-11-01"]
	if !ok {
		t.Fatal("2026-11-01 not built")
	}
	if ds.Source != domain.SourceArchive || ds.Resolution != 900 {
		t.Errorf("meta %s %d", ds.Source, ds.Resolution)
	}
	if m := ds.Minutes[0]; !m.Known() || m.Mech != 1 {
		t.Errorf("00:00 local should come from October tail: %+v", m)
	}
	if m := ds.Minutes[2*60]; !m.Known() || m.Mech != 2 {
		t.Errorf("02:00 local should be November data: %+v", m)
	}
	// October fully built, including Oct 1 local (starts Sep 30 22:00 UTC, no tail: first hours unknown).
	if _, ok := store.series["1 2026-10-15"]; !ok {
		t.Error("2026-10-15 missing")
	}
	if ds := store.series["1 2026-10-01"]; ds.Minutes[0].Known() || !ds.Minutes[3*60].Known() {
		t.Error("Oct 1: first local hours unknown, then known")
	}
	// Dec 1 local overlaps the missing December: it is left unbuilt (1–2 h of
	// data lost at each hole of the archive, accepted for simplicity).
	if _, ok := store.series["1 2026-12-01"]; ok {
		t.Error("Dec 1 should not be built when December is missing")
	}
	// Importing November as the last month builds its final local day partially.
	store2 := &memStore{series: map[string]domain.DaySeries{}}
	if err := (&Importer{Source: src, Store: store2, Loc: loc}).Run(context.Background(), nov, nov); err != nil {
		t.Fatal(err)
	}
	if ds, ok := store2.series["1 2026-12-01"]; !ok || !ds.Minutes[0].Known() || ds.Minutes[12*60].Known() {
		t.Error("Dec 1 should be built from November's end when November is the last month")
	}
}

func TestSparseMonthSkipped(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Paris")
	oct := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	src := fakeSource{"2026-10": makeMonth(oct, oct.AddDate(0, 1, 0), time.Hour, func(time.Time) int { return 1 })}
	store := &memStore{series: map[string]domain.DaySeries{}}
	if err := (&Importer{Source: src, Store: store, Loc: loc}).Run(context.Background(), oct, oct); err != nil {
		t.Fatal(err)
	}
	if len(store.series) != 0 {
		t.Errorf("sparse month should be skipped, got %d series", len(store.series))
	}
}
