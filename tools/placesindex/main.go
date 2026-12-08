// Command placesindex builds the place search index (places.json) from the
// self-hosted vector tiles: named points of interest, transit stops, streets
// and neighbourhoods. It is a separate module so that the server binary does
// not carry the tile-reading dependencies.
//
//	go run . -pmtiles ../../data/tiles/toulouse.pmtiles -out ../../data/tiles/places.json
package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/encoding/mvt"
	"github.com/paulmach/orb/maptile"
	"github.com/protomaps/go-pmtiles/pmtiles"
)

// Place is one entry of the index (short keys keep the file small).
type Place struct {
	Name string  `json:"n"`
	Kind string  `json:"k"`
	Lat  float64 `json:"a"`
	Lon  float64 `json:"o"`
}

// Kinds kept per layer (Protomaps basemap schema). Shops, restaurants,
// bus stops etc. are left out: too many, rarely a trip destination.
var keep = map[string]map[string]bool{
	"pois": set("station", "halt", "tram_stop", "stop", "bus_station", "aerodrome", "airport",
		"university", "college", "school", "hospital", "clinic", "townhall", "library", "theatre",
		"cinema", "museum", "arts_centre", "attraction", "stadium", "sports_centre", "sports_hall",
		"swimming_pool", "park", "garden", "zoo", "marketplace", "place_of_worship", "mall",
		"department_store", "supermarket", "courthouse", "police", "post_office", "community_centre",
		"pedestrian", "castle", "monument", "viewpoint", "office", "company", "industrial",
		"conference_centre", "exhibition_centre", "hotel", "gallery", "camp_site", "golf_course",
		"track", "pitch", "fire_station", "prison", "embassy"),
	"roads":  set("highway", "major_road", "minor_road", "pedestrian"),
	"places": set("neighbourhood", "macrohood", "locality", "suburb", "quarter", "town", "village", "hamlet"),
}

// Same-name features closer than this are merged into one entry.
func mergeRadius(layer string) float64 {
	if layer == "roads" {
		return 1500
	}
	return 400
}

func set(xs ...string) map[string]bool {
	m := map[string]bool{}
	for _, x := range xs {
		m[x] = true
	}
	return m
}

func main() {
	src := flag.String("pmtiles", "data/tiles/toulouse.pmtiles", "PMTiles archive")
	out := flag.String("out", "data/tiles/places.json", "output file")
	zoom := flag.Int("zoom", 15, "zoom level to scan (the archive's max zoom)")
	bboxStr := flag.String("bbox", "1.30,43.50,1.60,43.72", "minLon,minLat,maxLon,maxLat")
	flag.Parse()

	var b orb.Bound
	if _, err := fmt.Sscanf(*bboxStr, "%f,%f,%f,%f", &b.Min[0], &b.Min[1], &b.Max[0], &b.Max[1]); err != nil {
		log.Fatalf("bbox: %v", err)
	}
	abs, err := filepath.Abs(*src)
	if err != nil {
		log.Fatal(err)
	}
	ctx := context.Background()
	srv, err := pmtiles.NewServer("file://"+filepath.Dir(abs), "", log.New(io.Discard, "", 0), 64, "")
	if err != nil {
		log.Fatal(err)
	}
	srv.Start()
	name := strings.TrimSuffix(filepath.Base(abs), ".pmtiles")

	z := maptile.Zoom(*zoom)
	minT := maptile.At(orb.Point{b.Min[0], b.Max[1]}, z)
	maxT := maptile.At(orb.Point{b.Max[0], b.Min[1]}, z)

	type key struct{ layer, kind, name string } // kind already normalised by kindLabel
	points := map[key][]orb.Point{}
	tiles := 0
	for x := minT.X; x <= maxT.X; x++ {
		for y := minT.Y; y <= maxT.Y; y++ {
			t := maptile.New(x, y, z)
			status, _, data := srv.Get(ctx, fmt.Sprintf("/%s/%d/%d/%d.mvt", name, z, x, y))
			if status != 200 || len(data) == 0 {
				continue
			}
			if bytes.HasPrefix(data, []byte{0x1f, 0x8b}) {
				zr, err := gzip.NewReader(bytes.NewReader(data))
				if err != nil {
					log.Fatal(err)
				}
				if data, err = io.ReadAll(zr); err != nil {
					log.Fatal(err)
				}
			}
			layers, err := mvt.Unmarshal(data)
			if err != nil {
				log.Fatalf("tile %v: %v", t, err)
			}
			layers.ProjectToWGS84(t)
			tiles++
			for _, l := range layers {
				kinds := keep[l.Name]
				if kinds == nil {
					continue
				}
				for _, f := range l.Features {
					n, _ := f.Properties["name"].(string)
					k, _ := f.Properties["kind"].(string)
					if n == "" || !kinds[k] {
						continue
					}
					p, ok := representative(f.Geometry)
					if !ok || !b.Contains(p) {
						continue
					}
					kk := key{l.Name, kindLabel(l.Name, k), strings.TrimSpace(n)}
					points[kk] = append(points[kk], p)
				}
			}
		}
	}

	var places []Place
	for k, pts := range points {
		for _, c := range cluster(pts, mergeRadius(k.layer)) {
			places = append(places, Place{Name: k.name, Kind: k.kind, Lat: round(c[1]), Lon: round(c[0])})
		}
	}
	sort.Slice(places, func(i, j int) bool {
		if places[i].Name != places[j].Name {
			return places[i].Name < places[j].Name
		}
		return places[i].Kind < places[j].Kind
	})
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	enc := json.NewEncoder(f)
	if err := enc.Encode(places); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Printf("%d tiles scanned, %d places written to %s", tiles, len(places), *out)
}

