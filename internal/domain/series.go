package domain

import (
	"sort"
	"time"
)

// MinutesPerDay is the length of a DaySeries. Days are indexed by local wall
// clock (00:00 → 23:59): on the spring DST change the skipped hour stays
// unknown, on the autumn change the repeated hour keeps its last value.
const MinutesPerDay = 1440

// Series sources.
const (
	SourceLive    = "live"    // our own minute collection
	SourceArchive = "archive" // imported history (coarser, no bike type breakdown)
)

// Minute is the state of one station during one minute.
type Minute struct {
	Mech, Elec, Docks, Disabled uint8
	Flags                       uint8
}

// Known reports whether the minute holds data.
func (m Minute) Known() bool { return m.Flags&FlagUnknown == 0 }

// Bikes returns the number of available bikes of any type.
func (m Minute) Bikes() int { return int(m.Mech) + int(m.Elec) }

// Unknown is the zero-information minute.
var Unknown = Minute{Flags: FlagUnknown}

// DaySeries is the minute-by-minute state of one station during one local day.
type DaySeries struct {
	Station    StationID
	Day        string // YYYY-MM-DD, local
	Source     string
	Resolution int // typical seconds between source samples
	Minutes    [MinutesPerDay]Minute
}

// Sample is the state of a station observed at a given time.
type Sample struct {
	At     time.Time
	Status Status
}

// MinuteOf converts a status to its compact per-minute form (values capped at 254).
func MinuteOf(s Status) Minute {
	return Minute{Mech: cap8(s.Mech), Elec: cap8(s.Elec), Docks: cap8(s.Docks), Disabled: cap8(s.Disabled), Flags: s.Flags()}
}

func cap8(v int) uint8 {
	switch {
	case v < 0:
		return 0
	case v > 254:
		return 254
	}
	return uint8(v)
}

// DayStart returns local midnight of day (YYYY-MM-DD) in loc.
func DayStart(day string, loc *time.Location) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", day, loc)
}

// BuildDay computes the series of one station for one local day.
//
//   - samples: the station's state changes (or raw samples), sorted by time,
//     including at least the last one before the day if any.
//   - polls: times of successful polls of the whole feed, sorted. A minute is
//     known only if a successful poll happened within maxGap before it.
//
// The value of a minute is the last sample at or before the end of that
// minute (a state seen at 08:00:30 is the state of minute 08:00).
func BuildDay(station StationID, day string, loc *time.Location, samples []Sample, polls []time.Time, maxGap time.Duration) (DaySeries, error) {
	ds := DaySeries{Station: station, Day: day}
	start, err := DayStart(day, loc)
	if err != nil {
		return ds, err
	}
	y, mo, d := start.Date()
	si, pi := 0, 0
	cur, haveCur := Minute{}, false
	var lastPoll time.Time
	for m := 0; m < MinutesPerDay; m++ {
		// wall-clock minute m; time.Date normalises the DST gap forward,
		// detect it by checking the wall clock we got back.
		t := time.Date(y, mo, d, m/60, m%60, 0, 0, loc)
		if t.Hour() != m/60 || t.Minute() != m%60 {
			ds.Minutes[m] = Unknown
			continue
		}
		end := t.Add(time.Minute)
		for si < len(samples) && samples[si].At.Before(end) {
			cur, haveCur = MinuteOf(samples[si].Status), true
			si++
		}
		for pi < len(polls) && polls[pi].Before(end) {
			lastPoll = polls[pi]
			pi++
		}
		if !haveCur || lastPoll.IsZero() || end.Sub(lastPoll) > maxGap+time.Minute {
			ds.Minutes[m] = Unknown
			continue
		}
		ds.Minutes[m] = cur
	}
	return ds, nil
}

// MedianGap returns the median interval between sorted times (0 if < 2).
func MedianGap(times []time.Time) time.Duration {
	if len(times) < 2 {
		return 0
	}
	gaps := make([]time.Duration, 0, len(times)-1)
	for i := 1; i < len(times); i++ {
		gaps = append(gaps, times[i].Sub(times[i-1]))
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
	return gaps[len(gaps)/2]
}
