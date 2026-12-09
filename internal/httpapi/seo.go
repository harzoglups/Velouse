package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"unicode"

	"github.com/harzoglups/velouse/internal/domain"
	"github.com/harzoglups/velouse/internal/usecase/stats"
)

// Search engine support: every page served by the SPA gets its own title,
// description, canonical URL and a short text readable without JavaScript
// (removed by the app on start). Unknown pages answer 404.

const siteName = "Velouse"

// pageMeta describes one page for crawlers and link previews.
type pageMeta struct {
	Title       string
	Description string
	Path        string // canonical path
	Body        string // HTML shown before the app starts
	JSONLD      []any
	NotFound    bool
}

var (
	titleRe = regexp.MustCompile(`<title>[^<]*</title>`)
	descRe  = regexp.MustCompile(`<meta name="description" content="[^"]*"\s*/?>`)
)

const seoSlot = `<div id="seo"></div>`

// baseURL is the public origin of the request (behind the reverse proxy: X-Forwarded-Proto).
func baseURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// renderPage injects m into the SPA shell.
func renderPage(shell []byte, m pageMeta, base string) []byte {
	e := html.EscapeString
	url := base + m.Path
	var head strings.Builder
	fmt.Fprintf(&head, "<title>%s</title>\n", e(m.Title))
	if m.NotFound {
		head.WriteString(`		<meta name="robots" content="noindex" />` + "\n")
	} else {
		fmt.Fprintf(&head, "\t\t<link rel=\"canonical\" href=\"%s\" />\n", e(url))
	}
	for _, kv := range [][2]string{
		{"og:type", "website"},
		{"og:site_name", siteName},
		{"og:locale", "fr_FR"},
		{"og:title", m.Title},
		{"og:description", m.Description},
		{"og:url", url},
		{"og:image", base + "/og.png"},
		{"og:image:width", "1200"},
		{"og:image:height", "630"},
		{"og:image:alt", "Velouse : heatmap des chances de trouver un vélo à une station VélôToulouse, par jour et par heure"},
	} {
		fmt.Fprintf(&head, "\t\t<meta property=\"%s\" content=\"%s\" />\n", kv[0], e(kv[1]))
	}
	head.WriteString("\t\t<meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
	for _, ld := range m.JSONLD {
		b, _ := json.Marshal(ld) // escapes <, > and &: safe inside <script>
		fmt.Fprintf(&head, "\t\t<script type=\"application/ld+json\">%s</script>\n", b)
	}

	out := titleRe.ReplaceAllLiteral(shell, []byte(strings.TrimRight(head.String(), "\n")))
	out = descRe.ReplaceAllLiteral(out, fmt.Appendf(nil, `<meta name="description" content="%s" />`, e(m.Description)))
	body := `<div id="seo" style="max-width:40rem;margin:2rem auto;padding:0 1rem;font-family:system-ui,sans-serif;line-height:1.5">` +
		m.Body +
		`<p><a href="/">Calculer mon trajet</a> · <a href="/carte">Carte des stations</a> · <a href="/a-propos">À propos</a></p></div>`
	return []byte(strings.Replace(string(out), seoSlot, body, 1))
}

const defaultDescription = "Quelles sont mes chances de trouver un vélo ou une place à ma station VélôToulouse ? " +
	"Statistiques par station, créneau horaire, jour et mois."

// pageFor returns the description of the page at path.
func (s *Server) pageFor(ctx context.Context, path, base string) pageMeta {
	switch path {
	case "/":
		return pageMeta{
			Title:       "Velouse — vais-je trouver un VélôToulouse et une place ?",
			Description: defaultDescription,
			Path:        "/",
			Body: `<h1>Vais-je trouver un vélo… et une place ?</h1>` +
				`<p>Velouse calcule, à partir de l'historique des stations VélôToulouse relevé chaque minute, ` +
				`la probabilité de trouver un vélo à votre station de départ et une place libre à votre station d'arrivée, ` +
				`selon l'heure, le jour de la semaine et la période.</p>`,
			JSONLD: s.siteJSONLD(base),
		}
	case "/carte":
		return pageMeta{
			Title:       "Carte des stations VélôToulouse — Velouse",
			Description: "Carte des 466 stations VélôToulouse avec leur état en temps réel : vélos mécaniques, vélos électriques et places libres.",
			Path:        "/carte",
			Body:        `<h1>Carte des stations VélôToulouse</h1><p>Vélos et places disponibles en temps réel à chaque station.</p>`,
		}
	case "/a-propos":
		return pageMeta{
			Title:       "À propos — Velouse",
			Description: "Comment Velouse calcule la disponibilité des VélôToulouse : sources des données, méthode, licences et respect de la vie privée.",
			Path:        "/a-propos",
			Body:        `<h1>À propos de Velouse</h1><p>Site libre et gratuit, non affilié à Tisséo, Toulouse Métropole ou JCDecaux.</p>`,
		}
	}
	if id, ok := strings.CutPrefix(path, "/station/"); ok && stationIDRe.MatchString(id) && s.StationsRepo != nil {
		if m, ok := s.stationPage(ctx, domain.StationID(id)); ok {
			return m
		}
	}
	return pageMeta{
		Title:       "Page introuvable — Velouse",
		Description: defaultDescription,
		Path:        path,
		Body:        `<h1>Page introuvable</h1>`,
		NotFound:    true,
	}
}

func (s *Server) siteJSONLD(base string) []any {
	return []any{
		map[string]any{
			"@context":    "https://schema.org",
			"@type":       "WebSite",
			"name":        siteName,
			"url":         base + "/",
			"inLanguage":  "fr",
			"description": defaultDescription,
		},
		map[string]any{
			"@context":            "https://schema.org",
			"@type":               "Dataset",
			"name":                "Disponibilité historique des stations VélôToulouse",
			"description":         "Taux de disponibilité des vélos et des places des stations VélôToulouse (Toulouse), par créneau horaire, jour de la semaine et mois, calculés à partir de relevés minute par minute du flux GBFS depuis 2023.",
			"url":                 base + "/",
			"license":             "https://opendatacommons.org/licenses/odbl/1-0/",
			"isAccessibleForFree": true,
			"inLanguage":          "fr",
			"temporalCoverage":    "2023-08/..",
			"spatialCoverage":     map[string]any{"@type": "Place", "name": "Toulouse, France"},
			"creator":             map[string]any{"@type": "Organization", "name": siteName, "url": base + "/"},
			"keywords":            []string{"VélôToulouse", "vélo en libre-service", "Toulouse", "GBFS", "disponibilité"},
		},
	}
}

// stationSummary holds the key figures of a station (weekdays, 7 h–20 h, last 12 months).
type stationSummary struct {
	Bikes, Docks float64
	OK           bool
}

type summaryCache struct {
	mu   sync.Mutex
	day  string
	byID map[domain.StationID]stationSummary
}

func (s *Server) summary(ctx context.Context, id domain.StationID) stationSummary {
	if s.Stats == nil {
		return stationSummary{}
	}
	today := s.Now().In(s.Loc).Format("2006-01-02")
	c := &s.summaries
	c.mu.Lock()
	if c.day != today {
		c.day, c.byID = today, map[domain.StationID]stationSummary{}
	}
	if v, ok := c.byID[id]; ok {
		c.mu.Unlock()
		return v
	}
	c.mu.Unlock()

	f, _, err := s.filter(nil, "1-5")
	if err != nil {
		return stationSummary{}
	}
	w := stats.Window{Start: 7 * 60, End: 20 * 60, Slot: 13 * 60}
	share := func(mode stats.Mode) (float64, bool) {
		_, slots, err := s.Stats.Availability(ctx, []domain.StationID{id}, mode, f, w)
		if err != nil || len(slots) == 0 {
			return 0, false
		}
		return slots[0].GroupOK.Value()
	}
	var v stationSummary
	var ok1, ok2 bool
	v.Bikes, ok1 = share(stats.Bikes)
	v.Docks, ok2 = share(stats.Docks)
	v.OK = ok1 && ok2
	if ctx.Err() != nil {
		return v // interrupted: do not cache
	}
	c.mu.Lock()
	if c.day == today {
		c.byID[id] = v
	}
	c.mu.Unlock()
	return v
}

func (s *Server) stationPage(ctx context.Context, id domain.StationID) (pageMeta, bool) {
	list, err := s.StationsRepo.Stations(ctx)
	if err != nil {
		s.Log.Error("seo stations", "err", err)
		return pageMeta{}, false
	}
	var st *domain.Station
	for i := range list {
		if list[i].ID == id {
			st = &list[i]
			break
		}
	}
	if st == nil {
		return pageMeta{}, false
	}
	e := html.EscapeString
	name := TitleCase(st.Name)
	where := fmt.Sprintf("%d places", st.Capacity)
	if st.Address != "" {
		where = TitleCase(st.Address) + ", " + where
	}
	m := pageMeta{
		Title: name + " : vélos et places VélôToulouse — Velouse",
		Path:  "/station/" + string(id),
	}
	body := fmt.Sprintf(`<h1>Station VélôToulouse %s</h1><p>Station n° %s — %s.</p>`, e(name), e(string(id)), e(where))
	m.Description = fmt.Sprintf("Station VélôToulouse %s (%s)", name, where)
	if v := s.summary(ctx, id); v.OK {
		figures := fmt.Sprintf("en semaine de 7 h à 20 h, un vélo est disponible %s du temps et une place libre %s du temps",
			percent(v.Bikes), percent(v.Docks))
		body += "<p>Sur les douze derniers mois, " + e(figures) + ".</p>"
		m.Description += " : " + figures + "."
	} else {
		m.Description += " : chances de trouver un vélo ou une place par heure, jour et mois."
	}
	m.Body = body + `<p>Probabilité de trouver un vélo ou une place par créneau horaire, jour de la semaine et mois.</p>`
	return m, true
}

func percent(v float64) string { return fmt.Sprintf("%d %%", int(v*100+0.5)) }

// lowerWords stay in lower case inside a name (French articles and prepositions).
var lowerWords = map[string]bool{
	"de": true, "du": true, "des": true, "la": true, "le": true, "les": true, "l": true, "d": true,
	"et": true, "au": true, "aux": true, "à": true, "en": true, "sur": true, "sous": true,
}

// acronyms stay in upper case (keep in sync with web/src/lib/text.ts).
var acronyms = map[string]bool{
	"urss": true, "cnes": true, "onera": true, "inp": true, "laas": true, "cgb": true, "sncf": true,
	"cnrs": true, "chu": true, "insa": true, "enac": true, "isae": true, "iut": true, "ups": true,
	"enseeiht": true, "ensiacet": true, "ensat": true, "mjc": true, "edf": true, "zi": true, "za": true,
	"zac": true, "rd": true, "rn": true,
}

// TitleCase turns "RUE DU POIDS DE L'HUILE" into "Rue du Poids de l'Huile".
func TitleCase(s string) string {
	var b strings.Builder
	word := []rune{}
	first := true
	flush := func() {
		if len(word) == 0 {
			return
		}
		w := strings.ToLower(string(word))
		if acronyms[w] {
			w = strings.ToUpper(w)
		} else if first || !lowerWords[w] {
			r := []rune(w)
			r[0] = unicode.ToUpper(r[0])
			w = string(r)
		}
		b.WriteString(w)
		word, first = word[:0], false
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			word = append(word, r)
			continue
		}
		flush()
		b.WriteRune(r)
	}
	flush()
	return b.String()
}

// sitemap lists the indexable pages.
func (s *Server) sitemap(w http.ResponseWriter, r *http.Request) {
	base := baseURL(r)
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	add := func(path string) {
		fmt.Fprintf(&b, "<url><loc>%s</loc></url>\n", html.EscapeString(base+path))
	}
	add("/")
	add("/carte")
	add("/a-propos")
	if s.StationsRepo != nil {
		list, err := s.StationsRepo.Stations(r.Context())
		if err != nil {
			s.fail(w, err)
			return
		}
		for _, st := range list {
			add("/station/" + string(st.ID))
		}
	}
	b.WriteString("</urlset>\n")
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write([]byte(b.String()))
}

// robots keeps /api/ open: Google renders the pages and the app needs the API
// to show their content.
func robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	fmt.Fprintf(w, "User-agent: *\nDisallow: /admin\nDisallow: /tiles/\n\nSitemap: %s/sitemap.xml\n", baseURL(r))
}
