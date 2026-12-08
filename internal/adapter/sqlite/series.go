package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/harzoglups/velouse/internal/domain"
)

// The codec stores a day column by column (all mech values, then elec, ...):
// columns are smooth, so they compress far better than interleaved records.
const seriesRaw = 5 * domain.MinutesPerDay

var (
	encoder, _ = zstd.NewWriter(nil, zstd.WithEncoderLevel(zstd.SpeedBetterCompression), zstd.WithEncoderConcurrency(1))
	decoder, _ = zstd.NewReader(nil, zstd.WithDecoderConcurrency(0))
)

// EncodeSeries compresses the minutes of a day.
func EncodeSeries(ds *domain.DaySeries) []byte {
	buf := make([]byte, seriesRaw)
	const n = domain.MinutesPerDay
	for i, m := range ds.Minutes {
		buf[i], buf[n+i], buf[2*n+i], buf[3*n+i], buf[4*n+i] = m.Mech, m.Elec, m.Docks, m.Disabled, m.Flags
	}
	return encoder.EncodeAll(buf, make([]byte, 0, 1024))
}

// DecodeSeries fills ds.Minutes from an encoded blob.
func DecodeSeries(blob []byte, ds *domain.DaySeries) error {
	buf, err := decoder.DecodeAll(blob, make([]byte, 0, seriesRaw))
	if err != nil {
		return err
	}
	if len(buf) != seriesRaw {
		return fmt.Errorf("series: bad length %d", len(buf))
	}
	const n = domain.MinutesPerDay
	for i := range ds.Minutes {
		ds.Minutes[i] = domain.Minute{Mech: buf[i], Elec: buf[n+i], Docks: buf[2*n+i], Disabled: buf[3*n+i], Flags: buf[4*n+i]}
	}
	return nil
}

// SaveSeries inserts or replaces day series in one transaction.
func (s *Store) SaveSeries(ctx context.Context, series []domain.DaySeries) error {
	if len(series) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO station_day
		(station_id, day, source, resolution_s, series) VALUES (?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for i := range series {
		ds := &series[i]
		if _, err := stmt.ExecContext(ctx, string(ds.Station), ds.Day, ds.Source, ds.Resolution, EncodeSeries(ds)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Series returns day series of the given stations between from and to
// (inclusive), keeping the live series when both sources exist for a day.
func (s *Store) Series(ctx context.Context, ids []domain.StationID, from, to string, sources []string) (map[string]map[domain.StationID]*domain.DaySeries, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	args := []any{from, to}
	q := `SELECT station_id, day, source, resolution_s, series FROM station_day
		WHERE day BETWEEN ? AND ? AND station_id IN (` + placeholders(len(ids)) + `)`
	for _, id := range ids {
		args = append(args, string(id))
	}
	if len(sources) > 0 {
		q += ` AND source IN (` + placeholders(len(sources)) + `)`
		for _, src := range sources {
			args = append(args, src)
		}
	}
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[domain.StationID]*domain.DaySeries{}
	for rows.Next() {
		ds := &domain.DaySeries{}
		var id string
		var blob []byte
		if err := rows.Scan(&id, &ds.Day, &ds.Source, &ds.Resolution, &blob); err != nil {
			return nil, err
		}
		ds.Station = domain.StationID(id)
		day := out[ds.Day]
		if day == nil {
			day = map[domain.StationID]*domain.DaySeries{}
			out[ds.Day] = day
		}
		if prev := day[ds.Station]; prev != nil && prev.Source == domain.SourceLive {
			continue // live wins over archive
		}
		if err := DecodeSeries(blob, ds); err != nil {
			return nil, fmt.Errorf("%s %s: %w", id, ds.Day, err)
		}
		day[ds.Station] = ds
	}
	return out, rows.Err()
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// SeriesDays returns the days having at least one series of the source.
func (s *Store) SeriesDays(ctx context.Context, source string) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT day FROM station_day WHERE source = ?`, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err != nil {
			return nil, err
		}
		out[d] = true
	}
	return out, rows.Err()
}

// DataRange returns the first and last day having series.
func (s *Store) DataRange(ctx context.Context) (first, last string, err error) {
	var f, l sql.NullString
	err = s.db.QueryRowContext(ctx, `SELECT min(day), max(day) FROM station_day`).Scan(&f, &l)
	return f.String, l.String, err
}

// FirstRun returns the time of the first recorded poll.
func (s *Store) FirstRun(ctx context.Context) (time.Time, bool, error) {
	var ts sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT min(ts) FROM collector_runs`).Scan(&ts); err != nil {
		return time.Time{}, false, err
	}
	if !ts.Valid {
		return time.Time{}, false, nil
	}
	return time.Unix(ts.Int64, 0), true, nil
}

// Polls returns the times of successful polls in [from, to).
func (s *Store) Polls(ctx context.Context, from, to time.Time) ([]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT ts FROM collector_runs WHERE ok = 1 AND ts >= ? AND ts < ? ORDER BY ts`, from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []time.Time
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		out = append(out, time.Unix(ts, 0))
	}
	return out, rows.Err()
}

// Samples returns, per station, the observations in [from, to) preceded by
// the last observation before from (the state in force at from).
func (s *Store) Samples(ctx context.Context, from, to time.Time) (map[domain.StationID][]domain.Sample, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.station_id, o.ts, o.mech, o.elec, o.docks, o.disabled, o.flags FROM observations o
		JOIN (SELECT station_id, max(ts) AS ts FROM observations WHERE ts < ? GROUP BY station_id) p
		  ON p.station_id = o.station_id AND p.ts = o.ts
		UNION ALL
		SELECT station_id, ts, mech, elec, docks, disabled, flags FROM observations WHERE ts >= ? AND ts < ?
		ORDER BY 1, 2`, from.Unix(), from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[domain.StationID][]domain.Sample{}
	for rows.Next() {
		var id string
		var ts int64
		var st domain.Status
		var flags uint8
		if err := rows.Scan(&id, &ts, &st.Mech, &st.Elec, &st.Docks, &st.Disabled, &flags); err != nil {
			return nil, err
		}
		sid := domain.StationID(id)
		out[sid] = append(out[sid], domain.Sample{At: time.Unix(ts, 0), Status: st.WithFlags(flags)})
	}
	return out, rows.Err()
}
