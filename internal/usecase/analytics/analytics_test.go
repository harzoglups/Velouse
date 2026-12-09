package analytics

import (
	"bytes"
	"context"
	"testing"
	"time"
)

type memStore struct {
	counts   map[string]map[Key]int64
	salts    map[string][]byte
	visitors map[string]map[string]bool
}

func newMem() *memStore {
	return &memStore{counts: map[string]map[Key]int64{}, salts: map[string][]byte{}, visitors: map[string]map[string]bool{}}
}

func (m *memStore) Add(_ context.Context, day string, c map[Key]int64) error {
	if m.counts[day] == nil {
		m.counts[day] = map[Key]int64{}
	}
	for k, n := range c {
		m.counts[day][k] += n
	}
	return nil
}
func (m *memStore) Salt(_ context.Context, day string) ([]byte, error) {
	for d := range m.salts {
		if d != day {
			delete(m.salts, d)
			delete(m.visitors, d)
		}
	}
	if m.salts[day] == nil {
		m.salts[day] = NewSalt()
	}
	return m.salts[day], nil
}
func (m *memStore) AddVisitor(_ context.Context, day string, h []byte) (bool, error) {
	if m.visitors[day] == nil {
		m.visitors[day] = map[string]bool{}
	}
	if m.visitors[day][string(h)] {
		return false, nil
	}
	m.visitors[day][string(h)] = true
	return true, nil
}
func (m *memStore) Counters(context.Context, string, string) ([]Row, error) { return nil, nil }

func TestVisitorsAndCounters(t *testing.T) {
	ctx := context.Background()
	loc, _ := time.LoadLocation("Europe/Paris")
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, loc)
	st := newMem()
	r := &Recorder{Store: st, Loc: loc, Now: func() time.Time { return now }}

	if !r.Visitor(ctx, "1.2.3.4", "UA") || r.Visitor(ctx, "1.2.3.4", "UA") {
		t.Fatal("same visitor must be counted once")
	}
	if !r.Visitor(ctx, "1.2.3.4", "other UA") {
		t.Fatal("different browser = other visitor")
	}
	// a restarted server (new recorder) shares the stored salt and fingerprints
	r2 := &Recorder{Store: st, Loc: loc, Now: func() time.Time { return now }}
	if r2.Visitor(ctx, "1.2.3.4", "UA") {
		t.Error("visitor already seen today before restart")
	}
	r.Count("pageview", "/", 3)
	r.Flush(ctx)
	r2.Flush(ctx)
	day := st.counts["2026-12-09"]
	if day[Key{"visitors", ""}] != 2 || day[Key{"pageview", "/"}] != 3 {
		t.Errorf("counters: %v", day)
	}

	// next day: new salt, yesterday's fingerprints gone, same person = new visitor
	oldSalt := append([]byte{}, st.salts["2026-12-09"]...)
	now = now.Add(24 * time.Hour)
	if !r.Visitor(ctx, "1.2.3.4", "UA") {
		t.Error("new day: visitor counted again")
	}
	if _, ok := st.salts["2026-12-09"]; ok || bytes.Equal(st.salts["2026-12-10"], oldSalt) {
		t.Error("yesterday's salt must be deleted and replaced")
	}
	if len(st.visitors["2026-12-09"]) != 0 {
		t.Error("yesterday's fingerprints must be deleted")
	}
}

func TestParseUA(t *testing.T) {
	cases := []struct {
		ua, device, browser, os string
		bot                     bool
	}{
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1", "mobile", "Safari", "iOS", false},
		{"Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36", "mobile", "Chrome", "Android", false},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Safari/537.36 Edg/130.0", "ordinateur", "Edge", "macOS", false},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:132.0) Gecko/20100101 Firefox/132.0", "ordinateur", "Firefox", "Windows", false},
		{"Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)", "ordinateur", "Autre", "Autre", true},
		{"", "", "", "", true},
	}
	for _, c := range cases {
		got := ParseUA(c.ua)
		if got.Bot != c.bot || (!c.bot && (got.Device != c.device || got.Browser != c.browser || got.OS != c.os)) {
			t.Errorf("%q: %+v", c.ua, got)
		}
	}
}
