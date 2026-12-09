package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/ride"
	"github.com/harzoglups/velouse/internal/usecase/search"
	"github.com/harzoglups/velouse/internal/usecase/stats"
)

// StationReader lists stations and their latest state.
type StationReader interface {
	Stations(ctx context.Context) ([]domain.Station, error)
	LatestStatuses(ctx context.Context) (map[domain.StationID]domain.Status, error)
}

const maxStations = 10

// publicStations lists the stations shown on the site: the feed also holds a
// few technical entries without name nor capacity, which are left out.
func (s *Server) publicStations(ctx context.Context) ([]domain.Station, error) {
	all, err := s.StationsRepo.Stations(ctx)
	if err != nil {
		return nil, err
	}
	out := all[:0:0]
	for _, st := range all {
		if strings.TrimSpace(st.Name) != "" {
			out = append(out, st)
		}
	}
	return out, nil
}

var stationIDRe = regexp.MustCompile(`^[0-9]{1,6}$`)

type badRequest string

func (e badRequest) Error() string { return string(e) }

func parseIDs(v string) ([]domain.StationID, error) {
	if v == "" {
		return nil, badRequest("missing station list")
	}
	parts := strings.Split(v, ",")
	if len(parts) > maxStations {
		return nil, badRequest(fmt.Sprintf("at most %d stations", maxStations))
	}
	seen := map[string]bool{}
	ids := make([]domain.StationID, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if !stationIDRe.MatchString(p) {
			return nil, badRequest("invalid station id: " + p)
		}
		if !seen[p] {
			seen[p] = true
			ids = append(ids, domain.StationID(p))
		}
	}
	return ids, nil
}

// parseClock parses HH:MM (24:00 allowed) into minutes since midnight.
func parseClock(v string) (int, error) {
	t := strings.Split(v, ":")
	if len(t) != 2 {
		return 0, badRequest("invalid time: " + v)
	}
	h, err1 := strconv.Atoi(t[0])
	m, err2 := strconv.Atoi(t[1])
	if err1 != nil || err2 != nil || h < 0 || m < 0 || m > 59 || h*60+m > domain.MinutesPerDay {
		return 0, badRequest("invalid time: " + v)
	}
	return h*60 + m, nil
}

func parseRange(v, def string) (int, int, error) {
	if v == "" {
		v = def
	}
	a, b, ok := strings.Cut(v, "-")
	if !ok {
		return 0, 0, badRequest("invalid range: " + v)
	}
	s, err := parseClock(a)
	if err != nil {
		return 0, 0, err
	}
	e, err := parseClock(b)
	if err != nil {
		return 0, 0, err
	}
	if s >= e {
		return 0, 0, badRequest("empty range: " + v)
	}
	return s, e, nil
}

func parseWeekdays(v string) ([8]bool, error) {
	var out [8]bool
	if v == "" || v == "all" {
		return out, nil
	}
	for _, part := range strings.Split(v, ",") {
		a, b, isRange := strings.Cut(part, "-")
		lo, err1 := strconv.Atoi(a)
		hi := lo
		var err2 error
		if isRange {
			hi, err2 = strconv.Atoi(b)
		}
		if err1 != nil || err2 != nil || lo < 1 || hi > 7 || lo > hi {
			return out, badRequest("invalid days: " + v)
		}
		for d := lo; d <= hi; d++ {
			out[d] = true
		}
	}
	return out, nil
}

func intParam(q url.Values, name string, def, lo, hi int) (int, error) {
	v := q.Get(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < lo || n > hi {
		return 0, badRequest(fmt.Sprintf("invalid %s (expected %d..%d)", name, lo, hi))
	}
	return n, nil
}

// filter parses the common parameters (docs/API.md).
func (s *Server) filter(q url.Values, defaultDays string) (stats.Filter, int, error) {
	var f stats.Filter
	yesterday := s.Now().In(s.Loc).AddDate(0, 0, -1)
	f.To = yesterday.Format("2006-01-02")
	f.From = yesterday.AddDate(-1, 0, 1).Format("2006-01-02")
	for name, dst := range map[string]*string{"from": &f.From, "to": &f.To} {
		if v := q.Get(name); v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return f, 0, badRequest("invalid " + name)
			}
			*dst = v
		}
	}
	if f.From > f.To {
		return f, 0, badRequest("from is after to")
	}
	days := q.Get("days")
	if days == "" {
		days = defaultDays
	}
	var err error
	if f.Weekdays, err = parseWeekdays(days); err != nil {
		return f, 0, err
	}
	if f.Min, err = intParam(q, "min", 1, 1, 50); err != nil {
		return f, 0, err
	}
	switch q.Get("type") {
	case "", "any":
	case "electric":
		f.Type = stats.Electric
	default:
		return f, 0, badRequest("invalid type")
	}
	switch q.Get("source") {
	case "", "all":
	case domain.SourceLive, domain.SourceArchive:
		f.Sources = []string{q.Get("source")}
	default:
		return f, 0, badRequest("invalid source")
	}
	slot, err := intParam(q, "slot", 15, 5, 60)
	if err != nil {
		return f, 0, err
	}
	if slot != 5 && slot != 15 && slot != 30 && slot != 60 {
		return f, 0, badRequest("slot must be 5, 15, 30 or 60")
	}
	return f, slot, nil
}

