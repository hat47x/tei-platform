package typemapping_test

import (
	"testing"

	"tei/internal/typemapping"
)

// `citext` is a case-insensitive text column, and it is not the `text` storage
// type. Measured on PostgreSQL 17.12:
//
//	a citext column keeps 'AbC' as 'AbC' with length 3 (exactly like text)
//	'AbC'::citext = 'abc'::citext is true
//	'AbC'::text   = 'abc'::text   is false
//
// So the same stored value is compared differently by the two types. A rule
// that compares text would be decided one way on a citext column and the other
// way on a text column. The reverse table used to map citext to the `text`
// storage type, which claimed the comparison was the text one.
//
// The column still describes text (a reader learns what it holds), and TEI has
// no storage type that carries a case-insensitive comparison, so it describes
// the meaning without naming a storage — the shape bytea, money and char use.
func TestACaseInsensitiveTextColumnIsNotTheTextStorage(t *testing.T) {
	std, ok := typemapping.SemanticTypeForPhysicalType("citext")
	if !ok || std != typemapping.StdText {
		t.Fatalf("citext projects to %q (ok=%t), want std.text", std, ok)
	}
	if storage, ok := typemapping.StorageForPhysicalType("citext"); ok {
		t.Fatalf("citext answers storage %q; no storage type carries a case-insensitive comparison", storage)
	}
	// A plain text column still answers the text storage, so the refusal above
	// is about the comparison, not about every character column.
	if storage, ok := typemapping.StorageForPhysicalType("text"); !ok || storage != "text" {
		t.Fatalf("text answers storage %q (ok=%t), want text", storage, ok)
	}
}
