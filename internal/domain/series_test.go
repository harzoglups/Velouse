package domain

import (
	"testing"
	"time"
)

var paris, _ = time.LoadLocation("Europe/Paris")

func at(day string, hh, mm, ss int) time.Time {
	d, _ := DayStart(day, paris)
	return time.Date(d.Year(), d.Month(), d.Day(), hh, mm, ss, 0, paris)
}

func everyMinute(from, to time.Time) []time.Time {
	var out []time.Time
	for t := from; t.Before(to); t = t.Add(time.Minute) {
		out = append(out, t)
	}
	return out
}

func TestBuildDayForwardFillAndGaps(t *testing.T) {
	day := "2026-12-08"
	samples := []Sample{
		{At: at("2026-12-07", 23, 50, 10), Status: Status{Mech: 5, Installed: true}}, // state carried from yesterday
		{At: at(day, 8, 0, 30), Status: Status{Mech: 0, Installed: true}},
	}
	polls := append(everyMinute(at("2026-12-07", 23, 50, 10), at(day, 9, 0, 10)),
		everyMinute(at(day, 10, 0, 10), at(day, 12, 0, 0))...) // outage 09:00 → 10:00

	ds, err := BuildDay("1", day, paris, samples, polls, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	check := func(hh, mm int, wantKnown bool, wantMech uint8) {
		t.Helper()
		m := ds.Minutes[hh*60+mm]
		if m.Known() != wantKnown || (wantKnown && m.Mech != wantMech) {
			t.Errorf("%02d:%02d: known=%v mech=%d, want known=%v mech=%d", hh, mm, m.Known(), m.Mech, wantKnown, wantMech)
		}
	}
	check(0, 0, true, 5)   // carried over midnight
	check(7, 59, true, 5)  // before the change
	check(8, 0, true, 0)   // change at 08:00:30 belongs to minute 08:00
	check(9, 29, true, 0)  // within 30 min of the last poll (08:59:10)
	check(9, 31, false, 0) // gap too long
	check(10, 0, true, 0)  // polls resumed
	check(13, 0, false, 0) // no poll after 12:00 (+30 min)
}

func TestBuildDayNoSampleIsUnknown(t *testing.T) {
	day := "2026-12-08"
	polls := everyMinute(at(day, 0, 0, 0), at(day, 23, 59, 0))
	ds, _ := BuildDay("1", day, paris, nil, polls, 30*time.Minute)
	for i, m := range ds.Minutes {
		if m.Known() {
			t.Fatalf("minute %d should be unknown", i)
		}
	}
}

func TestBuildDayDST(t *testing.T) {
	// 2026-03-29: 02:00 → 03:00 in Paris.
	day := "2026-03-29"
	samples := []Sample{{At: at("2026-03-28", 23, 0, 0), Status: Status{Docks: 3, Installed: true}}}
	polls := everyMinute(at("2026-03-28", 23, 0, 0), at("2026-03-30", 0, 0, 0))
	ds, _ := BuildDay("1", day, paris, samples, polls, 30*time.Minute)
	if ds.Minutes[2*60+30].Known() {
		t.Error("02:30 does not exist on spring DST day and must be unknown")
	}
	if !ds.Minutes[1*60+59].Known() || !ds.Minutes[3*60].Known() {
		t.Error("minutes around the gap must be known")
	}
}

func TestMinuteOfCaps(t *testing.T) {
	m := MinuteOf(Status{Mech: 300, Elec: -1, Docks: 7, Renting: true})
	if m.Mech != 254 || m.Elec != 0 || m.Docks != 7 || m.Flags != FlagRenting || !m.Known() {
		t.Errorf("got %+v", m)
	}
}

func TestMedianGap(t *testing.T) {
	base := time.Unix(0, 0)
	ts := []time.Time{base, base.Add(time.Minute), base.Add(2 * time.Minute), base.Add(10 * time.Minute)}
	if g := MedianGap(ts); g != time.Minute {
		t.Errorf("got %v", g)
	}
}
