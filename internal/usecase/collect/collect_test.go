package collect

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

type fakeFeed struct {
	statusErrs  []error // consumed one per FetchStatus call
	snapshots   []map[domain.StationID]domain.Status
	statusCalls int
	parseErr    error
}

func (f *fakeFeed) FetchStatus(context.Context) ([]byte, error) {
	f.statusCalls++
	if len(f.statusErrs) > 0 {
		err := f.statusErrs[0]
		f.statusErrs = f.statusErrs[1:]
		if err != nil {
			return nil, err
		}
	}
	return []byte(`{"status":true}`), nil
}
func (f *fakeFeed) FetchStations(context.Context) ([]byte, error) {
	return []byte(`{"stations":true}`), nil
}
func (f *fakeFeed) ParseStatus([]byte) (domain.Snapshot, error) {
	if f.parseErr != nil {
		return domain.Snapshot{}, f.parseErr
	}
	s := f.snapshots[0]
	if len(f.snapshots) > 1 {
		f.snapshots = f.snapshots[1:]
	}
	return domain.Snapshot{Stations: s}, nil
}
func (f *fakeFeed) ParseStations([]byte) ([]domain.Station, error) {
	return []domain.Station{{ID: "1", Name: "A"}}, nil
}

type fakeArchive struct{ kinds []string }

func (a *fakeArchive) Append(kind string, _ time.Time, _ []byte) error {
	a.kinds = append(a.kinds, kind)
	return nil
}

type fakeStore struct {
	saved    []map[domain.StationID]domain.Status
	runs     []Run
	stations int
	purges   int
	backups  []string
}

func (s *fakeStore) LatestStatuses(context.Context) (map[domain.StationID]domain.Status, error) {
	return nil, nil
}
func (s *fakeStore) SaveObservations(_ context.Context, _ time.Time, ch map[domain.StationID]domain.Status) error {
	s.saved = append(s.saved, ch)
	return nil
}
func (s *fakeStore) UpsertStations(_ context.Context, _ time.Time, st []domain.Station) error {
	s.stations += len(st)
	return nil
}
func (s *fakeStore) RecordRun(_ context.Context, r Run) error { s.runs = append(s.runs, r); return nil }
func (s *fakeStore) Purge(context.Context, time.Time, time.Time) error {
	s.purges++
	return nil
}
func (s *fakeStore) Backup(_ context.Context, dst string) error {
	s.backups = append(s.backups, dst)
	return os.WriteFile(dst, []byte("db"), 0o644)
}

func noSleep(context.Context, time.Duration) error { return nil }

func newCollector(feed *fakeFeed, at time.Time) (*Collector, *fakeArchive, *fakeStore) {
	a, s := &fakeArchive{}, &fakeStore{}
	now := at
	return &Collector{
		Feed: feed, Archive: a, Store: s,
		Now:   func() time.Time { return now },
		Sleep: noSleep,
	}, a, s
}

func st(mech int) domain.Status { return domain.Status{Mech: mech, Installed: true} }

func TestTickStoresOnlyChanges(t *testing.T) {
	feed := &fakeFeed{snapshots: []map[domain.StationID]domain.Status{
		{"1": st(1), "2": st(2)},
		{"1": st(1), "2": st(3)},
	}}
	c, arch, store := newCollector(feed, time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))

	if r := c.Tick(context.Background()); !r.OK || r.Changes != 2 || r.Stations != 2 {
		t.Fatalf("first tick: %+v", r)
	}
	if r := c.Tick(context.Background()); !r.OK || r.Changes != 1 {
		t.Fatalf("second tick: %+v", r)
	}
	if got := store.saved[1]["2"]; got != st(3) {
		t.Errorf("saved change: %+v", got)
	}
	if len(store.runs) != 2 {
		t.Errorf("want 2 runs recorded, got %d", len(store.runs))
	}
	// stations synced once per day, archive gets both kinds
	if store.stations != 1 {
		t.Errorf("stations synced %d times", store.stations)
	}
	if arch.kinds[0] != KindStatus || arch.kinds[1] != KindStations {
		t.Errorf("archive kinds: %v", arch.kinds)
	}
}

func TestTickRetriesThenSucceeds(t *testing.T) {
	feed := &fakeFeed{
		statusErrs: []error{errors.New("boom"), errors.New("boom")},
		snapshots:  []map[domain.StationID]domain.Status{{"1": st(1)}},
	}
	c, _, _ := newCollector(feed, time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	if r := c.Tick(context.Background()); !r.OK {
		t.Fatalf("expected success after retries: %+v", r)
	}
	if feed.statusCalls != 3 {
		t.Errorf("want 3 calls, got %d", feed.statusCalls)
	}
}

func TestTickFailureIsRecorded(t *testing.T) {
	boom := errors.New("down")
	feed := &fakeFeed{statusErrs: []error{boom, boom, boom}}
	c, arch, store := newCollector(feed, time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	r := c.Tick(context.Background())
	if r.OK || r.Err == "" {
		t.Fatalf("expected failure: %+v", r)
	}
	if len(store.runs) != 1 || store.runs[0].OK {
		t.Errorf("failed run must be recorded: %+v", store.runs)
	}
	for _, k := range arch.kinds {
		if k == KindStatus {
			t.Error("nothing to archive on fetch failure")
		}
	}
}

func TestParseErrorStillArchives(t *testing.T) {
	feed := &fakeFeed{parseErr: errors.New("bad json")}
	c, arch, store := newCollector(feed, time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC))
	if r := c.Tick(context.Background()); r.OK {
		t.Fatal("expected failure")
	}
	if len(arch.kinds) == 0 || arch.kinds[0] != KindStatus {
		t.Errorf("raw payload must be archived even if parsing fails: %v", arch.kinds)
	}
	if len(store.saved) != 0 {
		t.Error("nothing should be saved")
	}
}

func TestMaintenanceOncePerDayAfterHour(t *testing.T) {
	dir := t.TempDir()
	feed := &fakeFeed{snapshots: []map[domain.StationID]domain.Status{{"1": st(1)}}}
	now := time.Date(2026, 12, 8, 2, 59, 0, 0, time.UTC)
	c, _, store := newCollector(feed, now)
	c.Now = func() time.Time { return now }
	c.BackupDir = dir
	c.BackupsKeep = 2

	c.Tick(context.Background())
	if store.purges != 0 {
		t.Fatal("no maintenance before 03:00")
	}
	for _, d := range []int{8, 9, 10} {
		now = time.Date(2026, 12, d, 3, 1, 0, 0, time.UTC)
		c.Tick(context.Background())
		c.Tick(context.Background())
	}
	if store.purges != 3 {
		t.Errorf("want 3 purges (one per day), got %d", store.purges)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "velouse-*.db"))
	if len(files) != 2 {
		t.Errorf("want 2 backups kept, got %v", files)
	}
}
