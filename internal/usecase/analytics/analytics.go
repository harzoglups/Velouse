// Package analytics measures the site's audience anonymously (docs/DECISIONS.md D27):
// no cookie, no identifier, no IP address stored. Only daily aggregated
// counters are kept. Unique visitors are counted with a daily fingerprint
// (salted hash of IP + user agent); the salt and the fingerprints are deleted
// at the end of the day, so nothing can be linked from one day to the next.
package analytics

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"log/slog"
	"sync"
	"time"
)

// Key identifies a counter: a metric (e.g. "pageview") and a value (e.g. "/carte").
type Key struct{ Metric, Key string }

// Row is a stored counter.
type Row struct {
	Day    string
	Metric string
	Key    string
	N      int64
}

// Store persists daily counters and the current day's fingerprints.
type Store interface {
	Add(ctx context.Context, day string, counts map[Key]int64) error
	// Salt returns the salt of day, creating it if needed, and deletes salts
	// and fingerprints of previous days.
	Salt(ctx context.Context, day string) ([]byte, error)
	// AddVisitor records a fingerprint for day and reports whether it is new.
	AddVisitor(ctx context.Context, day string, hash []byte) (bool, error)
	Counters(ctx context.Context, from, to string) ([]Row, error)
}

// Recorder aggregates counters in memory and flushes them periodically.
type Recorder struct {
	Store Store
	Loc   *time.Location
	Log   *slog.Logger
	Now   func() time.Time

	mu      sync.Mutex
	pending map[string]map[Key]int64 // day → counters not yet flushed
	saltDay string
	salt    []byte
	seen    map[[32]byte]bool // today's fingerprints already recorded
}

func (r *Recorder) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// Day returns the local day of t.
func (r *Recorder) Day(t time.Time) string { return t.In(r.Loc).Format("2006-01-02") }

// Count adds n to a counter of today.
func (r *Recorder) Count(metric, key string, n int64) {
	day := r.Day(r.now())
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.pending == nil {
		r.pending = map[string]map[Key]int64{}
	}
	if r.pending[day] == nil {
		r.pending[day] = map[Key]int64{}
	}
	r.pending[day][Key{metric, key}] += n
}

// Visitor counts a visitor of today once, from a daily fingerprint.
// Returns true for the first hit of this visitor today.
func (r *Recorder) Visitor(ctx context.Context, ip, userAgent string) bool {
	day := r.Day(r.now())
	r.mu.Lock()
	if r.saltDay != day {
		salt, err := r.Store.Salt(ctx, day)
		if err != nil {
			r.mu.Unlock()
			r.log().Error("analytics salt", "err", err)
			return false
		}
		r.saltDay, r.salt, r.seen = day, salt, map[[32]byte]bool{}
	}
	h := sha256.New()
	h.Write(r.salt)
	h.Write([]byte{0})
	h.Write([]byte(ip))
	h.Write([]byte{0})
	h.Write([]byte(userAgent))
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	if r.seen[sum] {
		r.mu.Unlock()
		return false
	}
	r.seen[sum] = true
	r.mu.Unlock()

	isNew, err := r.Store.AddVisitor(ctx, day, sum[:])
	if err != nil {
		r.log().Error("analytics visitor", "err", err)
		return false
	}
	if isNew {
		r.Count("visitors", "", 1)
	}
	return isNew
}

// Flush writes pending counters.
func (r *Recorder) Flush(ctx context.Context) error {
	r.mu.Lock()
	pending := r.pending
	r.pending = nil
	r.mu.Unlock()
	for day, counts := range pending {
		if err := r.Store.Add(ctx, day, counts); err != nil {
			// keep them for the next attempt
			r.mu.Lock()
			if r.pending == nil {
				r.pending = map[string]map[Key]int64{}
			}
			if r.pending[day] == nil {
				r.pending[day] = map[Key]int64{}
			}
			for k, n := range counts {
				r.pending[day][k] += n
			}
			r.mu.Unlock()
			return err
		}
	}
	return nil
}

// Run flushes every interval until ctx ends, then flushes one last time.
func (r *Recorder) Run(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			if err := r.Flush(context.Background()); err != nil {
				r.log().Error("analytics flush", "err", err)
			}
			return
		case <-t.C:
			if err := r.Flush(ctx); err != nil {
				r.log().Error("analytics flush", "err", err)
			}
		}
	}
}

func (r *Recorder) log() *slog.Logger {
	if r.Log == nil {
		return slog.Default()
	}
	return r.Log
}

// NewSalt returns 32 random bytes.
func NewSalt() []byte {
	b := make([]byte, 32)
	rand.Read(b)
	return b
}