func parseMode(v string) (stats.Mode, error) {
	switch v {
	case "", "bikes":
		return stats.Bikes, nil
	case "docks":
		return stats.Docks, nil
	}
	return 0, badRequest("invalid mode")
}

type queryEcho struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Days  string `json:"days"`
	Min   int    `json:"min"`
	Type  string `json:"type"`
	Slot  int    `json:"slot"`
	Mode  string `json:"mode,omitempty"`
	Range string `json:"range,omitempty"`
}

func echo(q url.Values, f stats.Filter, slot int, defaultDays string) queryEcho {
	e := queryEcho{From: f.From, To: f.To, Days: q.Get("days"), Min: max(f.Min, 1), Type: "any", Slot: slot, Mode: q.Get("mode")}
	if e.Days == "" {
		e.Days = defaultDays
	}
	if f.Type == stats.Electric {
		e.Type = "electric"
	}
	return e
}

func (s *Server) availability(w http.ResponseWriter, r *http.Request) {
	s.cached(w, r, func(ctx context.Context, q url.Values) (any, error) {
		ids, err := parseIDs(q.Get("stations"))
		if err != nil {
			return nil, err
		}
		mode, err := parseMode(q.Get("mode"))
		if err != nil {
			return nil, err
		}
		f, slot, err := s.filter(q, "1-5")
		if err != nil {
			return nil, err
		}
		start, end, err := parseRange(q.Get("range"), "00:00-24:00")
		if err != nil {
			return nil, err
		}
		meta, slots, err := s.Stats.Availability(ctx, ids, mode, f, stats.Window{Start: start, End: end, Slot: slot})
		if err != nil {
			return nil, err
		}
		e := echo(q, f, slot, "1-5")
		e.Range = stats.Label(start) + "-" + stats.Label(end)
		return map[string]any{"query": e, "stations": ids, "meta": meta, "slots": slots}, nil
	})
}

func (s *Server) trip(w http.ResponseWriter, r *http.Request) {
	s.cached(w, r, func(ctx context.Context, q url.Values) (any, error) {
		dep, err := parseIDs(q.Get("dep"))
		if err != nil {
			return nil, err
		}
		arr, err := parseIDs(q.Get("arr"))
		if err != nil {
			return nil, err
		}
		ride, err := intParam(q, "ride", 20, 0, 120)
		if err != nil {
			return nil, err
		}
		f, slot, err := s.filter(q, "1-5")
		if err != nil {
			return nil, err
		}
		start, end, err := parseRange(q.Get("depart"), "07:00-09:00")
		if err != nil {
			return nil, err
		}
		meta, slots, err := s.Stats.Trip(ctx, dep, arr, ride, f, stats.Window{Start: start, End: end, Slot: slot})
		if err != nil {
			return nil, err
		}
		e := echo(q, f, slot, "1-5")
		e.Range = stats.Label(start) + "-" + stats.Label(end)
		return map[string]any{"query": e, "dep": dep, "arr": arr, "ride": ride, "meta": meta, "slots": slots}, nil
	})
}

