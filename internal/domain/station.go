// Package domain holds the core business types. It has no I/O and no
// dependency outside the standard library.
package domain

import "time"

// StationID is the operator's station identifier (e.g. "158").
type StationID string

// Station is the static description of a docking station.
type Station struct {
	ID       StationID
	Name     string
	Address  string
	Lat      float64
	Lon      float64
	Capacity int
	Bonus    bool
	Overflow bool
}

// Status is the state of one station at one instant.
type Status struct {
	Mech      int // mechanical bikes available
	Elec      int // electric bikes available
	Docks     int // free docks
	Disabled  int // bikes present but out of service
	Installed bool
	Renting   bool
	Returning bool
	Connected bool
}

// Bikes returns the number of available bikes of any type.
func (s Status) Bikes() int { return s.Mech + s.Elec }

// Status flag bits. The layout is shared with the per-minute series format
// documented in docs/DATA.md.
const (
	FlagInstalled uint8 = 1 << 0
	FlagRenting   uint8 = 1 << 1
	FlagReturning uint8 = 1 << 2
	FlagConnected uint8 = 1 << 3
	FlagUnknown   uint8 = 1 << 7
)

// Flags packs the boolean fields of s.
func (s Status) Flags() uint8 {
	var f uint8
	if s.Installed {
		f |= FlagInstalled
	}
	if s.Renting {
		f |= FlagRenting
	}
	if s.Returning {
		f |= FlagReturning
	}
	if s.Connected {
		f |= FlagConnected
	}
	return f
}

// WithFlags returns s with its boolean fields set from f.
func (s Status) WithFlags(f uint8) Status {
	s.Installed = f&FlagInstalled != 0
	s.Renting = f&FlagRenting != 0
	s.Returning = f&FlagReturning != 0
	s.Connected = f&FlagConnected != 0
	return s
}

// Snapshot is the state of the whole network at one instant.
type Snapshot struct {
	FetchedAt     time.Time // when we received it
	SourceUpdated time.Time // feed's own last_updated (informative only)
	Stations      map[StationID]Status
}

// Changes returns the statuses of cur that are new or differ from prev.
// Stations missing from cur are ignored: absence is not a state change.
func Changes(prev, cur map[StationID]Status) map[StationID]Status {
	out := make(map[StationID]Status)
	for id, s := range cur {
		if p, ok := prev[id]; !ok || p != s {
			out[id] = s
		}
	}
	return out
}
