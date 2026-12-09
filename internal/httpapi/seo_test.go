package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

const testShell = `<html><head><meta name="description" content="default" /><title>Velouse</title></head>` +
	`<body><div id="seo"></div><div>app</div></body></html>`

func seoServer() http.Handler {
	s := testServer()
	s.Site = fstest.MapFS{"index.html": {Data: []byte(testShell)}}
	return s.Handler()
}

func TestStationPageMeta(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/station/158", nil)
	req.Host = "velo.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	seoServer().ServeHTTP(rec, req)
	body := rec.Body.String()
	if rec.Code != 200 {
		t.Fatalf("code %d", rec.Code)
	}
	for _, want := range []string{
		"<title>URSS - Maran : vélos et places VélôToulouse — Velouse</title>",
		`<link rel="canonical" href="https://velo.example/station/158" />`,
		`<meta property="og:title" content="URSS - Maran`,
		`<h1>Station VélôToulouse URSS - Maran</h1>`,
		"un vélo est disponible 100 % du temps et une place libre 100 % du temps",
		"<div>app</div>",
		`<meta property="og:image" content="https://velo.example/og.png" />`,
		`content="summary_large_image"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q in\n%s", want, body)
		}
	}
	if strings.Contains(body, `content="default"`) || strings.Count(body, `name="description"`) != 1 {
		t.Errorf("description not replaced:\n%s", body)
	}
}

func TestUnknownPagesAre404(t *testing.T) {
	h := seoServer()
	for _, p := range []string{"/station/999", "/station/abc", "/nope"} {
		rec := get(t, h, p)
		if rec.Code != 404 || !strings.Contains(rec.Body.String(), `content="noindex"`) || !strings.Contains(rec.Body.String(), "<div>app</div>") {
			t.Errorf("%s: %d\n%s", p, rec.Code, rec.Body)
		}
	}
	for _, p := range []string{"/", "/carte", "/a-propos"} {
		if rec := get(t, h, p); rec.Code != 200 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if body := get(t, h, "/").Body.String(); !strings.Contains(body, `"@type":"Dataset"`) {
		t.Errorf("home without JSON-LD:\n%s", body)
	}
}

func TestSitemapAndRobots(t *testing.T) {
	h := seoServer()
	rec := get(t, h, "/sitemap.xml")
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "<loc>http://example.com/station/158</loc>") {
		t.Errorf("sitemap: %d\n%s", rec.Code, rec.Body)
	}
	rec = get(t, h, "/robots.txt")
	if !strings.Contains(rec.Body.String(), "Sitemap: http://example.com/sitemap.xml") || !strings.Contains(rec.Body.String(), "Disallow: /admin") || strings.Contains(rec.Body.String(), "/api/") {
		t.Errorf("robots:\n%s", rec.Body)
	}
}

func TestTitleCase(t *testing.T) {
	for in, want := range map[string]string{
		"RUE DU POIDS DE L'HUILE": "Rue du Poids de l'Huile",
		"ALSACE-LORRAINE - POMME": "Alsace-Lorraine - Pomme",
		"DE GAULLE":               "De Gaulle",
		"URSS - MARAN":            "URSS - Maran",
		"BELIN - CNES":            "Belin - CNES",
		"FACE AU 5 RUE RENE":      "Face au 5 Rue Rene",
	} {
		if got := TitleCase(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestExtraRootFiles(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "site"), 0o755)
	os.WriteFile(filepath.Join(dir, "site", "google123.html"), []byte("google-site-verification: google123.html"), 0o644)
	s := testServer()
	s.Site = fstest.MapFS{"index.html": {Data: []byte(testShell)}}
	s.DataDir = dir
	h := s.Handler()
	if rec := get(t, h, "/google123.html"); rec.Code != 200 || !strings.Contains(rec.Body.String(), "google123") {
		t.Errorf("extra file: %d %s", rec.Code, rec.Body)
	}
	for _, p := range []string{"/other.html", "/site/google123.html", "/../velouse.db"} {
		if rec := get(t, h, p); rec.Code == 200 { // 404, or 307 to the cleaned path
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
}

func TestTechnicalStationsHidden(t *testing.T) {
	h := seoServer()
	if body := get(t, h, "/api/stations").Body.String(); strings.Contains(body, `"9004"`) {
		t.Errorf("nameless station listed: %s", body)
	}
	if body := get(t, h, "/sitemap.xml").Body.String(); strings.Contains(body, "/station/9004") {
		t.Errorf("nameless station in sitemap")
	}
	if rec := get(t, h, "/station/9004"); rec.Code != 404 {
		t.Errorf("nameless station page: %d", rec.Code)
	}
}
