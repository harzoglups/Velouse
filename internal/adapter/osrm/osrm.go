// Package osrm queries an OSRM server's table service.
package osrm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client talks to an OSRM HTTP server (e.g. http://velouse-osrm:5000).
type Client struct {
	BaseURL string
	HTTP    *http.Client
}

// Point is a WGS84 coordinate.
type Point struct{ Lat, Lon float64 }

// Table returns durations in seconds between every pair of points
// (nil entries: no route). The server must allow tables this large
// (osrm-routed --max-table-size).
func (c *Client) Table(ctx context.Context, pts []Point) ([][]*float64, error) {
	coords := make([]string, len(pts))
	for i, p := range pts {
		coords[i] = fmt.Sprintf("%.6f,%.6f", p.Lon, p.Lat)
	}
	url := strings.TrimSuffix(c.BaseURL, "/") + "/table/v1/bicycle/" + strings.Join(coords, ";") + "?annotations=duration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	client := c.HTTP
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var body struct {
		Code      string       `json:"code"`
		Message   string       `json:"message"`
		Durations [][]*float64 `json:"durations"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("osrm: HTTP %d: %w", resp.StatusCode, err)
	}
	if body.Code != "Ok" {
		return nil, fmt.Errorf("osrm: %s %s", body.Code, body.Message)
	}
	if len(body.Durations) != len(pts) {
		return nil, fmt.Errorf("osrm: %d rows for %d points", len(body.Durations), len(pts))
	}
	return body.Durations, nil
}
