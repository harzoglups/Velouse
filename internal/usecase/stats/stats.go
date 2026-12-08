// Package stats computes availability statistics from per-minute series.
// Definitions are documented in docs/DATA.md §3.
package stats

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

// SeriesReader loads per-minute series. For each day it returns at most one
// series per station (live preferred over archive).
type SeriesReader interface {
	Series(ctx context.Context, stations []domain.StationID, from, to string, sources []string) (map[string]map[domain.StationID]*domain.DaySeries, error)
}

// Mode selects what a station must offer.
type Mode int

const (
	Bikes Mode = iota // a bike to take
	Docks             // a free dock to return
)

// BikeType filters bikes in Bikes mode.
type BikeType int

const (
	AnyBike BikeType = iota
	Electric
)

// Filter selects days and the threshold.
type Filter struct {
	From, To string  // YYYY-MM-DD, inclusive
	Weekdays [8]bool // ISO weekdays 1..7; all false = every day
	Min      int     // minimal count (default 1)
	Type     BikeType
	Sources  []string // nil = all
}

func (f Filter) min() int {
	if f.Min < 1 {
		return 1
	}
	return f.Min
}

func (f Filter) dayAllowed(day string) bool {
	any := false
	for _, b := range f.Weekdays {
		any = any || b
	}
	if !any {
		return true
	}
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return false
	}
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return f.Weekdays[wd]
}

// Ratio is a share in [0,1], or null when nothing was observed.
type Ratio struct{ ok, valid int }

func (r *Ratio) add(ok bool) {
	r.valid++
	if ok {
		r.ok++
	}
}

// Value returns the ratio and whether it is defined.
func (r Ratio) Value() (float64, bool) {
	if r.valid == 0 {
		return 0, false
	}
	return float64(r.ok) / float64(r.valid), true
}

// MarshalJSON renders the ratio rounded to 4 decimals, or null.
func (r Ratio) MarshalJSON() ([]byte, error) {
	v, ok := r.Value()
	if !ok {
		return []byte("null"), nil
	}
	return []byte(fmt.Sprintf("%.4f", v)), nil
}

// state returns (valid, ok) for one minute.
func state(m domain.Minute, source string, mode Mode, f Filter) (bool, bool) {
	if !m.Known() || m.Flags&domain.FlagInstalled == 0 {
		return false, false
	}
	if mode == Docks {
		return true, m.Flags&domain.FlagReturning != 0 && int(m.Docks) >= f.min()
	}
	n := m.Bikes()
	if f.Type == Electric {
		if source == domain.SourceArchive {
			return false, false // no bike type breakdown in the archive
		}
		n = int(m.Elec)
	}
	return true, m.Flags&domain.FlagRenting != 0 && n >= f.min()
}

// groupState: valid if at least one station is valid; ok if any valid station is ok.
func groupState(day map[domain.StationID]*domain.DaySeries, ids []domain.StationID, minute int, mode Mode, f Filter, per map[domain.StationID]*Ratio) (bool, bool) {
	valid, ok := false, false
	for _, id := range ids {
		s := day[id]
		if s == nil {
			continue
		}
		v, o := state(s.Minutes[minute], s.Source, mode, f)
		if !v {
			continue
		}
		valid = true
		ok = ok || o
		if per != nil {
			per[id].add(o)
		}
	}
	return valid, ok
}

// Service runs statistics queries.
type Service struct {
	Series SeriesReader
}

func (s *Service) load(ctx context.Context, ids []domain.StationID, f Filter) (map[string]map[domain.StationID]*domain.DaySeries, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("no station")
	}
	return s.Series.Series(ctx, ids, f.From, f.To, f.Sources)
}

// Window is a range of minutes of the day [Start, End) cut into slots.
type Window struct {
	Start, End int // minutes since midnight
	Slot       int // slot size in minutes
}

func (w Window) valid() error {
	if w.Slot <= 0 || w.Start < 0 || w.End > domain.MinutesPerDay || w.Start >= w.End {
		return fmt.Errorf("invalid time window")
	}
	return nil
}

func (w Window) slots() int { return (w.End - w.Start + w.Slot - 1) / w.Slot }

// SlotResult is the availability of a group of stations in one slot.
type SlotResult struct {
	Start    int                        `json:"-"`
	Label    string                     `json:"start"`
	GroupOK  Ratio                      `json:"group_ok"`
	Stations map[domain.StationID]Ratio `json:"stations"`
	Coverage float64                    `json:"coverage"`
}

