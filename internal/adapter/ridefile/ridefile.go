// Package ridefile stores the ride matrix as JSON and reloads it when the
// file changes (the weekly job replaces it while the server runs).
package ridefile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/harzoglups/velouse/internal/usecase/ride"
)

// Save writes the matrix atomically (temp file + rename).
func Save(path string, m *ride.Matrix) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if err := json.NewEncoder(f).Encode(m); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// Load reads a matrix file.
func Load(path string) (*ride.Matrix, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m ride.Matrix
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, err
	}
	m.Index()
	return &m, nil
}

// Watcher serves the current matrix, reloading the file when it changes.
type Watcher struct {
	Path  string
	Every time.Duration // how often the file is checked (default 5 min)

	mu      sync.Mutex
	m       *ride.Matrix
	mtime   time.Time
	checked time.Time
}

// Matrix returns the latest matrix, or nil if none is available.
func (w *Watcher) Matrix() *ride.Matrix {
	w.mu.Lock()
	defer w.mu.Unlock()
	every := w.Every
	if every == 0 {
		every = 5 * time.Minute
	}
	if w.m != nil && time.Since(w.checked) < every {
		return w.m
	}
	w.checked = time.Now()
	st, err := os.Stat(w.Path)
	if err != nil || (w.m != nil && st.ModTime().Equal(w.mtime)) {
		return w.m
	}
	if m, err := Load(w.Path); err == nil {
		w.m, w.mtime = m, st.ModTime()
	}
	return w.m
}
