// Package placesfile loads the place index built by tools/placesindex.
package placesfile

import (
	"encoding/json"
	"os"

	"github.com/harzoglups/velouse/internal/domain"
)

// Load reads a places.json file.
func Load(path string) ([]domain.Place, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var places []domain.Place
	return places, json.Unmarshal(b, &places)
}
