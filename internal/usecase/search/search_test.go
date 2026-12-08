package search

import (
	"testing"

	"github.com/harzoglups/velouse/internal/domain"
)

func idx() *Index {
	return NewIndex([]domain.Place{
		{Name: "Toulouse-Saint-Agne", Kind: "transit", Lat: 43.579, Lon: 1.45},
		{Name: "Chemin Saint-Agne", Kind: "street"},
		{Name: "Chemin Saint-Agne", Kind: "street"},
		{Name: "Saint-Agne", Kind: "neighbourhood"},
		{Name: "Hôpital Rangueil", Kind: "hospital"},
		{Name: "Université Paul Sabatier", Kind: "transit"},
		{Name: "Avenue de Rangueil", Kind: "street"},
	})
}

func names(rs []Result) []string {
	var out []string
	for _, r := range rs {
		out = append(out, r.Name)
	}
	return out
}

func TestWords(t *testing.T) {
	got := domain.Words("  Hôpital  Saint-Agne (CHU)")
	want := []string{"hopital", "saint", "agne", "chu"}
	if len(got) != len(want) {
		t.Fatalf("%v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%v", got)
		}
	}
}

func TestSearchRankingAndKeywords(t *testing.T) {
	ix := idx()
	r := ix.Search("gare saint agne", 5)
	if len(r) != 1 || r[0].Name != "Toulouse-Saint-Agne" || r[0].Category != "Gare, métro, tram" {
		t.Fatalf("gare saint agne: %v", names(r))
	}
	r = ix.Search("st agn", 5)
	if len(r) != 3 || r[0].Name != "Toulouse-Saint-Agne" || r[2].Name != "Chemin Saint-Agne" {
		t.Errorf("st agn (transit first, street last, street once): %v", names(r))
	}
	if r := ix.Search("hopital", 5); len(r) != 1 || r[0].Name != "Hôpital Rangueil" {
		t.Errorf("accents: %v", names(r))
	}
	if r := ix.Search("gare", 5); len(r) != 0 {
		t.Errorf("keyword alone must not match everything: %v", names(r))
	}
	if r := ix.Search("rangueil", 1); len(r) != 1 || r[0].Name != "Hôpital Rangueil" {
		t.Errorf("limit/priority: %v", names(r))
	}
	if r := ix.Search("  ", 5); r != nil {
		t.Error("empty query")
	}
}
