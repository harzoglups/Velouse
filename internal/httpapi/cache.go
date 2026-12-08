package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"runtime"
	"sync"
	"time"
)

// Statistics only cover complete past days, which change once a night:
// responses are cached in memory and by browsers.
const (
	cacheTTL     = 30 * time.Minute
	cacheEntries = 1000
	clientMaxAge = "public, max-age=600"
)

type cacheEntry struct {
	body    []byte
	expires time.Time
}

type responseCache struct {
	mu      sync.Mutex
	entries map[string]cacheEntry
	// limits concurrent computations so a burst cannot saturate the server
	slots chan struct{}
}

func newResponseCache() *responseCache {
	return &responseCache{entries: map[string]cacheEntry{}, slots: make(chan struct{}, runtime.NumCPU())}
}

func (c *responseCache) get(key string, now time.Time) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || now.After(e.expires) {
		return nil, false
	}
	return e.body, true
}

func (c *responseCache) put(key string, body []byte, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= cacheEntries {
		for k, e := range c.entries { // drop expired entries, or everything if none
			if now.After(e.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= cacheEntries {
			c.entries = map[string]cacheEntry{}
		}
	}
	c.entries[key] = cacheEntry{body: body, expires: now.Add(cacheTTL)}
}

// cached serves fn's result as JSON, from cache when possible.
func (s *Server) cached(w http.ResponseWriter, r *http.Request, fn func(context.Context, url.Values) (any, error)) {
	q := r.URL.Query()
	key := r.URL.Path + "?" + q.Encode() // Encode sorts keys
	now := s.Now()
	if body, ok := s.cache.get(key, now); ok {
		writeCached(w, body, "hit")
		return
	}
	select {
	case s.cache.slots <- struct{}{}:
		defer func() { <-s.cache.slots }()
	case <-r.Context().Done():
		return
	}
	start := time.Now()
	res, err := fn(r.Context(), q)
	if err != nil {
		s.fail(w, err)
		return
	}
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(res); err != nil {
		s.fail(w, err)
		return
	}
	s.cache.put(key, buf.Bytes(), now)
	s.Log.Debug("computed", "path", r.URL.Path, "ms", time.Since(start).Milliseconds())
	writeCached(w, buf.Bytes(), "miss")
}

func writeCached(w http.ResponseWriter, body []byte, status string) {
	h := w.Header()
	h.Set("Content-Type", "application/json; charset=utf-8")
	h.Set("Cache-Control", clientMaxAge)
	h.Set("X-Cache", status)
	w.Write(body)
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	var br badRequest
	if errors.As(err, &br) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": br.Error()})
		return
	}
	s.Log.Error("request failed", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}
