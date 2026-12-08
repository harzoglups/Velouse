package stats

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/harzoglups/velouse/internal/domain"
)

type memSeries map[string]map[domain.StationID]*domain.DaySeries

func (m memSeries) Series(_ context.Context, ids []domain.StationID, from, to string, _ []string) (map[string]map[domain.StationID]*domain.DaySeries, error) {
	out := map[string]map[domain.StationID]*domain.DaySeries{}
	for day, st := range m {
		if day < from || day > to {
			continue
		}
		out[day] = map[domain.StationID]*domain.DaySeries{}
		for _, id := range ids {
			if s, ok := st[id]; ok {
				out[day][id] = s
			}
		}
	}
	return out, nil
}

const open = domain.FlagInstalled | domain.FlagRenting | domain.FlagReturning | domain.FlagConnected

// series fills a day with fn(minute) → (mech, elec, docks).
func series(id domain.StationID, day, source string, fn func(m int) (uint8, uint8, uint8)) *domain.DaySeries {
	s := &domain.DaySeries{Station: id, Day: day, Source: source, Resolution: 60}
	for m := range s.Minutes {
		a, b, c := fn(m)
		s.Minutes[m] = domain.Minute{Mech: a, Elec: b, Docks: c, Flags: open}
	}
	return s
}

func val(t *testing.T, r Ratio) float64 {
	t.Helper()
	v, ok := r.Value()
	if !ok {
		t.Fatal("undefined ratio")
	}
	return v
}

func TestAvailabilityGroupAndStations(t *testing.T) {
	// 2026-12-07 is a Monday. Station A empty 08:00-08:15, B empty 08:10-08:30.
	day := "2026-12-07"
	data := memSeries{day: {
		"A": series("A", day, domain.SourceLive, func(m int) (uint8, uint8, uint8) {
			if m >= 480 && m < 495 {
				return 0, 0, 10
			}
			return 2, 0, 5
		}),
		"B": series("B", day, domain.SourceLive, func(m int) (uint8, uint8, uint8) {
			if m >= 490 && m < 510 {
				return 0, 0, 10
			}
			return 1, 1, 5
		}),
	}}
	svc := &Service{Series: data}
	f := Filter{From: day, To: day}
	meta, slots, err := svc.Availability(context.Background(), []domain.StationID{"A", "B"}, Bikes, f, Window{Start: 480, End: 510, Slot: 15})
	if err != nil {
		t.Fatal(err)
	}
	if meta.DaysUsed != 1 || len(slots) != 2 || slots[0].Label != "08:00" {
		t.Fatalf("meta %+v slots %d", meta, len(slots))
	}
	// slot 08:00-08:15: A never ok, B ok 10/15, group ok when B ok = 10/15
	if v := val(t, slots[0].Stations["A"]); v != 0 {
		t.Errorf("A slot0 = %v", v)
	}
	if v := val(t, slots[0].GroupOK); v != 10.0/15 {
		t.Errorf("group slot0 = %v", v)
	}
	// slot 08:15-08:30: A ok always → group 1
	if v := val(t, slots[1].GroupOK); v != 1 {
		t.Errorf("group slot1 = %v", v)
	}
	if slots[0].Coverage != 1 {
		t.Errorf("coverage %v", slots[0].Coverage)
	}

	// min=2 any bikes: B has 2 (1 mech + 1 elec) outside its empty period
	f.Min = 2
	_, slots, _ = svc.Availability(context.Background(), []domain.StationID{"B"}, Bikes, f, Window{Start: 0, End: 60, Slot: 60})
	if v := val(t, slots[0].GroupOK); v != 1 {
		t.Errorf("min=2 any: %v", v)
	}
	// electric only, min 2 → never
	f.Type = Electric
	_, slots, _ = svc.Availability(context.Background(), []domain.StationID{"B"}, Bikes, f, Window{Start: 0, End: 60, Slot: 60})
	if v := val(t, slots[0].GroupOK); v != 0 {
		t.Errorf("min=2 electric: %v", v)
	}
}

func TestWeekdayFilterAndArchiveElectric(t *testing.T) {
	mon, sat := "2026-12-07", "2026-12-12"
	full := func(int) (uint8, uint8, uint8) { return 3, 0, 3 }
	data := memSeries{
		mon: {"A": series("A", mon, domain.SourceLive, full)},
		sat: {"A": series("A", sat, domain.SourceArchive, full)},
	}
	svc := &Service{Series: data}
	f := Filter{From: mon, To: sat}
	f.Weekdays[1] = true // Mondays only
	meta, _, _ := svc.Availability(context.Background(), []domain.StationID{"A"}, Bikes, f, Window{Start: 0, End: 1440, Slot: 60})
	if meta.DaysUsed != 1 {
		t.Errorf("weekday filter: days used %d", meta.DaysUsed)
	}
	// electric on archive day is undefined (no breakdown)
	f = Filter{From: sat, To: sat, Type: Electric}
	_, slots, _ := svc.Availability(context.Background(), []domain.StationID{"A"}, Bikes, f, Window{Start: 0, End: 60, Slot: 60})
	if _, ok := slots[0].GroupOK.Value(); ok {
		t.Error("electric availability must be undefined on archive data")
	}
	b, _ := json.Marshal(slots[0])
	if string(b) == "" || !json.Valid(b) {
		t.Errorf("bad json %s", b)
	}
}