func (s *Server) heatmap(w http.ResponseWriter, r *http.Request) {
	s.cached(w, r, func(ctx context.Context, q url.Values) (any, error) {
		ids, err := parseIDs(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		mode, err := parseMode(q.Get("mode"))
		if err != nil {
			return nil, err
		}
		f, _, err := s.filter(q, "all")
		if err != nil {
			return nil, err
		}
		slot, err := intParam(q, "slot", 60, 15, 60)
		if err != nil || (slot != 15 && slot != 30 && slot != 60) {
			return nil, badRequest("slot must be 15, 30 or 60")
		}
		meta, rows, err := s.Stats.Heatmap(ctx, ids[0], mode, f, stats.Window{Start: 0, End: domain.MinutesPerDay, Slot: slot})
		if err != nil {
			return nil, err
		}
		return map[string]any{"query": echo(q, f, slot, "all"), "station": ids[0], "meta": meta, "rows": rows}, nil
	})
}

func (s *Server) monthly(w http.ResponseWriter, r *http.Request) {
	s.cached(w, r, func(ctx context.Context, q url.Values) (any, error) {
		ids, err := parseIDs(r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		mode, err := parseMode(q.Get("mode"))
		if err != nil {
			return nil, err
		}
		if q.Get("from") == "" {
			q.Set("from", "2023-08-01")
		}
		f, _, err := s.filter(q, "1-5")
		if err != nil {
			return nil, err
		}
		start, end, err := parseRange(q.Get("range"), "07:00-09:00")
		if err != nil {
			return nil, err
		}
		meta, months, err := s.Stats.Monthly(ctx, ids[0], mode, f, stats.Window{Start: start, End: end})
		if err != nil {
			return nil, err
		}
		e := echo(q, f, end-start, "1-5")
		e.Range = stats.Label(start) + "-" + stats.Label(end)
		return map[string]any{"query": e, "station": ids[0], "meta": meta, "months": months}, nil
	})
}

type stationDTO struct {
	ID       domain.StationID `json:"id"`
	Name     string           `json:"name"`
	Address  string           `json:"address"`
	Lat      float64          `json:"lat"`
	Lon      float64          `json:"lon"`
	Capacity int              `json:"capacity"`
	Bonus    bool             `json:"bonus"`
	Live     *liveDTO         `json:"live"`
}

type liveDTO struct {
	Mech      int  `json:"mech"`
	Elec      int  `json:"elec"`
	Docks     int  `json:"docks"`
	Disabled  int  `json:"disabled"`
	Renting   bool `json:"renting"`
	Returning bool `json:"returning"`
	Connected bool `json:"connected"`
}

func (s *Server) stations(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := s.publicStations(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	live, err := s.StationsRepo.LatestStatuses(ctx)
	if err != nil {
		s.fail(w, err)
		return
	}
	st, _ := s.Status.CollectorStatus(ctx, s.Now())
	out := make([]stationDTO, 0, len(list))
	for _, x := range list {
		d := stationDTO{ID: x.ID, Name: x.Name, Address: x.Address, Lat: x.Lat, Lon: x.Lon, Capacity: x.Capacity, Bonus: x.Bonus}
		if l, ok := live[x.ID]; ok && l.Installed {
			d.Live = &liveDTO{Mech: l.Mech, Elec: l.Elec, Docks: l.Docks, Disabled: l.Disabled, Renting: l.Renting, Returning: l.Returning, Connected: l.Connected}
		}
		out = append(out, d)
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"updated_at": st.LastSuccess, "stations": out})
}

func (s *Server) places(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	query := strings.TrimSpace(q.Get("q"))
	if len([]rune(query)) > 80 {
		s.fail(w, badRequest("query too long"))
		return
	}
	limit, err := intParam(q, "limit", 8, 1, 20)
	if err != nil {
		s.fail(w, err)
		return
	}
	res := s.Places.Search(query, limit)
	if res == nil {
		res = []search.Result{}
	}
	w.Header().Set("Cache-Control", "public, max-age=86400")
	writeJSON(w, http.StatusOK, map[string]any{"places": res})
}

// RideMatrix provides the current ride matrix (may be nil).
type RideMatrix interface {
	Matrix() *ride.Matrix
}

func (s *Server) ride(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dep, err := parseIDs(q.Get("dep"))
	if err != nil {
		s.fail(w, err)
		return
	}
	arr, err := parseIDs(q.Get("arr"))
	if err != nil {
		s.fail(w, err)
		return
	}
	all, err := s.publicStations(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	byID := make(map[domain.StationID]domain.Station, len(all))
	for _, st := range all {
		byID[st.ID] = st
	}
	pick := func(ids []domain.StationID) []domain.Station {
		var out []domain.Station
		for _, id := range ids {
			if st, ok := byID[id]; ok {
				out = append(out, st)
			}
		}
		return out
	}
	var m *ride.Matrix
	if s.Rides != nil {
		m = s.Rides.Matrix()
	}
	res, ok := ride.Estimate(m, pick(dep), pick(arr))
	if !ok {
		s.fail(w, badRequest("unknown stations"))
		return
	}
	// short: the weekly matrix can replace an estimate at any time
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, res)
}
