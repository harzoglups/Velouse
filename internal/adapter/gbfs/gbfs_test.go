package gbfs

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParseStatus(t *testing.T) {
	snap, err := New(DefaultBaseURL, "test").ParseStatus(read(t, "station_status.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Stations) != 3 {
		t.Fatalf("want 3 stations, got %d", len(snap.Stations))
	}
	if snap.SourceUpdated.IsZero() {
		t.Error("last_updated not parsed")
	}
	s := snap.Stations["1"]
	if s.Mech != 2 || s.Elec != 1 || s.Docks != 11 || s.Disabled != 3 {
		t.Errorf("station 1 counts: %+v", s)
	}
	if !s.Installed || !s.Renting || !s.Returning || !s.Connected {
		t.Errorf("station 1 flags: %+v", s)
	}
}

func TestParseStatusWithoutBreakdown(t *testing.T) {
	raw := []byte(`{"data":{"stations":[{"station_id":"9","num_vehicles_available":4,"num_docks_available":2,"is_installed":true}]}}`)
	snap, err := New(DefaultBaseURL, "test").ParseStatus(raw)
	if err != nil {
		t.Fatal(err)
	}
	s := snap.Stations["9"]
	if s.Mech != 4 || s.Elec != 0 || !s.Connected {
		t.Errorf("got %+v", s)
	}
}

func TestParseStatusErrors(t *testing.T) {
	c := New(DefaultBaseURL, "test")
	for _, raw := range []string{`not json`, `{"data":{"stations":[]}}`} {
		if _, err := c.ParseStatus([]byte(raw)); err == nil {
			t.Errorf("%q: expected error", raw)
		}
	}
}

func TestParseStations(t *testing.T) {
	st, err := New(DefaultBaseURL, "test").ParseStations(read(t, "station_information.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(st) != 2 {
		t.Fatalf("want 2, got %d", len(st))
	}
	if st[0].Name != "POIDS DE L'HUILE" || st[0].Capacity != 19 || st[0].Lat == 0 {
		t.Errorf("station 1: %+v", st[0])
	}
	if st[1].Name != "LAFAYETTE" {
		t.Errorf("number prefix not removed: %q", st[1].Name)
	}
}

func TestParseStationsV2Name(t *testing.T) {
	raw := []byte(`{"data":{"stations":[{"station_id":"1","name":"00158 - URSS  - MARAN"}]}}`)
	st, err := New(DefaultBaseURL, "test").ParseStations(raw)
	if err != nil {
		t.Fatal(err)
	}
	if st[0].Name != "URSS - MARAN" {
		t.Errorf("got %q", st[0].Name)
	}
}

func TestFetchSendsUserAgentAndChecksStatus(t *testing.T) {
	var ua string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua = r.Header.Get("User-Agent")
		if r.URL.Path == "/station_information.json" {
			http.Error(w, "nope", http.StatusServiceUnavailable)
			return
		}
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()

	c := New(srv.URL, "velouse-test")
	if _, err := c.FetchStatus(context.Background()); err != nil {
		t.Fatal(err)
	}
	if ua != "velouse-test" {
		t.Errorf("user agent: %q", ua)
	}
	if _, err := c.FetchStations(context.Background()); err == nil {
		t.Error("expected error on HTTP 503")
	}
}
