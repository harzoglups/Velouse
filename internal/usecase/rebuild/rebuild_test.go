package rebuild_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/adapter/gbfs"
	"github.com/harzoglups/velouse/internal/adapter/rawarchive"
	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/collect"
	"github.com/harzoglups/velouse/internal/usecase/rebuild"
)

func status(bikes int) []byte {
	return []byte(fmt.Sprintf(`{"data":{"stations":[{"station_id":"1","vehicle_types_available":[{"vehicle_type_id":"mechanical","count":%d},{"vehicle_type_id":"electrical","count":1}],"num_docks_available":4,"is_installed":true,"is_renting":true,"is_returning":true}]}}`, bikes))
}

// Raw archive → rebuild → same series as a live collection would give.
func TestRebuildFromRawArchive(t *testing.T) {
	ctx := context.Background()
	loc, _ := time.LoadLocation("Europe/Paris")
	dir := t.TempDir()
	w := rawarchive.NewWriter(filepath.Join(dir, "raw"), loc)
	start := time.Date(2026, 12, 7, 23, 0, 10, 0, loc)
	for at := start; at.Before(time.Date(2026, 12, 9, 0, 30, 0, 0, loc)); at = at.Add(time.Minute) {
		bikes := 3
		if at.Hour() == 8 && at.Day() == 8 {
			bikes = 0 // empty between 08:00 and 09:00 on Dec 8
		}
		if err := w.Append(collect.KindStatus, at, status(bikes)); err != nil {
			t.Fatal(err)
		}
	}
	w.Append(collect.KindStations, start, []byte(`{"data":{"stations":[{"station_id":"1","name":"00001 - A","lat":43.6,"lon":1.4,"capacity":10}]}}`))
	w.Close()

	store, err := sqlite.Open(filepath.Join(dir, "v.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	r := &rebuild.Rebuilder{Archive: rawarchive.Reader{Dir: filepath.Join(dir, "raw")}, Parser: gbfs.New(gbfs.DefaultBaseURL, "t"), Store: store, Loc: loc}
	n, err := r.Run(ctx, time.Date(2026, 12, 9, 10, 0, 0, 0, loc))
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 { // Dec 7 and Dec 8, not Dec 9 (today)
		t.Fatalf("rebuilt %d days", n)
	}
	got, _ := store.Series(ctx, []domain.StationID{"1"}, "2026-12-08", "2026-12-08", nil)
	ds := got["2026-12-08"]["1"]
	if ds == nil {
		t.Fatal("missing series")
	}
	for _, c := range []struct {
		min  int
		mech uint8
	}{{0, 3}, {7*60 + 59, 3}, {8 * 60, 0}, {8*60 + 59, 0}, {9 * 60, 3}, {23*60 + 59, 3}} {
		m := ds.Minutes[c.min]
		if !m.Known() || m.Mech != c.mech || m.Elec != 1 {
			t.Errorf("minute %d: %+v, want mech %d", c.min, m, c.mech)
		}
	}
	if cs, _ := store.CollectorStatus(ctx, time.Now()); cs.Stations != 1 {
		t.Errorf("stations not restored: %d", cs.Stations)
	}
}
