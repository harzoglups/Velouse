package domain

import "testing"

func TestChanges(t *testing.T) {
	a := Status{Mech: 3, Elec: 1, Docks: 10, Installed: true, Renting: true, Returning: true, Connected: true}
	b := a
	b.Mech = 2

	prev := map[StationID]Status{"1": a, "2": a, "3": a}
	cur := map[StationID]Status{"1": a, "2": b, "4": a} // 3 missing, 4 new

	got := Changes(prev, cur)
	if len(got) != 2 {
		t.Fatalf("want 2 changes, got %d: %v", len(got), got)
	}
	if got["2"] != b {
		t.Errorf("station 2: want %v, got %v", b, got["2"])
	}
	if _, ok := got["4"]; !ok {
		t.Error("station 4 (new) should be reported")
	}
	if _, ok := got["3"]; ok {
		t.Error("station 3 (missing) must not be reported")
	}
}

func TestChangesFromEmpty(t *testing.T) {
	cur := map[StationID]Status{"1": {}, "2": {}}
	if got := Changes(nil, cur); len(got) != 2 {
		t.Fatalf("want all stations on first snapshot, got %d", len(got))
	}
}

func TestFlagsRoundTrip(t *testing.T) {
	for f := uint8(0); f < 16; f++ {
		s := Status{}.WithFlags(f)
		if s.Flags() != f {
			t.Errorf("flags %04b: round trip gave %04b", f, s.Flags())
		}
	}
}

func TestBikes(t *testing.T) {
	if got := (Status{Mech: 3, Elec: 2}).Bikes(); got != 5 {
		t.Errorf("want 5, got %d", got)
	}
}
