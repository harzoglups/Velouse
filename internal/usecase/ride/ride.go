// Package ride estimates bike ride times between groups of stations, from a
// precomputed station-to-station matrix (real bike routes, see
// docs/DECISIONS.md D26) with a straight-line fallback.
package ride

import (
	"math"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

// Fallback model when a pair is missing from the matrix.
const (
	Detour     = 1.3  // street network vs straight line
	SpeedKmh   = 15.0 // average bike-share speed in town
	DockingMin = 1    // taking and docking the bike
)

// Matrix holds ride durations in seconds between stations (-1 = no route).
type Matrix struct {
	Generated time.Time          `json:"generated"`
	IDs       []domain.StationID `json:"ids"`
	Seconds   [][]int32          `json:"seconds"`
	index     map[domain.StationID]int
}

// Index prepares lookups; call after decoding.
func (m *Matrix) Index() {
	m.index = make(map[domain.StationID]int, len(m.IDs))
	for i, id := range m.IDs {
		m.index[id] = i
	}
}

// Lookup returns the ride time in seconds between two stations.
func (m *Matrix) Lookup(a, b domain.StationID) (int32, bool) {
	if m == nil || m.index == nil {
		return 0, false
	}
	i, ok1 := m.index[a]
	j, ok2 := m.index[b]
	if !ok1 || !ok2 || m.Seconds[i][j] < 0 {
		return 0, false
	}
	return m.Seconds[i][j], true
}

// Result is a ride time estimate.
type Result struct {
	Minutes    int     `json:"minutes"`
	Source     string  `json:"source"` // "routes" (matrix) or "estimate" (straight line)
	DistanceKm float64 `json:"distance_km,omitempty"`
}

// Estimate returns the average ride time over every departure × arrival pair.
// Pairs missing from the matrix make the whole estimate fall back to the
// straight-line model between group centres, so groups are never half-mixed.
func Estimate(m *Matrix, dep, arr []domain.Station) (Result, bool) {
	if len(dep) == 0 || len(arr) == 0 {
		return Result{}, false
	}
	var sum float64
	n := 0
	for _, a := range dep {
		for _, b := range arr {
			s, ok := m.Lookup(a.ID, b.ID)
			if !ok {
				return straight(dep, arr), true
			}
			sum += float64(s)
			n++
		}
	}
	return Result{Minutes: clamp(int(math.Round(sum/float64(n)/60)) + DockingMin), Source: "routes"}, true
}

func straight(dep, arr []domain.Station) Result {
	alat, alon := centre(dep)
	blat, blon := centre(arr)
	km := Distance(alat, alon, blat, blon) / 1000 * Detour
	return Result{
		Minutes:    clamp(int(math.Round(km/SpeedKmh*60)) + DockingMin),
		Source:     "estimate",
		DistanceKm: math.Round(km*10) / 10,
	}
}

func centre(list []domain.Station) (lat, lon float64) {
	for _, s := range list {
		lat += s.Lat
		lon += s.Lon
	}
	return lat / float64(len(list)), lon / float64(len(list))
}

func clamp(m int) int { return min(120, max(2, m)) }

// Distance in metres between two WGS84 points (equirectangular, fine at city scale).
func Distance(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000
	x := (lon2 - lon1) * math.Pi / 180 * math.Cos((lat1+lat2)/2*math.Pi/180)
	y := (lat2 - lat1) * math.Pi / 180
	return r * math.Hypot(x, y)
}
