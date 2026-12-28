package application

import (
	"fmt"
	"time"
	_ "time/tzdata" // the same names must resolve on a machine without a zone database
)

// LoadTimeZone resolves the IANA name an application declares with `time-zone`.
func LoadTimeZone(name string) (*time.Location, error) {
	if name == "Local" {
		return nil, fmt.Errorf("time-zone Local depends on the machine; name an IANA zone such as Asia/Tokyo")
	}
	return time.LoadLocation(name)
}

// InstantIn turns a wall clock without an offset, as a datetime-local input
// writes it, into the RFC3339 instant it names in zone. Any other value is
// returned as it is. A time the zone skips or repeats is refused, not guessed.
func InstantIn(zone, value string) (string, error) {
	wall, err := time.Parse("2006-01-02T15:04", value)
	if err != nil {
		if wall, err = time.Parse("2006-01-02T15:04:05", value); err != nil {
			return value, nil
		}
	}
	location, err := LoadTimeZone(zone)
	if err != nil {
		return "", err
	}
	var found []time.Time
	for _, near := range []time.Time{wall.Add(-24 * time.Hour), wall.Add(24 * time.Hour)} {
		_, offset := near.In(location).Zone()
		instant := wall.Add(-time.Duration(offset) * time.Second)
		if _, back := instant.In(location).Zone(); back == offset && (len(found) == 0 || !found[0].Equal(instant)) {
			found = append(found, instant)
		}
	}
	switch len(found) {
	case 0:
		return "", fmt.Errorf("%sは%sに存在しない時刻です", value, zone)
	case 1:
		return found[0].Format(time.RFC3339Nano), nil
	default:
		return "", fmt.Errorf("%sは%sに2回あり、どちらの時刻か決められません", value, zone)
	}
}
