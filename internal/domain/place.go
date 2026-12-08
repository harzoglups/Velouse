package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// Place is a named location (street, transit stop, point of interest).
type Place struct {
	Name string  `json:"n"`
	Kind string  `json:"k"`
	Lat  float64 `json:"a"`
	Lon  float64 `json:"o"`
}

// Words normalises a text for search: lower case, accents removed,
// split on anything that is not a letter or a digit.
func Words(s string) []string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r): // combining accent
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Fields(b.String())
}
