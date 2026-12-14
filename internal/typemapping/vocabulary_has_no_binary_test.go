package typemapping_test

import (
	"testing"

	"tei/internal/typemapping"
)

// The table calls every std.binary and std.time pair `unrepresented` with this
// note: "the closed storage vocabulary has no binary type" / "... has no
// time-of-day type". That claim rests on the vocabulary having exactly eight
// names and none of them being a binary or a time-of-day type.
//
// Measured (see the design record §7.21): PostgreSQL 17.12 DOES hold bytes and a
// time of day in real bytea and time columns — a bytea column kept 6 bytes
// including NUL and 0xff, and a time column kept 12:34:56 and
// 23:59:59.999999. So `unrepresented` is a limit of TEI's vocabulary, not of the
// provider; this test keeps the vocabulary from quietly gaining or losing a name
// without the table being revisited.
func TestTheStorageVocabularyHasNoBinaryOrTimeType(t *testing.T) {
	table := typemapping.Correspondence()

	if len(table.StorageTypes) != 8 {
		t.Fatalf("the storage vocabulary has %d names; §7.15 and §7.21 say 8", len(table.StorageTypes))
	}

	var names []string
	for _, storage := range table.StorageTypes {
		names = append(names, string(storage))
	}
	t.Logf("the closed storage vocabulary: %v", names)

	// None of the eight is a binary or a time-of-day type.
	for _, storage := range table.StorageTypes {
		switch string(storage) {
		case "binary", "bytea", "bytes", "blob":
			t.Fatalf("the vocabulary gained a binary type (%q); the unrepresented rows for std.binary must be re-measured", storage)
		case "time", "time-of-day", "timetz":
			t.Fatalf("the vocabulary gained a time-of-day type (%q); the unrepresented rows for std.time must be re-measured", storage)
		}
	}

	// Every std.binary and std.time pair is `unrepresented`, which is what the
	// note claims.
	for _, pair := range table.Pairs {
		if pair.StdType != typemapping.StdBinary && pair.StdType != typemapping.StdTime {
			continue
		}
		if pair.Meaning != typemapping.MeaningUnrepresented {
			t.Errorf("%s × %s is %q; the vocabulary has no such type, so it must stay unrepresented",
				pair.StdType, pair.Storage, pair.Meaning)
		}
	}
}
