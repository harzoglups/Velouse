// Package compact turns collected observations into per-minute day series.
package compact

import (
	"context"
	"log/slog"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

// MaxGap is how long a state is carried forward without a successful poll.
const MaxGap = 30 * time.Minute

// Store is what compaction needs from persistence.
type Store interface {
	FirstRun(ctx context.Context) (time.Time, bool, error)
	SeriesDays(ctx context.Context, source string) (map[string]bool, error)
	Samples(ctx context.Context, from, to time.Time) (map[domain.StationID][]domain.Sample, error)
	Polls(ctx context.Context, from, to time.Time) ([]time.Time, error)
	SaveSeries(ctx context.Context, series []domain.DaySeries) error
}

// Compactor builds live series for complete days.
type Compactor struct {
	Store Store
	Loc   *time.Location
	Log   *slog.Logger
}

// Pending compacts every complete day (up to yesterday) not compacted yet.
func (c *Compactor) Pending(ctx context.Context, now time.Time) (int, error) {
	first, ok, err := c.Store.FirstRun(ctx)
	if err != nil || !ok {
		return 0, err
	}
	done, err := c.Store.SeriesDays(ctx, domain.SourceLive)
	if err != nil {
		return 0, err
	}
	today := now.In(c.Loc).Format("2006-01-02")
	n := 0
	for d := first.In(c.Loc); d.Format("2006-01-02") < today; d = d.AddDate(0, 0, 1) {
		day := d.Format("2006-01-02")
		if done[day] {
			continue
		}
		stations, err := c.Day(ctx, day)
		if err != nil {
			return n, err
		}
		c.log().Info("day compacted", "day", day, "stations", stations)
		n++
	}
	return n, nil
}

// Day builds and saves the live series of every station for one local day.
func (c *Compactor) Day(ctx context.Context, day string) (int, error) {
	start, err := domain.DayStart(day, c.Loc)
	if err != nil {
		return 0, err
	}
	end := start.AddDate(0, 0, 1) // next local midnight, DST-safe
	samples, err := c.Store.Samples(ctx, start, end)
	if err != nil {
		return 0, err
	}
	polls, err := c.Store.Polls(ctx, start.Add(-MaxGap-time.Minute), end)
	if err != nil {
		return 0, err
	}
	series, err := Build(day, c.Loc, samples, polls, domain.SourceLive)
	if err != nil {
		return 0, err
	}
	return len(series), c.Store.SaveSeries(ctx, series)
}

// Build computes the series of one day for every station having samples.
func Build(day string, loc *time.Location, samples map[domain.StationID][]domain.Sample, polls []time.Time, source string) ([]domain.DaySeries, error) {
	// resolution rounded to the minute: it is informative only
	res := int(domain.MedianGap(polls).Round(time.Minute).Seconds())
	out := make([]domain.DaySeries, 0, len(samples))
	for id, ss := range samples {
		ds, err := domain.BuildDay(id, day, loc, ss, polls, MaxGap)
		if err != nil {
			return nil, err
		}
		if !hasData(&ds) {
			continue
		}
		ds.Source, ds.Resolution = source, res
		out = append(out, ds)
	}
	return out, nil
}

func hasData(ds *domain.DaySeries) bool {
	for _, m := range ds.Minutes {
		if m.Known() {
			return true
		}
	}
	return false
}

func (c *Compactor) log() *slog.Logger {
	if c.Log == nil {
		return slog.Default()
	}
	return c.Log
}
