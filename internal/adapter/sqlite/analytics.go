package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/harzoglups/velouse/internal/usecase/analytics"
)

// AnalyticsStore keeps the anonymous audience counters in their own database
// (data/analytics.db), written only by `serve`; the main database stays
// single-writer (the collector).
type AnalyticsStore struct {
	db *sql.DB
}

const analyticsSchema = `
CREATE TABLE IF NOT EXISTS counters (
    day    TEXT    NOT NULL, -- YYYY-MM-DD, Europe/Paris
    metric TEXT    NOT NULL,
    key    TEXT    NOT NULL,
    n      INTEGER NOT NULL,
    PRIMARY KEY (day, metric, key)
) WITHOUT ROWID;
-- Current day only: deleted when the day changes.
CREATE TABLE IF NOT EXISTS day_salt (day TEXT PRIMARY KEY, salt BLOB NOT NULL);
CREATE TABLE IF NOT EXISTS day_visitors (day TEXT NOT NULL, hash BLOB NOT NULL, PRIMARY KEY (day, hash)) WITHOUT ROWID;
`

// OpenAnalytics opens (and creates) the analytics database.
func OpenAnalytics(path string) (*AnalyticsStore, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(10000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(analyticsSchema); err != nil {
		db.Close()
		return nil, err
	}
	return &AnalyticsStore{db: db}, nil
}

// Close closes the database.
func (s *AnalyticsStore) Close() error { return s.db.Close() }

// Add adds counts to the counters of day.
func (s *AnalyticsStore) Add(ctx context.Context, day string, counts map[analytics.Key]int64) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT INTO counters (day, metric, key, n) VALUES (?, ?, ?, ?)
		ON CONFLICT (day, metric, key) DO UPDATE SET n = n + excluded.n`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for k, n := range counts {
		if _, err := stmt.ExecContext(ctx, day, k.Metric, k.Key, n); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Salt returns the salt of day (created if needed) and forgets older days.
func (s *AnalyticsStore) Salt(ctx context.Context, day string) ([]byte, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM day_salt WHERE day <> ?`, day); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM day_visitors WHERE day <> ?`, day); err != nil {
		return nil, err
	}
	var salt []byte
	err = tx.QueryRowContext(ctx, `SELECT salt FROM day_salt WHERE day = ?`, day).Scan(&salt)
	if errors.Is(err, sql.ErrNoRows) {
		salt = analytics.NewSalt()
		if _, err := tx.ExecContext(ctx, `INSERT INTO day_salt (day, salt) VALUES (?, ?)`, day, salt); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	return salt, tx.Commit()
}

// AddVisitor stores a fingerprint and reports whether it is new today.
func (s *AnalyticsStore) AddVisitor(ctx context.Context, day string, hash []byte) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO day_visitors (day, hash) VALUES (?, ?)`, day, hash)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// Counters returns every counter between from and to (inclusive).
func (s *AnalyticsStore) Counters(ctx context.Context, from, to string) ([]analytics.Row, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT day, metric, key, n FROM counters WHERE day BETWEEN ? AND ?`, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []analytics.Row
	for rows.Next() {
		var r analytics.Row
		if err := rows.Scan(&r.Day, &r.Metric, &r.Key, &r.N); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