func TestUnknownAndClosedMinutesAreExcluded(t *testing.T) {
	day := "2026-12-07"
	s := series("A", day, domain.SourceLive, func(int) (uint8, uint8, uint8) { return 0, 0, 0 })
	for m := 0; m < 30; m++ {
		s.Minutes[m] = domain.Unknown
	}
	for m := 30; m < 60; m++ {
		s.Minutes[m].Flags = 0 // not installed
	}
	svc := &Service{Series: memSeries{day: {"A": s}}}
	_, slots, _ := svc.Availability(context.Background(), []domain.StationID{"A"}, Bikes, Filter{From: day, To: day}, Window{Start: 0, End: 90, Slot: 30})
	if _, ok := slots[0].GroupOK.Value(); ok {
		t.Error("unknown minutes must not count")
	}
	if _, ok := slots[1].GroupOK.Value(); ok {
		t.Error("uninstalled minutes must not count")
	}
	if v := val(t, slots[2].GroupOK); v != 0 {
		t.Errorf("empty station: %v", v)
	}
}

func TestTrip(t *testing.T) {
	day := "2026-12-07"
	// dep D has bikes except 07:00-07:10; arr R full (no dock) 07:20-07:30.
	data := memSeries{day: {
		"D": series("D", day, domain.SourceLive, func(m int) (uint8, uint8, uint8) {
			if m >= 420 && m < 430 {
				return 0, 0, 5
			}
			return 4, 0, 5
		}),
		"R": series("R", day, domain.SourceLive, func(m int) (uint8, uint8, uint8) {
			if m >= 440 && m < 450 {
				return 9, 0, 0
			}
			return 4, 0, 5
		}),
	}}
	svc := &Service{Series: data}
	_, slots, err := svc.Trip(context.Background(), []domain.StationID{"D"}, []domain.StationID{"R"}, 20,
		Filter{From: day, To: day}, Window{Start: 420, End: 450, Slot: 30})
	if err != nil {
		t.Fatal(err)
	}
	s := slots[0]
	// 30 departures: bikes missing 10; docks missing for departures 07:20-07:29 (arrive 07:40-07:49)? no:
	// departures 07:00-07:29 arrive 07:20-07:49 → R full for arrivals 07:20-07:29 = 10 departures.
	if v := val(t, s.BikeOK); v != 20.0/30 {
		t.Errorf("bike_ok %v", v)
	}
	if v := val(t, s.DockOK); v != 20.0/30 {
		t.Errorf("dock_ok %v", v)
	}
	// both bad for the same departures 07:00-07:09 → trip ok 20/30
	if v := val(t, s.TripOK); v != 20.0/30 {
		t.Errorf("trip_ok %v", v)
	}
}

func TestHeatmapAndMonthly(t *testing.T) {
	days := []string{"2026-11-30", "2026-12-07"} // two Mondays, two months
	data := memSeries{}
	for i, d := range days {
		bikes := uint8(i) // empty in November, 1 bike in December
		data[d] = map[domain.StationID]*domain.DaySeries{"A": series("A", d, domain.SourceLive, func(int) (uint8, uint8, uint8) { return bikes, 0, 5 })}
	}
	svc := &Service{Series: data}
	f := Filter{From: days[0], To: days[1]}
	_, rows, err := svc.Heatmap(context.Background(), "A", Bikes, f, Window{Start: 0, End: 1440, Slot: 60})
	if err != nil {
		t.Fatal(err)
	}
	if v := val(t, rows[0].Values[8]); v != 0.5 {
		t.Errorf("monday 08h = %v", v)
	}
	if _, ok := rows[1].Values[8].Value(); ok {
		t.Error("tuesday should be empty")
	}
	_, months, err := svc.Monthly(context.Background(), "A", Bikes, f, Window{Start: 480, End: 540})
	if err != nil {
		t.Fatal(err)
	}
	if len(months) != 2 || months[0].Month != "2026-11" || val(t, months[0].OK) != 0 || val(t, months[1].OK) != 1 {
		t.Errorf("months %+v", months)
	}
}
