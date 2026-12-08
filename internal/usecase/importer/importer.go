// Package importer turns an external monthly history into archive day series.
package importer

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/compact"
)

// ErrMonthMissing is returned by a Source when a month does not exist.
var ErrMonthMissing = errors.New("month not available")

// Month is one month of samples of every station.
type Month struct {
	Samples map[domain.StationID][]domain.Sample // sorted by time
	Polls   []time.Time                          // distinct snapshot times, sorted
}

// Source provides monthly history (month start in UTC).
type Source interface {
	Month(ctx context.Context, start time.Time) (Month, error)
}

// Store saves series.
type Store interface {
	SaveSeries(ctx context.Context, series []domain.DaySeries) error
}

// Importer imports months [From, To] (UTC month starts) as archive series.
type Importer struct {
	Source       Source
	Store        Store
	Loc          *time.Location
	Log          *slog.Logger
	MaxMedianGap time.Duration // months sampled more sparsely are skipped (default 20 min)
}

// carry is how much of the previous month is kept to build the first local
// day of the next one (UTC offset + state in force).
const carry = 3 * time.Hour

// Run imports every month from first to last (inclusive) in order.
func (im *Importer) Run(ctx context.Context, first, last time.Time) error {
	if im.MaxMedianGap == 0 {
		im.MaxMedianGap = 20 * time.Minute
	}
	log := im.Log
	if log == nil {
		log = slog.Default()
	}
	var tail Month
	for m := first; !m.After(last); m = m.AddDate(0, 1, 0) {
		if err := ctx.Err(); err != nil {
			return err
		}
		label := m.Format("2006-01")
		data, err := im.Source.Month(ctx, m)
		if errors.Is(err, ErrMonthMissing) {
			log.Warn("month missing", "month", label)
			tail = Month{}
			continue
		}
		if err != nil {
			return err
		}
		end := m.AddDate(0, 1, 0)
		gap := domain.MedianGap(data.Polls)
		merged := merge(tail, data)
		tail = since(data, end.Add(-carry))
		if gap == 0 || gap > im.MaxMedianGap {
			log.Warn("month skipped (sparse sampling)", "month", label, "median_gap", gap, "snapshots", len(data.Polls))
			continue
		}
		n, err := im.month(ctx, merged, m, end, !end.Before(last.AddDate(0, 1, 0)))
		if err != nil {
			return err
		}
		log.Info("month imported", "month", label, "median_gap", gap, "snapshots", len(data.Polls), "series", n)
	}
	return nil
}

// month builds the local days intersecting [start, end). A day overlapping
// the end is left to the next month (built with the carried tail) unless
// this is the last month.
func (im *Importer) month(ctx context.Context, data Month, start, end time.Time, isLast bool) (int, error) {
	total := 0
	for d := start.In(im.Loc).AddDate(0, 0, -1); ; d = d.AddDate(0, 0, 1) {
		day := d.Format("2006-01-02")
		dayStart, err := domain.DayStart(day, im.Loc)
		if err != nil {
			return total, err
		}
		dayEnd := dayStart.AddDate(0, 0, 1)
		if !dayEnd.After(start) {
			continue
		}
		if dayEnd.After(end) && !isLast {
			break
		}
		if !dayStart.Before(end) {
			break
		}
		series, err := compact.Build(day, im.Loc, window(data.Samples, dayStart, dayEnd), data.Polls, domain.SourceArchive)
		if err != nil {
			return total, err
		}
		if err := im.Store.SaveSeries(ctx, series); err != nil {
			return total, err
		}
		total += len(series)
	}
	return total, nil
}

// window keeps, per station, the last sample before from and those in [from, to).
func window(samples map[domain.StationID][]domain.Sample, from, to time.Time) map[domain.StationID][]domain.Sample {
	out := make(map[domain.StationID][]domain.Sample, len(samples))
	for id, ss := range samples {
		var w []domain.Sample
		for i, s := range ss {
			if s.At.Before(from) {
				if i+1 < len(ss) && ss[i+1].At.Before(from) {
					continue
				}
				w = append(w, s)
				continue
			}
			if !s.At.Before(to) {
				break
			}
			w = append(w, s)
		}
		if len(w) > 0 {
			out[id] = w
		}
	}
	return out
}

func merge(a, b Month) Month {
	if len(a.Polls) == 0 {
		return b
	}
	out := Month{Samples: make(map[domain.StationID][]domain.Sample, len(b.Samples)), Polls: append(append([]time.Time{}, a.Polls...), b.Polls...)}
	for id, ss := range b.Samples {
		out.Samples[id] = append(append([]domain.Sample{}, a.Samples[id]...), ss...)
	}
	return out
}

func since(m Month, from time.Time) Month {
	out := Month{Samples: map[domain.StationID][]domain.Sample{}}
	for _, p := range m.Polls {
		if !p.Before(from) {
			out.Polls = append(out.Polls, p)
		}
	}
	for id, ss := range m.Samples {
		for i, s := range ss {
			if !s.At.Before(from) {
				out.Samples[id] = ss[i:]
				break
			}
		}
	}
	return out
}
