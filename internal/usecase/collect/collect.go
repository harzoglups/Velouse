// Package collect polls the bike-sharing feed, archives every raw response
// and persists station state changes.
package collect

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

// Feed is the live data source (GBFS).
type Feed interface {
	FetchStatus(ctx context.Context) ([]byte, error)
	FetchStations(ctx context.Context) ([]byte, error)
	ParseStatus(raw []byte) (domain.Snapshot, error)
	ParseStations(raw []byte) ([]domain.Station, error)
}

// Archive stores raw feed payloads. It is the source of truth.
type Archive interface {
	Append(kind string, at time.Time, payload []byte) error
}

// Store persists stations, state changes and collector runs.
type Store interface {
	LatestStatuses(ctx context.Context) (map[domain.StationID]domain.Status, error)
	SaveObservations(ctx context.Context, at time.Time, changes map[domain.StationID]domain.Status) error
	UpsertStations(ctx context.Context, at time.Time, stations []domain.Station) error
	RecordRun(ctx context.Context, r Run) error
	Purge(ctx context.Context, observationsBefore, runsBefore time.Time) error
	Backup(ctx context.Context, dst string) error
}

// Compactor turns complete days of observations into day series.
type Compactor interface {
	Pending(ctx context.Context, now time.Time) (int, error)
}

// Run is the outcome of one polling attempt.
type Run struct {
	At       time.Time
	OK       bool
	Duration time.Duration
	Stations int
	Changes  int
	Err      string
}

// Archive kinds.
const (
	KindStatus   = "station_status"
	KindStations = "station_information"
)

// Collector runs the polling loop. Zero values of the tuning fields get
// sensible defaults in Run.
type Collector struct {
	Feed    Feed
	Archive Archive
	Store   Store
	Compact Compactor // optional, run nightly before purging observations
	Log     *slog.Logger
	Loc     *time.Location // local time zone for day boundaries (Europe/Paris)

	Interval         time.Duration // polling period (default 60 s)
	Retries          []time.Duration
	MaintenanceHour  int           // local hour after which nightly maintenance runs (default 4: clear of the host backup, which stops Docker at 3:00)
	ObservationsKeep time.Duration // default 30 days
	RunsKeep         time.Duration // default 90 days
	BackupDir        string        // nightly backups; empty disables them
	BackupsKeep      int           // default 7
	Now              func() time.Time
	Sleep            func(ctx context.Context, d time.Duration) error

	last          map[domain.StationID]domain.Status
	stationsDay   string
	maintainedDay string
}

