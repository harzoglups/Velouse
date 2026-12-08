package ride

import (
	"testing"

	"github.com/harzoglups/velouse/internal/domain"
)

var (
	a = domain.Station{ID: "1", Lat: 43.58, Lon: 1.45}
	b = domain.Station{ID: "2", Lat: 43.58, Lon: 1.38} // ~5.6 km west
	c = domain.Station{ID: "3", Lat: 43.581, Lon: 1.381}
)

func matrix() *Matrix {
	m := &Matrix{IDs: []domain.StationID{"1", "2", "3"}, Seconds: [][]int32{
		{0, 1500, 1620},
		{1490, 0, 60},
		{1610, 70, -1},
	}}
	m.Index()
	return m
}

func TestEstimateFromMatrix(t *testing.T) {
	r, ok := Estimate(matrix(), []domain.Station{a}, []domain.Station{b, c})
	// average of 1500 s and 1620 s = 1560 s = 26 min, + 1 min docking
	if !ok || r.Source != "routes" || r.Minutes != 27 {
		t.Errorf("got %+v", r)
	}
}

func TestFallbackWhenPairMissing(t *testing.T) {
	r, ok := Estimate(matrix(), []domain.Station{c}, []domain.Station{c}) // -1 in matrix
	if !ok || r.Source != "estimate" {
		t.Errorf("got %+v", r)
	}
	d := domain.Station{ID: "99", Lat: 43.58, Lon: 1.45} // unknown station
	r, _ = Estimate(matrix(), []domain.Station{d}, []domain.Station{b})
	// ~5.6 km × 1.3 = 7.3 km at 15 km/h = 29 min + 1
	if r.Source != "estimate" || r.Minutes < 28 || r.Minutes > 31 || r.DistanceKm < 7 || r.DistanceKm > 7.6 {
		t.Errorf("straight-line estimate: %+v", r)
	}
	if _, ok := Estimate(nil, nil, []domain.Station{b}); ok {
		t.Error("empty group must not give an estimate")
	}
}