// kindLabel keeps POI kinds as is (transit kinds merged so a stop and its
// station collapse into one entry); roads and places get a generic kind.
func kindLabel(layer, kind string) string {
	switch kind {
	case "station", "halt", "tram_stop", "stop", "bus_station":
		return "transit"
	}
	switch layer {
	case "roads":
		return "street"
	case "places":
		return "neighbourhood"
	}
	return kind
}

// representative returns a point standing for a geometry.
func representative(g orb.Geometry) (orb.Point, bool) {
	switch v := g.(type) {
	case orb.Point:
		return v, true
	case orb.MultiPoint:
		if len(v) > 0 {
			return v[0], true
		}
	case orb.LineString:
		if len(v) > 0 {
			return v[len(v)/2], true
		}
	case orb.MultiLineString:
		if len(v) > 0 && len(v[0]) > 0 {
			return v[0][len(v[0])/2], true
		}
	case orb.Polygon, orb.MultiPolygon:
		c := v.Bound().Center()
		return c, true
	}
	return orb.Point{}, false
}

// cluster merges points closer than radius metres (greedy), returning centroids.
func cluster(pts []orb.Point, radius float64) []orb.Point {
	type group struct {
		sum orb.Point
		n   float64
	}
	var groups []group
	for _, p := range pts {
		placed := false
		for i := range groups {
			c := orb.Point{groups[i].sum[0] / groups[i].n, groups[i].sum[1] / groups[i].n}
			if dist(c, p) <= radius {
				groups[i].sum[0] += p[0]
				groups[i].sum[1] += p[1]
				groups[i].n++
				placed = true
				break
			}
		}
		if !placed {
			groups = append(groups, group{sum: p, n: 1})
		}
	}
	out := make([]orb.Point, len(groups))
	for i, g := range groups {
		out[i] = orb.Point{g.sum[0] / g.n, g.sum[1] / g.n}
	}
	return out
}

func dist(a, b orb.Point) float64 {
	const r = 6371000
	dx := (b[0] - a[0]) * math.Pi / 180 * math.Cos(a[1]*math.Pi/180)
	dy := (b[1] - a[1]) * math.Pi / 180
	return r * math.Hypot(dx, dy)
}

func round(v float64) float64 { return math.Round(v*1e5) / 1e5 }
