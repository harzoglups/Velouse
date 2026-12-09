package httpapi

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// siteHandler serves a single-page application: existing files as is
// (immutable build assets cached for a year), any other path gets index.html.
// With pages set, index.html is completed for that path (seo.go) and unknown
// pages answer 404. Files of extraDir (not versioned: search engine ownership
// checks…) are served at the root when the build has no file of that name.
func siteHandler(site fs.FS, pages func(r *http.Request) pageMeta, extraDir string) http.Handler {
	files := http.FileServerFS(site)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(site, p); errors.Is(err, fs.ErrNotExist) {
			if path.Ext(p) != "" { // a missing asset is a real 404
				if extra := filepath.Join(extraDir, p); extraDir != "" && !strings.Contains(p, "/") && fileExists(extra) {
					w.Header().Set("Cache-Control", "no-cache")
					http.ServeFile(w, r, extra)
					return
				}
				http.NotFound(w, r)
				return
			}
			p = "index.html"
		}
		switch {
		case strings.HasPrefix(p, "_app/immutable/"):
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		case p == "index.html" || p == "service-worker.js" || p == "manifest.webmanifest":
			w.Header().Set("Cache-Control", "no-cache")
		default:
			w.Header().Set("Cache-Control", "public, max-age=3600")
		}
		if p == "index.html" {
			if pages == nil {
				http.ServeFileFS(w, r, site, "index.html")
				return
			}
			shell, err := fs.ReadFile(site, "index.html")
			if err != nil {
				http.Error(w, "site unavailable", http.StatusInternalServerError)
				return
			}
			m := pages(r)
			code := http.StatusOK
			if m.NotFound {
				code = http.StatusNotFound
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(code)
			if r.Method != http.MethodHead {
				w.Write(renderPage(shell, m, baseURL(r)))
			}
			return
		}
		files.ServeHTTP(w, r)
	})
}

// tilesHandler serves map assets from dir (vector tiles with HTTP Range).
func tilesHandler(dir string) http.Handler {
	files := http.StripPrefix("/tiles/", http.FileServer(http.Dir(dir)))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r) // no directory listings
			return
		}
		w.Header().Set("Cache-Control", "public, max-age=86400")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		files.ServeHTTP(w, r)
	})
}

func fileExists(name string) bool {
	st, err := os.Stat(name)
	return err == nil && st.Mode().IsRegular()
}

func dirExists(dir string) bool {
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}
