package ridefile

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/ride"
)

func TestSaveLoadWatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ride", "matrix.json")
	w := &Watcher{Path: path, Every: time.Nanosecond}
	if w.Matrix() != nil {
		t.Fatal("no file yet")
	}
	m := &ride.Matrix{IDs: []domain.StationID{"1", "2"}, Seconds: [][]int32{{0, 600}, {610, 0}}}
	if err := Save(path, m); err != nil {
		t.Fatal(err)
	}
	if s, ok := w.Matrix().Lookup("1", "2"); !ok || s != 600 {
		t.Fatalf("lookup %d %v", s, ok)
	}
	time.Sleep(10 * time.Millisecond) // distinct mtime
	m.Seconds[0][1] = 900
	if err := Save(path, m); err != nil {
		t.Fatal(err)
	}
	if s, _ := w.Matrix().Lookup("1", "2"); s != 900 {
		t.Errorf("reload: %d", s)
	}
}
