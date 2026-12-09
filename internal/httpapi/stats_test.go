package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/adapter/sqlite"
	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/search"
	"github.com/harzoglups/velouse/internal/usecase/stats"
)

type oneDay struct{ ds *domain.DaySeries }

func (o oneDay) Series(_ context.Context, ids []domain.StationID, from, to string, _ []string) (map[string]map[domain.StationID]*domain.DaySeries, error) {
	if o.ds.Day < from || o.ds.Day > to {
		return nil, nil
	}
	return map[string]map[domain.StationID]*domain.DaySeries{o.ds.Day: {o.ds.Station: o.ds}}, nil
}

type stationsRepo struct{}

func (stationsRepo) Stations(context.Context) ([]domain.Station, error) {
	return []domain.Station{{ID: "158", Name: "URSS - MARAN", Lat: 43.58, Lon: 1.449, Capacity: 20}, {ID: "9004", Lat: 43.6, Lon: 1.44}}, nil
}
func (stationsRepo) LatestStatuses(context.Context) (map[domain.StationID]domain.Status, error) {
	return map[domain.StationID]domain.Status{"158": {Mech: 2, Elec: 1, Docks: 17, Installed: true, Renting: true}}, nil
}

func testServer() *Server {
	ds := &domain.DaySeries{Station: "158", Day: "2026-12-07", Source: domain.SourceLive, Resolution: 60}
	for i := range ds.Minutes {
		ds.Minutes[i] = domain.Minute{Mech: 1, Docks: 3, Flags: domain.FlagInstalled | domain.FlagRenting | domain.FlagReturning}
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	return &Server{
		Status:       fakeStatus{st: sqlite.CollectorStatus{LastSuccess: now}},
		StationsRepo: stationsRepo{},
		Stats:        &stats.Service{Series: oneDay{ds}},
		Now:          func() time.Time { return now },
	}
}

func TestAvailabilityEndpoint(t *testing.T) {
	h := testServer().Handler()
	rec := get(t, h, "/api/availability?stations=158&range=08:00-09:00&slot=30")
	if rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var body struct {
		Meta  stats.Meta `json:"meta"`
		Slots []struct {
			Start   string   `json:"start"`
			GroupOK *float64 `json:"group_ok"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Meta.DaysUsed != 1 || len(body.Slots) != 2 || body.Slots[1].Start != "08:30" || *body.Slots[0].GroupOK != 1 {
		t.Errorf("body: %s", rec.Body)
	}
	if rec.Header().Get("X-Cache") != "miss" {
		t.Error("first call should be a miss")
	}
	if rec := get(t, h, "/api/availability?slot=30&range=08:00-09:00&stations=158"); rec.Header().Get("X-Cache") != "hit" {
		t.Error("same query (other param order) should hit the cache")
	}
}

func TestBadRequests(t *testing.T) {
	h := testServer().Handler()
	for _, path := range []string{
		"/api/availability",
		"/api/availability?stations=abc",
		"/api/availability?stations=1,2,3,4,5,6,7,8,9,10,11",
		"/api/availability?stations=158&range=09:00-08:00",
		"/api/availability?stations=158&days=0-9",
		"/api/availability?stations=158&type=gold",
		"/api/trip?dep=158&arr=159&ride=999",
		"/api/availability?stations=158&from=2026-13-01",
	} {
		if rec := get(t, h, path); rec.Code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d", path, rec.Code)
		}
	}
}

func TestTripHeatmapMonthlyStations(t *testing.T) {
	h := testServer().Handler()
	for _, path := range []string{
		"/api/trip?dep=158&arr=158&depart=07:00-09:00&ride=20",
		"/api/stations/158/heatmap?mode=docks",
		"/api/stations/158/monthly?range=07:00-09:00",
		"/api/stations",
	} {
		if rec := get(t, h, path); rec.Code != 200 {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
}

func TestPlacesEndpoint(t *testing.T) {
	s := testServer()
	s.Places = search.NewIndex([]domain.Place{{Name: "Toulouse-Saint-Agne", Kind: "transit", Lat: 43.579, Lon: 1.45}})
	h := s.Handler()
	rec := get(t, h, "/api/places?q=gare%20saint%20agne")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"name":"Toulouse-Saint-Agne"`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if rec := get(t, h, "/api/places?q=zzz"); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"places":[]`) {
		t.Errorf("no result: %s", rec.Body)
	}
	if rec := get(t, h, "/api/places?q=a&limit=99"); rec.Code != 400 {
		t.Errorf("limit: %d", rec.Code)
	}
}

func TestRideEndpointFallsBackToEstimate(t *testing.T) {
	h := testServer().Handler() // no matrix: straight-line estimate
	rec := get(t, h, "/api/ride?dep=158&arr=158")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"source":"estimate"`) {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if rec := get(t, h, "/api/ride?dep=999&arr=158"); rec.Code != 400 {
		t.Errorf("unknown station: %d", rec.Code)
	}
}
