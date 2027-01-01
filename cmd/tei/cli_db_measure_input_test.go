package main

import (
	"testing"

	"tei/internal/database"
)

// The fingerprint separates a different value, type, null and omission, and is
// empty when the representation of a given input is unknown.
func TestMeasureInputFingerprintSeparatesWhatWasBound(t *testing.T) {
	contract := database.QueryContract{Inputs: []database.QueryInput{{Name: "a", Type: "std.text", Nullable: true}}}
	of := func(c database.QueryContract, given map[string]any) string {
		return dbMeasureInputFingerprint(c, given, given)
	}
	seen := map[string]bool{}
	for _, given := range []map[string]any{{}, {"a": nil}, {"a": ""}, {"a": "x"}} {
		print := of(contract, given)
		if print == "" || seen[print] {
			t.Fatalf("%v: %q", given, print)
		}
		seen[print] = true
	}
	other := database.QueryContract{Inputs: []database.QueryInput{{Name: "a", Type: "std.identifier", Nullable: true}}}
	if seen[of(other, map[string]any{"a": "x"})] {
		t.Fatal("another declared type gave the same fingerprint")
	}
	// A custom Semantic type is bound unchanged, so its representation counts.
	custom := database.QueryContract{Inputs: []database.QueryInput{{Name: "a", Type: "app.code"}}}
	text, number := of(custom, map[string]any{"a": "1"}), of(custom, map[string]any{"a": int64(1)})
	if text == "" || number == "" || text == number {
		t.Fatalf("custom type: %q %q", text, number)
	}
	if of(contract, map[string]any{"b": "x"}) != "" {
		t.Fatal("an undeclared input was fingerprinted")
	}
}