// Meta describes the data used by a result.
type Meta struct {
	DaysUsed    int   `json:"days_used"`
	Resolutions []int `json:"resolution_s"`
}

func (m *Meta) see(s *domain.DaySeries, seen map[int]bool) {
	if !seen[s.Resolution] {
		seen[s.Resolution] = true
		m.Resolutions = append(m.Resolutions, s.Resolution)
		sort.Ints(m.Resolutions)
	}
}

// Label formats a minute of the day as HH:MM.
func Label(min int) string { return fmt.Sprintf("%02d:%02d", min/60, min%60) }

// Availability returns, for each slot of w, how often the group offers what mode asks.
func (s *Service) Availability(ctx context.Context, ids []domain.StationID, mode Mode, f Filter, w Window) (Meta, []SlotResult, error) {
	var meta Meta
	if err := w.valid(); err != nil {
		return meta, nil, err
	}
	data, err := s.load(ctx, ids, f)
	if err != nil {
		return meta, nil, err
	}
	out := make([]SlotResult, w.slots())
	per := make([]map[domain.StationID]*Ratio, len(out))
	for i := range out {
		out[i].Start = w.Start + i*w.Slot
		out[i].Label = Label(out[i].Start)
		per[i] = make(map[domain.StationID]*Ratio, len(ids))
		for _, id := range ids {
			per[i][id] = &Ratio{}
		}
	}
	seen := map[int]bool{}
	days := 0
	for day, series := range data {
		if !f.dayAllowed(day) {
			continue
		}
		used := false
		for m := w.Start; m < w.End; m++ {
			i := (m - w.Start) / w.Slot
			if v, o := groupState(series, ids, m, mode, f, per[i]); v {
				out[i].GroupOK.add(o)
				used = true
			}
		}
		if used {
			days++
			for _, sr := range series {
				meta.see(sr, seen)
			}
		}
	}
	meta.DaysUsed = days
	for i := range out {
		out[i].Stations = make(map[domain.StationID]Ratio, len(ids))
		for id, r := range per[i] {
			out[i].Stations[id] = *r
		}
		out[i].Coverage = coverage(out[i].GroupOK.valid, days, slotLen(w, i))
	}
	return meta, out, nil
}

func slotLen(w Window, i int) int {
	start := w.Start + i*w.Slot
	return min(w.Slot, w.End-start)
}

func coverage(valid, days, minutes int) float64 {
	if days == 0 || minutes == 0 {
		return 0
	}
	return round4(float64(valid) / float64(days*minutes))
}

func round4(v float64) float64 { return float64(int(v*10000+0.5)) / 10000 }

// TripSlot is the outcome of departures within one slot.
type TripSlot struct {
	Start       int                        `json:"-"`
	Label       string                     `json:"start"`
	BikeOK      Ratio                      `json:"bike_ok"`
	DockOK      Ratio                      `json:"dock_ok"`
	TripOK      Ratio                      `json:"trip_ok"`
	DepStations map[domain.StationID]Ratio `json:"dep_stations"`
	ArrStations map[domain.StationID]Ratio `json:"arr_stations"`
	Coverage    float64                    `json:"coverage"`
}

// Trip evaluates departures in w from dep (needs f.Min bikes) arriving ride
// minutes later at arr (needs one free dock).
func (s *Service) Trip(ctx context.Context, dep, arr []domain.StationID, ride int, f Filter, w Window) (Meta, []TripSlot, error) {
	var meta Meta
	if err := w.valid(); err != nil {
		return meta, nil, err
	}
	if ride < 0 || ride > 180 {
		return meta, nil, fmt.Errorf("invalid ride duration")
	}
	all := append(append([]domain.StationID{}, dep...), arr...)
	data, err := s.load(ctx, all, f)
	if err != nil {
		return meta, nil, err
	}
	docks := f
	docks.Min = 1
	out := make([]TripSlot, w.slots())
	perDep := make([]map[domain.StationID]*Ratio, len(out))
	perArr := make([]map[domain.StationID]*Ratio, len(out))
	for i := range out {
		out[i].Start = w.Start + i*w.Slot
		out[i].Label = Label(out[i].Start)
		perDep[i], perArr[i] = ratios(dep), ratios(arr)
	}
	seen := map[int]bool{}
	days := 0
	for day, series := range data {
		if !f.dayAllowed(day) {
			continue
		}
		used := false
		for m := w.Start; m < w.End; m++ {
			i := (m - w.Start) / w.Slot
			bv, bo := groupState(series, dep, m, Bikes, f, perDep[i])
			if bv {
				out[i].BikeOK.add(bo)
				used = true
			}
			a := m + ride
			if a >= domain.MinutesPerDay {
				continue
			}
			dv, do := groupState(series, arr, a, Docks, docks, perArr[i])
			if dv {
				out[i].DockOK.add(do)
			}
			if bv && dv {
				out[i].TripOK.add(bo && do)
			}
		}
		if used {
			days++
			for _, sr := range series {
				meta.see(sr, seen)
			}
		}
	}
	meta.DaysUsed = days
	for i := range out {
		out[i].DepStations, out[i].ArrStations = flatten(perDep[i]), flatten(perArr[i])
		out[i].Coverage = coverage(out[i].TripOK.valid, days, slotLen(w, i))
	}
	return meta, out, nil
}

