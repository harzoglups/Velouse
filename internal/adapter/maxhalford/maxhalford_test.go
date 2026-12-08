package maxhalford

import "testing"

func TestStationID(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		id, name *string
		want     string
	}{
		{str("158"), str("00158 - URSS - MARAN"), "158"},
		{nil, str("00158 - URSS - MARAN"), "158"},
		{str(""), str("04002 - LABÈGE INNOPOLE GARE"), "4002"},
		{nil, str("no number"), ""},
		{nil, nil, ""},
	}
	for _, c := range cases {
		if got := StationID(c.id, c.name); string(got) != c.want {
			t.Errorf("StationID(%v, %v) = %q, want %q", c.id, c.name, got, c.want)
		}
	}
}
