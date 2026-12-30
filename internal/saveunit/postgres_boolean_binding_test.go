package saveunit

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// TestAPostgresBooleanColumnIsBoundAsABool pins the write half of a truth: the
// save unit's binder must hand PostgreSQL a Go bool, and the spellings the
// canonical form settles (t/true/1, f/false/0) must all reach that same value.
//
// Before this case existed a boolean column fell into the binder's default
// branch, which reported a KNOWN storage type as "unknown" and refused the
// write.
func TestAPostgresBooleanColumnIsBoundAsABool(t *testing.T) {
	column := persistence.ColumnMapping{
		Attribute:   core.MustCanonicalID("school.enrollment.is_active"),
		Column:      "is_active",
		Storage:     persistence.StorageBoolean,
		Nullability: persistence.Required,
	}

	trueSpellings := []string{"true", "t", "1", "TRUE"}
	for _, text := range trueSpellings {
		bound, err := postgresValue(column, text)
		if err != nil {
			t.Fatalf("%q was refused: %v", text, err)
		}
		if value, ok := bound.(bool); !ok || !value {
			t.Fatalf("%q bound as %#v, want the bool true", text, bound)
		}
	}

	falseSpellings := []string{"false", "f", "0", "FALSE"}
	for _, text := range falseSpellings {
		bound, err := postgresValue(column, text)
		if err != nil {
			t.Fatalf("%q was refused: %v", text, err)
		}
		if value, ok := bound.(bool); !ok || value {
			t.Fatalf("%q bound as %#v, want the bool false", text, bound)
		}
	}

	// A text that is not a truth is refused, and the refusal names the value.
	if _, err := postgresValue(column, "yes please"); err == nil {
		t.Fatalf("a non-truth was bound as a boolean")
	}
}
