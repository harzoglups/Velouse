// Package sqlite persists Velouse data in a single SQLite database (WAL mode).
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/collect"

	_ "modernc.org/sqlite" // driver "sqlite"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store implements the persistence ports.
type Store struct {
	db *sql.DB
}

// Open opens (and, unless readOnly, migrates) the database at path.
// Only one process should open it read-write: the collector.
func Open(path string, readOnly bool) (*Store, error) {
	dsn := "file:" + path +
		"?_pragma=busy_timeout(10000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		// temporary files (sorts, statement journals) in memory: the runtime
		// image (FROM scratch) has no /tmp, SQLite would fail with IOERR_GETTEMPPATH
		"&_pragma=temp_store(MEMORY)"
	if readOnly {
		dsn += "&_pragma=query_only(1)"
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if !readOnly {
		db.SetMaxOpenConns(1) // single writer, no SQLITE_BUSY between our own connections
	}
	s := &Store{db: db}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	if !readOnly {
		if err := s.migrate(); err != nil {
			db.Close()
			return nil, fmt.Errorf("migrate: %w", err)
		}
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at INTEGER NOT NULL)`); err != nil {
		return err
	}
	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)
	for _, name := range names {
		version := strings.TrimSuffix(strings.TrimPrefix(name, "migrations/"), ".sql")
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM schema_migrations WHERE version = ?`, version).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		body, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(string(body)); err != nil {
			tx.Rollback()
			return fmt.Errorf("%s: %w", version, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, version, time.Now().Unix()); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// LatestStatuses returns the last known status of every station.
func (s *Store) LatestStatuses(ctx context.Context) (map[domain.StationID]domain.Status, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.station_id, o.mech, o.elec, o.docks, o.disabled, o.flags
		FROM observations o
		JOIN (SELECT station_id, max(ts) AS ts FROM observations GROUP BY station_id) l
		  ON l.station_id = o.station_id AND l.ts = o.ts`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[domain.StationID]domain.Status)
	for rows.Next() {
		var id string
		var st domain.Status
		var flags uint8
		if err := rows.Scan(&id, &st.Mech, &st.Elec, &st.Docks, &st.Disabled, &flags); err != nil {
			return nil, err
		}
		out[domain.StationID(id)] = st.WithFlags(flags)
	}
	return out, rows.Err()
}

// SaveObservations stores the changed statuses at time at.
func (s *Store) SaveObservations(ctx context.Context, at time.Time, changes map[domain.StationID]domain.Status) error {
	if len(changes) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO observations
		(station_id, ts, mech, elec, docks, disabled, flags) VALUES (?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	ts := at.Unix()
	for id, st := range changes {
		if _, err := stmt.ExecContext(ctx, string(id), ts, st.Mech, st.Elec, st.Docks, st.Disabled, st.Flags()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpsertStations inserts or refreshes station descriptions.
func (s *Store) UpsertStations(ctx context.Context, at time.Time, stations []domain.Station) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `
		INSERT INTO stations (id, name, address, lat, lon, capacity, bonus, overflow, first_seen, last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET
			name = excluded.name, address = excluded.address, lat = excluded.lat, lon = excluded.lon,
			capacity = excluded.capacity, bonus = excluded.bonus, overflow = excluded.overflow,
			last_seen = excluded.last_seen`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	ts := at.Unix()
	for _, st := range stations {
		if _, err := stmt.ExecContext(ctx, string(st.ID), st.Name, st.Address, st.Lat, st.Lon,
			st.Capacity, st.Bonus, st.Overflow, ts, ts); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RecordRun stores the outcome of one polling attempt.
func (s *Store) RecordRun(ctx context.Context, r collect.Run) error {
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO collector_runs
		(ts, ok, duration_ms, stations, changes, error) VALUES (?, ?, ?, ?, ?, ?)`,
		r.At.Unix(), r.OK, r.Duration.Milliseconds(), r.Stations, r.Changes, r.Err)
	return err
}

// Purge deletes old observations and runs.
func (s *Store) Purge(ctx context.Context, observationsBefore, runsBefore time.Time) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM observations WHERE ts < ?`, observationsBefore.Unix()); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM collector_runs WHERE ts < ?`, runsBefore.Unix())
	return err
}

// Backup writes a consistent, compacted copy of the database to dst.
func (s *Store) Backup(ctx context.Context, dst string) error {
	_, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, dst)
	return err
}

// CollectorStatus summarises collection health.
type CollectorStatus struct {
	LastSuccess  time.Time `json:"last_success"`
	Runs24h      int       `json:"runs_24h"`
	OK24h        int       `json:"ok_24h"`
	Stations     int       `json:"stations"`
	Observations int       `json:"observations"`
	Since        time.Time `json:"since"`
}

// CollectorStatus returns health figures relative to now.
func (s *Store) CollectorStatus(ctx context.Context, now time.Time) (CollectorStatus, error) {
	var st CollectorStatus
	var last, first sql.NullInt64
	day := now.Add(-24 * time.Hour).Unix()
	err := s.db.QueryRowContext(ctx, `
		SELECT
			(SELECT max(ts) FROM collector_runs WHERE ok = 1),
			(SELECT min(ts) FROM collector_runs),
			(SELECT count(*) FROM collector_runs WHERE ts >= ?),
			(SELECT count(*) FROM collector_runs WHERE ts >= ? AND ok = 1),
			(SELECT count(*) FROM stations),
			(SELECT count(*) FROM observations)`, day, day).
		Scan(&last, &first, &st.Runs24h, &st.OK24h, &st.Stations, &st.Observations)
	if err != nil {
		return st, err
	}
	if last.Valid {
		st.LastSuccess = time.Unix(last.Int64, 0)
	}
	if first.Valid {
		st.Since = time.Unix(first.Int64, 0)
	}
	return st, nil
}

// Stations returns every known station.
func (s *Store) Stations(ctx context.Context) ([]domain.Station, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, address, lat, lon, capacity, bonus, overflow FROM stations ORDER BY CAST(id AS INTEGER)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Station
	for rows.Next() {
		var st domain.Station
		var id string
		if err := rows.Scan(&id, &st.Name, &st.Address, &st.Lat, &st.Lon, &st.Capacity, &st.Bonus, &st.Overflow); err != nil {
			return nil, err
		}
		st.ID = domain.StationID(id)
		out = append(out, st)
	}
	return out, rows.Err()
}

// BackupFile writes a consistent copy of the database at src to dst without
// applying migrations (safe to run next to an older collector).
func BackupFile(ctx context.Context, src, dst string) error {
	db, err := sql.Open("sqlite", "file:"+src+"?_pragma=busy_timeout(10000)&_pragma=temp_store(MEMORY)")
	if err != nil {
		return err
	}
	defer db.Close()
	_, err = db.ExecContext(ctx, `VACUUM INTO ?`, dst)
	return err
}
