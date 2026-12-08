// Package search finds places by name as the user types.
package search

import (
	"math"
	"sort"
	"strings"

	"github.com/harzoglups/velouse/internal/domain"
)

// category groups place kinds: display label, ranking priority (lower first)
// and hidden keywords (typing "gare" finds transit stops named without it).
type category struct {
	label    string
	priority int
	keywords string
}

var categories = map[string]category{
	"transit":       {"Gare, métro, tram", 0, "gare station arret metro tram train sncf"},
	"university":    {"Université", 1, "universite fac faculte campus"},
	"college":       {"Enseignement supérieur", 1, "fac faculte ecole campus"},
	"hospital":      {"Hôpital", 1, "hopital chu"},
	"clinic":        {"Clinique", 2, "clinique"},
	"industrial":    {"Site d’activité", 2, "zone entreprise usine site"},
	"office":        {"Bureaux", 2, "bureau entreprise"},
	"company":       {"Entreprise", 2, "entreprise"},
	"townhall":      {"Mairie", 2, "mairie"},
	"stadium":       {"Stade", 2, "stade"},
	"museum":        {"Musée", 2, "musee"},
	"theatre":       {"Théâtre", 2, "theatre"},
	"cinema":        {"Cinéma", 2, "cinema"},
	"park":          {"Parc", 2, "parc jardin"},
	"garden":        {"Jardin", 2, "jardin parc"},
	"mall":          {"Centre commercial", 2, "centre commercial"},
	"attraction":    {"Lieu touristique", 2, ""},
	"neighbourhood": {"Quartier", 3, "quartier"},
	"street":        {"Rue", 4, ""},
	"pedestrian":    {"Place", 3, "place"},
}

func categoryOf(kind string) category {
	if c, ok := categories[kind]; ok {
		return c
	}
	return category{label: "Lieu", priority: 3}
}

// Result is a place matching a query.
type Result struct {
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Category string  `json:"category"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
}

type entry struct {
	place    domain.Place
	words    []string // name words then hidden keywords
	nameLen  int      // number of name words
	priority int
}

// Index is an in-memory place index. It is immutable and safe for concurrent use.
type Index struct {
	entries []entry
}

// NewIndex builds an index.
func NewIndex(places []domain.Place) *Index {
	ix := &Index{entries: make([]entry, 0, len(places))}
	for _, p := range places {
		c := categoryOf(p.Kind)
		w := domain.Words(p.Name)
		ix.entries = append(ix.entries, entry{
			place:    p,
			words:    append(w, strings.Fields(c.keywords)...),
			nameLen:  len(w),
			priority: c.priority,
		})
	}
	return ix
}

// Len returns the number of indexed places.
func (ix *Index) Len() int { return len(ix.entries) }

var synonyms = map[string]string{"st": "saint", "ste": "sainte", "av": "avenue", "bd": "boulevard", "pl": "place"}

// Search returns up to limit places whose words start with every query word.
func (ix *Index) Search(query string, limit int) []Result {
	qw := domain.Words(query)
	if len(qw) == 0 || limit <= 0 {
		return nil
	}
	for i, w := range qw {
		if s, ok := synonyms[w]; ok {
			qw[i] = s
		}
	}
	type hit struct {
		e     *entry
		score float64
	}
	var hits []hit
	for i := range ix.entries {
		e := &ix.entries[i]
		score, ok := match(e, qw)
		if ok {
			hits = append(hits, hit{e, score})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].score != hits[j].score {
			return hits[i].score < hits[j].score
		}
		return hits[i].e.place.Name < hits[j].e.place.Name
	})
	out := make([]Result, 0, min(limit, len(hits)))
	seen := map[string]bool{}
	for _, h := range hits {
		p := h.e.place
		key := p.Name + "|" + p.Kind
		if seen[key] && p.Kind == "street" { // same street in several places: show once
			continue
		}
		seen[key] = true
		out = append(out, Result{Name: p.Name, Kind: p.Kind, Category: categoryOf(p.Kind).label, Lat: p.Lat, Lon: p.Lon})
		if len(out) == limit {
			break
		}
	}
	return out
}

// match reports whether every query word prefixes a word of the entry and
// scores the match (lower is better).
func match(e *entry, qw []string) (float64, bool) {
	nameHits := 0
	firstWordHit := false
	for _, q := range qw {
		found := false
		for i, w := range e.words {
			if strings.HasPrefix(w, q) {
				found = true
				if i < e.nameLen {
					nameHits++
					if i == 0 {
						firstWordHit = true
					}
				}
				break
			}
		}
		if !found {
			return 0, false
		}
	}
	if nameHits == 0 {
		return 0, false // keywords alone ("gare") would list every station
	}
	score := float64(e.priority) * 10
	if !firstWordHit {
		score += 3
	}
	score += math.Min(float64(e.nameLen-nameHits), 6) * 0.5 // prefer names close to the query
	return score, true
}
