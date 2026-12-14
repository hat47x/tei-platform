package typemapping_test

import (
	"testing"

	"tei/internal/typemapping"
)

// PostgreSQL has two JSON column types, and they do not return the same
// document. Measured on 17.12:
//
//	'{"b":1,"a":2}'::json  -> {"b":1,"a":2}   (tex as written)
//	'{"a":1,"a":2}'::json  -> {"a":1,"a":2}   (duplicate keys kept)
//	'{"b":1,"a":2}'::jsonb -> {"a": 2, "b": 1} (keys reordered)
//	'{"a":1,"a":2}'::jsonb -> {"a": 2}         (duplicate keys dropped)
//
// So `std.json` stored in a JSON column is NOT exact: which physical type the
// provider picked decides whether the document comes back as written, and the
// declaration does not say which one it will pick. The table used to answer
// `exact`, which made the projection claim a preservation the column may not
// perform. The label is now `declared-convention`, and this file pins it.
func TestAJSONColumnIsNotAnExactDocument(t *testing.T) {
	for _, std := range []typemapping.StdType{typemapping.StdJSON} {
		pair, ok := typemapping.PairFor(std, "json")
		if !ok {
			t.Fatalf("%s/json has no answer", std)
		}
		if pair.Meaning == typemapping.MeaningExact {
			t.Fatalf("%s/json is %s; a jsonb column reorders keys and drops duplicates", std, pair.Meaning)
		}
		if pair.Meaning != typemapping.MeaningDeclaredConvention {
			t.Fatalf("%s/json is %q, want declared-convention", std, pair.Meaning)
		}
		if pair.Note == "" {
			t.Fatalf("%s/json is a convention without saying which", std)
		}
		// The note names both physical types, because the difference between
		// them is the whole reason the pair is not exact.
		for _, want := range []string{"json", "jsonb"} {
			if !containsText(pair.Note, want) {
				t.Errorf("the note does not name %q: %s", want, pair.Note)
			}
		}
	}
}

// TestBothJSONPhysicalTypesStillProjectToJSON keeps the reverse direction
// honest: the two physical types are different documents but the same meaning
// kind, so both still describe `std.json`. The classification's note carries the
// difference; the reverse table must not drop one of them.
func TestBothJSONPhysicalTypesStillProjectToJSON(t *testing.T) {
	for _, name := range []string{"json", "jsonb"} {
		std, ok := typemapping.SemanticTypeForPhysicalType(name)
		if !ok || std != typemapping.StdJSON {
			t.Fatalf("%q projects to %q (ok=%t), want std.json", name, std, ok)
		}
	}
	// Both realise the same storage type, because both are JSON columns. The
	// table does not invent a second storage type for the difference.
	for _, name := range []string{"json", "jsonb"} {
		storage, ok := typemapping.StorageForPhysicalType(name)
		if !ok || storage != "json" {
			t.Fatalf("%q answers storage %q (ok=%t), want json", name, storage, ok)
		}
	}
}

func containsText(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
