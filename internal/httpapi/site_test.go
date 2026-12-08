package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestSiteFallbackAndCaching(t *testing.T) {
	site := fstest.MapFS{
		"index.html":                {Data: []byte("<html>app</html>")},
		"_app/immutable/entry/a.js": {Data: []byte("js")},
		"favicon.svg":               {Data: []byte("<svg/>")},
	}
	h := (&Server{Status: fakeStatus{}, Site: site}).Handler()
	cases := []struct {
		path, cache string
		code        int
	}{
		{"/", "no-cache", 200},
		{"/station/158", "no-cache", 200}, // client-side route → index.html
		{"/_app/immutable/entry/a.js", "public, max-age=31536000, immutable", 200},
		{"/favicon.svg", "public, max-age=3600", 200},
		{"/missing.js", "", 404},
	}
	for _, c := range cases {
		rec := get(t, h, c.path)
		if rec.Code != c.code || rec.Header().Get("Cache-Control") != c.cache {
			t.Errorf("%s: code %d cache %q", c.path, rec.Code, rec.Header().Get("Cache-Control"))
		}
	}
}

func TestTilesRange(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "t.pmtiles"), []byte("0123456789"), 0o644)
	h := (&Server{Status: fakeStatus{}, TilesDir: dir}).Handler()
	req := httptest.NewRequest(http.MethodGet, "/tiles/t.pmtiles", nil)
	req.Header.Set("Range", "bytes=2-4")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != "234" {
		t.Errorf("range: %d %q", rec.Code, rec.Body)
	}
	if rec := get(t, h, "/tiles/"); rec.Code != 404 {
		t.Errorf("directory listing must be refused: %d", rec.Code)
	}
}
