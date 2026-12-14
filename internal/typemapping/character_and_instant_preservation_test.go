package typemapping_test

import (
	"testing"

	"tei/internal/typemapping"
)

// A blank-padded character column is not a text column. Measured on
// PostgreSQL 17.12:
//
//	char(10) with 'ab  ' reads back 'ab' with length 2 (the trailing blanks are
//	stripped), while text and varchar keep them (length 4).
//
// The reverse table used to map `char` and `bpchar` to the `text` storage type,
// so a char column projected as `std.text` claimed a preservation the column had
// already performed differently: the value that comes back is not the value that
// was written. The two physical types now describe `std.text` without naming a
// storage, which is the same shape `bytea` and `money` use.
//
// `varchar` is a different case and stays exact-spelling: it keeps the blanks,
// and the earlier measurement of varchar(255) refusing a value over its width
// (rather than truncating it) is what its `declared-convention` note records.
func TestABlankPaddedCharColumnIsNotATextStorage(t *testing.T) {
	for _, name := range []string{"char", "bpchar"} {
		// The column still describes text: a reader learns what the column is.
		std, ok := typemapping.SemanticTypeForPhysicalType(name)
		if !ok || std != typemapping.StdText {
			t.Fatalf("%q projects to %q (ok=%t), want std.text", name, std, ok)
		}
		// It names no storage type, because none carries the blank padding.
		if storage, ok := typemapping.StorageForPhysicalType(name); ok {
			t.Fatalf("%q answers storage %q; the blank padding is not carried by any storage type", name, storage)
		}
	}
	// The text-preserving spellings still hold a storage type, so this is not a
	// blanket refusal of character columns. `citext` is NOT one of them: it
	// keeps the text but compares case-insensitively, which no storage type
	// carries, so it is exercised by its own test below.
	for _, name := range []string{"text", "varchar", "string", "name"} {
		if _, ok := typemapping.StorageForPhysicalType(name); !ok {
			t.Fatalf("%q answers no storage; it keeps the text as written", name)
		}
	}
}

// TestATimeZoneDoesNotChangeTheInstant keeps the `exact` claim on
// std.datetime × datetime-tz honest. Measured on PostgreSQL 17.12: the same
// timestamptz value prints as 03:34:56.789+00 under a UTC session and as
// 12:34:56.789+09 under an Asia/Tokyo session, and both are the same instant.
// The column keeps the instant; only its display zone changes.
func TestATimeZoneDoesNotChangeTheInstant(t *testing.T) {
	pair, ok := typemapping.PairFor(typemapping.StdDatetime, "datetime-tz")
	if !ok {
		t.Fatal("std.datetime/datetime-tz has no answer")
	}
	if pair.Meaning != typemapping.MeaningExact {
		t.Fatalf("std.datetime/datetime-tz is %q; a timestamptz keeps the instant", pair.Meaning)
	}
}