func (c *Collector) defaults() {
	if c.Interval == 0 {
		c.Interval = time.Minute
	}
	if c.Retries == nil {
		c.Retries = []time.Duration{2 * time.Second, 5 * time.Second}
	}
	if c.MaintenanceHour == 0 {
		c.MaintenanceHour = 4
	}
	if c.ObservationsKeep == 0 {
		c.ObservationsKeep = 30 * 24 * time.Hour
	}
	if c.RunsKeep == 0 {
		c.RunsKeep = 90 * 24 * time.Hour
	}
	if c.BackupsKeep == 0 {
		c.BackupsKeep = 7
	}
	if c.Loc == nil {
		c.Loc = time.UTC
	}
	if c.Log == nil {
		c.Log = slog.Default()
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	if c.Sleep == nil {
		c.Sleep = sleepCtx
	}
}

// Run polls until ctx is cancelled. Errors never stop the loop.
func (c *Collector) Run(ctx context.Context) error {
	c.defaults()
	last, err := c.Store.LatestStatuses(ctx)
	if err != nil {
		return fmt.Errorf("load last statuses: %w", err)
	}
	c.last = last
	c.Log.Info("collector started", "interval", c.Interval, "known_stations", len(last))

	for {
		c.Tick(ctx)
		now := c.Now()
		next := now.Truncate(c.Interval).Add(c.Interval)
		if err := c.Sleep(ctx, next.Sub(now)); err != nil {
			c.Log.Info("collector stopped")
			return nil
		}
	}
}

// Tick performs one polling cycle and returns its outcome.
func (c *Collector) Tick(ctx context.Context) Run {
	c.defaults()
	start := c.Now()
	run := c.collectStatus(ctx, start)
	run.Duration = c.Now().Sub(start)
	if err := c.Store.RecordRun(ctx, run); err != nil {
		c.Log.Error("record run", "err", err)
	}
	if !run.OK {
		c.Log.Warn("collection failed", "err", run.Err)
	}

	day := start.In(c.Loc).Format("2006-01-02")
	if c.stationsDay != day {
		if err := c.syncStations(ctx, start); err != nil {
			c.Log.Error("sync stations", "err", err)
		} else {
			c.stationsDay = day
		}
	}
	if c.maintainedDay != day && start.In(c.Loc).Hour() >= c.MaintenanceHour {
		c.maintenance(ctx, start)
		c.maintainedDay = day
	}
	return run
}

func (c *Collector) collectStatus(ctx context.Context, at time.Time) Run {
	run := Run{At: at}
	raw, err := c.fetch(ctx, c.Feed.FetchStatus)
	if err != nil {
		run.Err = err.Error()
		return run
	}
	// Archive first: whatever happens next, the raw data is kept.
	if err := c.Archive.Append(KindStatus, at, raw); err != nil {
		c.Log.Error("archive status", "err", err)
	}
	snap, err := c.Feed.ParseStatus(raw)
	if err != nil {
		run.Err = "parse: " + err.Error()
		return run
	}
	changes := domain.Changes(c.last, snap.Stations)
	if err := c.Store.SaveObservations(ctx, at, changes); err != nil {
		run.Err = "save: " + err.Error()
		return run
	}
	if c.last == nil {
		c.last = make(map[domain.StationID]domain.Status, len(snap.Stations))
	}
	for id, s := range changes {
		c.last[id] = s
	}
	run.OK = true
	run.Stations = len(snap.Stations)
	run.Changes = len(changes)
	return run
}

func (c *Collector) syncStations(ctx context.Context, at time.Time) error {
	raw, err := c.fetch(ctx, c.Feed.FetchStations)
	if err != nil {
		return err
	}
	if err := c.Archive.Append(KindStations, at, raw); err != nil {
		c.Log.Error("archive stations", "err", err)
	}
	stations, err := c.Feed.ParseStations(raw)
	if err != nil {
		return fmt.Errorf("parse: %w", err)
	}
	if err := c.Store.UpsertStations(ctx, at, stations); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	c.Log.Info("stations synced", "count", len(stations))
	return nil
}

func (c *Collector) maintenance(ctx context.Context, at time.Time) {
	compacted := true
	if c.Compact != nil {
		if _, err := c.Compact.Pending(ctx, at); err != nil {
			c.Log.Error("compact", "err", err)
			compacted = false
		}
	}
	// Never purge observations that could not be compacted.
	if compacted {
		if err := c.Store.Purge(ctx, at.Add(-c.ObservationsKeep), at.Add(-c.RunsKeep)); err != nil {
			c.Log.Error("purge", "err", err)
		}
	}
	if c.BackupDir == "" {
		return
	}
	if err := os.MkdirAll(c.BackupDir, 0o755); err != nil {
		c.Log.Error("backup dir", "err", err)
		return
	}
	dst := filepath.Join(c.BackupDir, "velouse-"+at.In(c.Loc).Format("20060102")+".db")
	if _, err := os.Stat(dst); err == nil {
		return // already done today
	}
	if err := c.Store.Backup(ctx, dst); err != nil {
		c.Log.Error("backup", "err", err)
		return
	}
	c.Log.Info("backup done", "file", dst)
	pruneBackups(c.BackupDir, c.BackupsKeep, c.Log)
}

func (c *Collector) fetch(ctx context.Context, get func(context.Context) ([]byte, error)) ([]byte, error) {
	raw, err := get(ctx)
	for _, wait := range c.Retries {
		if err == nil || ctx.Err() != nil {
			break
		}
		if c.Sleep(ctx, wait) != nil {
			break
		}
		raw, err = get(ctx)
	}
	return raw, err
}

func pruneBackups(dir string, keep int, log *slog.Logger) {
	files, err := filepath.Glob(filepath.Join(dir, "velouse-*.db"))
	if err != nil || len(files) <= keep {
		return
	}
	sort.Strings(files) // names embed the date: lexical order is chronological
	for _, f := range files[:len(files)-keep] {
		if err := os.Remove(f); err != nil {
			log.Error("remove old backup", "file", f, "err", err)
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
