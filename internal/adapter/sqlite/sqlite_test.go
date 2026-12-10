package sqlite

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/collect"
)

func open(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, path
}

func TestObservationsAndLatest(t *testing.T) {
	ctx := context.Background()
	s, _ := open(t)
	t0 := time.Unix(1_800_000_000, 0)
	a := domain.Status{Mech: 3, Elec: 1, Docks: 5, Disabled: 2, Installed: true, Renting: true, Connected: true}
	b := a
	b.Mech = 0

	if err := s.SaveObservations(ctx, t0, map[domain.StationID]domain.Status{"1": a, "2": a}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveObservations(ctx, t0.Add(time.Minute), map[domain.StationID]domain.Status{"1": b}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LatestStatuses(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got["1"] != b || got["2"] != a {
		t.Errorf("latest: %+v", got)
	}

	if err := s.Purge(ctx, t0.Add(30*time.Second), t0); err != nil {
		t.Fatal(err)
	}
	got, _ = s.LatestStatuses(ctx)
	if len(got) != 1 || got["1"] != b {
		t.Errorf("after purge: %+v", got)
	}
}

func TestStationsRunsStatusAndBackup(t *testing.T) {
	ctx := context.Background()
	s, path := open(t)
	now := time.Unix(1_800_000_000, 0)

	st := []domain.Station{{ID: "1", Name: "A", Lat: 43.6, Lon: 1.44, Capacity: 20}}
	if err := s.UpsertStations(ctx, now, st); err != nil {
		t.Fatal(err)
	}
	st[0].Name = "A2"
	if err := s.UpsertStations(ctx, now.Add(time.Hour), st); err != nil {
		t.Fatal(err)
	}
	for i, ok := range []bool{true, false, true} {
		r := collect.Run{At: now.Add(time.Duration(i) * time.Minute), OK: ok, Stations: 1}
		if err := s.RecordRun(ctx, r); err != nil {
			t.Fatal(err)
		}
	}
	cs, err := s.CollectorStatus(ctx, now.Add(5*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if cs.Stations != 1 || cs.Runs24h != 3 || cs.OK24h != 2 || !cs.LastSuccess.Equal(now.Add(2*time.Minute)) {
		t.Errorf("status: %+v", cs)
	}

	dst := filepath.Join(t.TempDir(), "backup.db")
	if err := s.Backup(ctx, dst); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dst); err != nil || fi.Size() == 0 {
		t.Fatalf("backup missing: %v", err)
	}

	// reopening is idempotent (migrations not re-applied) and read-only works
	s2, err := Open(path, false)
	if err != nil {
		t.Fatal(err)
	}
	s2.Close()
	ro, err := Open(path, true)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	if err := ro.UpsertStations(ctx, now, st); err == nil {
		t.Error("read-only store accepted a write")
	}
}

func TestBackupFile(t *testing.T) {
	s, path := open(t)
	s.UpsertStations(context.Background(), time.Now(), []domain.Station{{ID: "1", Name: "A"}})
	dst := filepath.Join(t.TempDir(), "b.db")
	if err := BackupFile(context.Background(), path, dst); err != nil {
		t.Fatal(err)
	}
	b, err := Open(dst, true)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if st, _ := b.Stations(context.Background()); len(st) != 1 {
		t.Errorf("backup content: %v", st)
	}
}

// The runtime image has no /tmp: temporary files must stay in memory.
func TestTempStoreInMemory(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "v.db"), false)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var v int
	if err := s.db.QueryRow("PRAGMA temp_store").Scan(&v); err != nil || v != 2 {
		t.Errorf("temp_store = %d (%v), want 2 (MEMORY)", v, err)
	}
}
