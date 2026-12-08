// Package gbfs is a minimal client for GBFS v3 station feeds.
package gbfs

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
)

// DefaultBaseURL is the VélôToulouse GBFS v3 root.
const DefaultBaseURL = "https://api.cyclocity.fr/contracts/toulouse/gbfs/v3/"

const maxBody = 16 << 20 // 16 MiB, the status feed is ~150 KiB

// Client fetches and parses GBFS feeds.
type Client struct {
	BaseURL   string
	UserAgent string
	HTTP      *http.Client
}

// New returns a client with a short timeout.
func New(baseURL, userAgent string) *Client {
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	return &Client{
		BaseURL:   baseURL,
		UserAgent: userAgent,
		HTTP:      &http.Client{Timeout: 15 * time.Second},
	}
}

// FetchStatus returns the raw station_status.json payload.
func (c *Client) FetchStatus(ctx context.Context) ([]byte, error) {
	return c.get(ctx, "station_status.json")
}

// FetchStations returns the raw station_information.json payload.
func (c *Client) FetchStations(ctx context.Context) ([]byte, error) {
	return c.get(ctx, "station_information.json")
}

func (c *Client) get(ctx context.Context, name string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+name, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", c.UserAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s: HTTP %d", name, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", name, err)
	}
	return body, nil
}

type statusDoc struct {
	LastUpdated string `json:"last_updated"`
	Data        struct {
		Stations []struct {
			StationID      string         `json:"station_id"`
			NumAvailable   int            `json:"num_vehicles_available"`
			VehicleTypes   []vehicleCount `json:"vehicle_types_available"`
			NumDisabled    int            `json:"num_vehicles_disabled"`
			DocksAvailable int            `json:"num_docks_available"`
			IsInstalled    bool           `json:"is_installed"`
			IsRenting      bool           `json:"is_renting"`
			IsReturning    bool           `json:"is_returning"`
			IsConnected    *bool          `json:"_is_connected"`
		} `json:"stations"`
	} `json:"data"`
}

type vehicleCount struct {
	ID    string `json:"vehicle_type_id"`
	Count int    `json:"count"`
}

// ParseStatus decodes a station_status.json (v3) payload.
func (c *Client) ParseStatus(raw []byte) (domain.Snapshot, error) {
	var doc statusDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return domain.Snapshot{}, err
	}
	if len(doc.Data.Stations) == 0 {
		return domain.Snapshot{}, fmt.Errorf("no station in status feed")
	}
	snap := domain.Snapshot{Stations: make(map[domain.StationID]domain.Status, len(doc.Data.Stations))}
	if t, err := time.Parse(time.RFC3339, doc.LastUpdated); err == nil {
		snap.SourceUpdated = t
	}
	for _, s := range doc.Data.Stations {
		if s.StationID == "" {
			continue
		}
		st := domain.Status{
			Docks:     s.DocksAvailable,
			Disabled:  s.NumDisabled,
			Installed: s.IsInstalled,
			Renting:   s.IsRenting,
			Returning: s.IsReturning,
			Connected: s.IsConnected == nil || *s.IsConnected,
		}
		if len(s.VehicleTypes) == 0 {
			st.Mech = s.NumAvailable // no breakdown: count everything as mechanical
		}
		for _, v := range s.VehicleTypes {
			if v.ID == "electrical" {
				st.Elec += v.Count
			} else {
				st.Mech += v.Count
			}
		}
		snap.Stations[domain.StationID(s.StationID)] = st
	}
	return snap, nil
}

type stationsDoc struct {
	Data struct {
		Stations []struct {
			StationID string          `json:"station_id"`
			Name      json.RawMessage `json:"name"`
			Lat       float64         `json:"lat"`
			Lon       float64         `json:"lon"`
			Address   string          `json:"address"`
			Capacity  int             `json:"capacity"`
			Bonus     bool            `json:"_is_bonus"`
			Overflow  bool            `json:"_has_overflow"`
		} `json:"stations"`
	} `json:"data"`
}

// ParseStations decodes a station_information.json (v3, or v2 plain names) payload.
func (c *Client) ParseStations(raw []byte) ([]domain.Station, error) {
	var doc stationsDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if len(doc.Data.Stations) == 0 {
		return nil, fmt.Errorf("no station in information feed")
	}
	out := make([]domain.Station, 0, len(doc.Data.Stations))
	for _, s := range doc.Data.Stations {
		if s.StationID == "" {
			continue
		}
		out = append(out, domain.Station{
			ID:       domain.StationID(s.StationID),
			Name:     CleanName(localizedName(s.Name)),
			Address:  strings.TrimSpace(s.Address),
			Lat:      s.Lat,
			Lon:      s.Lon,
			Capacity: s.Capacity,
			Bonus:    s.Bonus,
			Overflow: s.Overflow,
		})
	}
	return out, nil
}

// localizedName picks the French name of a v3 localized string, falling back
// to the first entry, or accepts a plain v2 string.
func localizedName(raw json.RawMessage) string {
	var plain string
	if json.Unmarshal(raw, &plain) == nil {
		return plain
	}
	var list []struct {
		Text     string `json:"text"`
		Language string `json:"language"`
	}
	if json.Unmarshal(raw, &list) != nil || len(list) == 0 {
		return ""
	}
	for _, n := range list {
		if n.Language == "fr" {
			return n.Text
		}
	}
	return list[0].Text
}

var numberPrefix = regexp.MustCompile(`^\s*\d+\s*-\s*`)

// CleanName removes the "00002 - " number prefix some station names carry
// and normalises spaces.
func CleanName(name string) string {
	return strings.Join(strings.Fields(numberPrefix.ReplaceAllString(name, "")), " ")
}
