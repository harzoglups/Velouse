package rawarchive

import (
	"os"
	"testing"
	"time"
)

func readAll(t *testing.T, path string) []Record {
	t.Helper()
	var out []Record
	if err := Read(path, func(r Record) error { out = append(out, r); return nil }); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRoundTripAndReopen(t *testing.T) {
	dir := t.TempDir()
	loc, _ := time.LoadLocation("Europe/Paris")
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, loc)

	w := NewWriter(dir, loc)
	if err := w.Append("station_status", at, []byte(`{"a":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Append("station_status", at.Add(time.Minute), []byte(`not json`)); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	// restart: a new writer appends a new frame to the same day file
	w2 := NewWriter(dir, loc)
	if err := w2.Append("station_information", at.Add(2*time.Minute), []byte(`{"b":2}`)); err != nil {
		t.Fatal(err)
	}
	w2.Close()

	recs := readAll(t, Path(dir, at, loc))
	if len(recs) != 3 {
		t.Fatalf("want 3 records, got %d", len(recs))
	}
	if string(recs[0].Payload) != `{"a":1}` || recs[1].Text != "not json" || recs[2].Kind != "station_information" {
		t.Errorf("unexpected records: %+v", recs)
	}
	if !recs[0].FetchedAt.Equal(at) {
		t.Errorf("time: %v", recs[0].FetchedAt)
	}
}

func TestReadsUnclosedFile(t *testing.T) {
	dir := t.TempDir()
	at := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	w := NewWriter(dir, time.UTC)
	for i := 0; i < 3; i++ {
		if err := w.Append("k", at.Add(time.Duration(i)*time.Minute), []byte(`{"i":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	// simulate a crash: no Close, frame left unterminated
	if got := readAll(t, Path(dir, at, time.UTC)); len(got) != 3 {
		t.Fatalf("want 3 records from unterminated frame, got %d", len(got))
	}
}

func TestSplitsByLocalDay(t *testing.T) {
	dir := t.TempDir()
	loc, _ := time.LoadLocation("Europe/Paris")
	w := NewWriter(dir, loc)
	// 23:30 UTC on Dec 8 is 00:30 on Dec 9 in Paris
	a := time.Date(2026, 12, 8, 22, 30, 0, 0, time.UTC)
	b := time.Date(2026, 12, 8, 23, 30, 0, 0, time.UTC)
	w.Append("k", a, []byte(`{}`))
	w.Append("k", b, []byte(`{}`))
	w.Close()
	for _, p := range []string{Path(dir, a, loc), Path(dir, b, loc)} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("missing %s", p)
		}
	}
	if Path(dir, a, loc) == Path(dir, b, loc) {
		t.Error("records should land in two day files")
	}
}
