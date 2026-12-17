package typemapping_test

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/typemapping"
)

// TestAZoneLessTypeIsNotAdoptedAsAMoment pins the #8981 decision: a moment is an
// instant, so only the physical types that CARRY a zone describe one. The
// zone-less spellings hold a wall clock whose zone the column does not keep, and
// adopting them would have the product guess the zone - which the moment
// canonical form refuses.
func TestAZoneLessTypeIsNotAdoptedAsAMoment(t *testing.T) {
	withZone := []string{"timestamptz", "timestamp with time zone"}
	for _, name := range withZone {
		storage, ok := typemapping.StorageForPhysicalType(name)
		if !ok || storage != persistence.StorageDateTimeTZ {
			t.Fatalf("%q is %v (ok=%v); a type that carries a zone describes a moment", name, storage, ok)
		}
	}

	zoneLess := []string{"timestamp", "timestamp without time zone", "datetime"}
	for _, name := range zoneLess {
		storage, ok := typemapping.StorageForPhysicalType(name)
		if ok && storage == persistence.StorageDateTimeTZ {
			t.Fatalf("%q was adopted as a moment; its zone would have to be guessed", name)
		}
	}
}