func ratios(ids []domain.StationID) map[domain.StationID]*Ratio {
	m := make(map[domain.StationID]*Ratio, len(ids))
	for _, id := range ids {
		m[id] = &Ratio{}
	}
	return m
}

func flatten(m map[domain.StationID]*Ratio) map[domain.StationID]Ratio {
	out := make(map[domain.StationID]Ratio, len(m))
	for id, r := range m {
		out[id] = *r
	}
	return out
}

// HeatmapRow is one weekday of a heatmap.
type HeatmapRow struct {
	Weekday int     `json:"weekday"`
	Values  []Ratio `json:"values"`
}

// Heatmap returns availability per ISO weekday × slot for one station (Weekdays filter ignored).
func (s *Service) Heatmap(ctx context.Context, id domain.StationID, mode Mode, f Filter, w Window) (Meta, []HeatmapRow, error) {
	var meta Meta
	if err := w.valid(); err != nil {
		return meta, nil, err
	}
	f.Weekdays = [8]bool{}
	data, err := s.load(ctx, []domain.StationID{id}, f)
	if err != nil {
		return meta, nil, err
	}
	rows := make([]HeatmapRow, 7)
	for i := range rows {
		rows[i] = HeatmapRow{Weekday: i + 1, Values: make([]Ratio, w.slots())}
	}
	seen := map[int]bool{}
	for day, series := range data {
		sr := series[id]
		if sr == nil {
			continue
		}
		t, err := time.Parse("2006-01-02", day)
		if err != nil {
			continue
		}
		wd := (int(t.Weekday()) + 6) % 7 // Monday = 0
		used := false
		for m := w.Start; m < w.End; m++ {
			if v, o := state(sr.Minutes[m], sr.Source, mode, f); v {
				rows[wd].Values[(m-w.Start)/w.Slot].add(o)
				used = true
			}
		}
		if used {
			meta.DaysUsed++
			meta.see(sr, seen)
		}
	}
	return meta, rows, nil
}

// MonthResult is the availability of one month.
type MonthResult struct {
	Month    string  `json:"month"`
	OK       Ratio   `json:"ok"`
	Coverage float64 `json:"coverage"`
	days     int
}

// Monthly returns availability per month within the time window [w.Start, w.End).
func (s *Service) Monthly(ctx context.Context, id domain.StationID, mode Mode, f Filter, w Window) (Meta, []MonthResult, error) {
	var meta Meta
	w.Slot = w.End - w.Start
	if err := w.valid(); err != nil {
		return meta, nil, err
	}
	data, err := s.load(ctx, []domain.StationID{id}, f)
	if err != nil {
		return meta, nil, err
	}
	byMonth := map[string]*MonthResult{}
	seen := map[int]bool{}
	for day, series := range data {
		sr := series[id]
		if sr == nil || !f.dayAllowed(day) {
			continue
		}
		mr := byMonth[day[:7]]
		if mr == nil {
			mr = &MonthResult{Month: day[:7]}
			byMonth[day[:7]] = mr
		}
		used := false
		for m := w.Start; m < w.End; m++ {
			if v, o := state(sr.Minutes[m], sr.Source, mode, f); v {
				mr.OK.add(o)
				used = true
			}
		}
		if used {
			mr.days++
			meta.DaysUsed++
			meta.see(sr, seen)
		}
	}
	out := make([]MonthResult, 0, len(byMonth))
	for _, mr := range byMonth {
		mr.Coverage = coverage(mr.OK.valid, mr.days, w.End-w.Start)
		out = append(out, *mr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Month < out[j].Month })
	return meta, out, nil
}
