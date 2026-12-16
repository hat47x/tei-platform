package schematosemantic

import (
	"testing"

	"tei/internal/database/persistence"
)

// TestTheCoverageReaderDoesNotAdoptAZoneLessMomentType is the coverage half of
// the #8981 decision. The reverse lookup is read from a real catalog's physical
// type name, so this test asks the same reader the coverage path asks: a type
// that carries a zone describes a moment, and a wall clock without a zone is not
// adopted as one (the zone would have to be guessed).
func TestTheCoverageReaderDoesNotAdoptAZoneLessMomentType(t *testing.T) {
	withZone := []string{"pg_catalog.timestamptz", "timestamptz", "timestamp with time zone"}
	for _, name := range withZone {
		storage, ok := storageForPhysicalType(name)
		if !ok || storage != persistence.StorageDateTimeTZ {
			t.Fatalf("%q is %v (ok=%v); a type that carries a zone describes a moment", name, storage, ok)
		}
	}

	zoneLess := []string{"pg_catalog.timestamp", "timestamp", "timestamp without time zone", "datetime"}
	for _, name := range zoneLess {
		storage, ok := storageForPhysicalType(name)
		if ok && storage == persistence.StorageDateTimeTZ {
			t.Fatalf("%q was adopted as a moment; its zone would have to be guessed", name)
		}
	}
}
