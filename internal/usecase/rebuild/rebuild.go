// Package rebuild regenerates live day series (and stations) from the raw
// archive, the source of truth. It makes every storage choice reversible.
package rebuild

import (
	"context"
	"log/slog"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/collect"
	"github.com/harzoglups/velouse/internal/usecase/compact"
)

// Archive reads raw records day by day.
type Archive interface {
	Days() ([]string, error) // sorted local days
	Read(day string, fn func(kind string, at time.Time, payload []byte) error) error
}

// Parser decodes raw payloads.
type Parser interface {
	ParseStatus(raw []byte) (domain.Snapshot, error)
	ParseStations(raw []byte) ([]domain.Station, error)
}

// Store receives rebuilt data.
type Store interface {
	SaveSeries(ctx context.Context, series []domain.DaySeries) error
	UpsertStations(ctx context.Context, at time.Time, stations []domain.Station) error
}

// Rebuilder replays the archive.
type Rebuilder struct {
	Archive Archive
	Parser  Parser
	Store   Store
	Loc     *time.Location
	Log     *slog.Logger
}

// Run rebuilds every complete day (before the local day of now).
func (r *Rebuilder) Run(ctx context.Context, now time.Time) (int, error) {
	log := r.Log
	if log == nil {
		log = slog.Default()
	}
	days, err := r.Archive.Days()
	if err != nil {
		return 0, err
	}
	today := now.In(r.Loc).Format("2006-01-02")
	state := map[domain.StationID]domain.Sample{} // last state, carried across days
	var tail []time.Time                          // polls of the end of the previous day
	n := 0
	for _, day := range days {
		if day >= today {
			break
		}
		if err := ctx.Err(); err != nil {
			return n, err
		}
		samples := make(map[domain.StationID][]domain.Sample, len(state))
		for id, s := range state {
			samples[id] = []domain.Sample{s}
		}
		polls := append([]time.Time{}, tail...)
		bad := 0
		err := r.Archive.Read(day, func(kind string, at time.Time, payload []byte) error {
			switch kind {
			case collect.KindStatus:
				snap, err := r.Parser.ParseStatus(payload)
				if err != nil {
					bad++
					return nil
				}
				polls = append(polls, at)
				for id, st := range snap.Stations {
					if prev, ok := state[id]; ok && prev.Status == st {
						continue
					}
					s := domain.Sample{At: at, Status: st}
					state[id] = s
					samples[id] = append(samples[id], s)
				}
			case collect.KindStations:
				stations, err := r.Parser.ParseStations(payload)
				if err != nil {
					bad++
					return nil
				}
				return r.Store.UpsertStations(ctx, at, stations)
			}
			return nil
		})
		if err != nil {
			return n, err
		}
		series, err := compact.Build(day, r.Loc, samples, polls, domain.SourceLive)
		if err != nil {
			return n, err
		}
		if err := r.Store.SaveSeries(ctx, series); err != nil {
			return n, err
		}
		tail = tail[:0]
		start, _ := domain.DayStart(day, r.Loc)
		end := start.AddDate(0, 0, 1)
		for _, p := range polls {
			if !p.Before(end.Add(-compact.MaxGap - time.Minute)) {
				tail = append(tail, p)
			}
		}
		log.Info("day rebuilt", "day", day, "stations", len(series), "snapshots", len(polls), "unreadable", bad)
		n++
	}
	return n, nil
}
