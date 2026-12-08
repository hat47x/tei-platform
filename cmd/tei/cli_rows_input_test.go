package main

import (
	"strings"
	"testing"
)

// The CLI states detail rows as JSON, one object per row. Nothing is invented
// here: every value is a string the store converts, and the row's operation key
// ("_kind") is carried through unchanged. The save path refuses a row without
// it, so the parser does not default one.
func TestParseRowInputs(t *testing.T) {
	rows, err := parseRowInputs(`[{"_kind":"create","line_no":"1","product":"A"},{"_kind":"delete","line_no":"2"}]`)
	if err != nil {
		t.Fatalf("parse rows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows=%d", len(rows))
	}
	if rows[0]["_kind"] != "create" || rows[0]["line_no"] != "1" || rows[0]["product"] != "A" {
		t.Fatalf("row 1 = %+v", rows[0])
	}
	if rows[1]["_kind"] != "delete" {
		t.Fatalf("row 2 = %+v", rows[1])
	}

	// An absent flag states no rows, which is different from an empty array.
	none, err := parseRowInputs("")
	if err != nil || none != nil {
		t.Fatalf("empty flag: rows=%v err=%v", none, err)
	}

	// A non-string value is refused rather than coerced: the row contract is
	// strings, and a number would silently change type on the way to the column.
	if _, err := parseRowInputs(`[{"line_no":1}]`); err == nil {
		t.Fatal("a numeric row value was accepted")
	} else if !strings.Contains(err.Error(), "must be a string") {
		t.Fatalf("error=%q", err.Error())
	}

	// Malformed JSON is an argument problem, not a save failure.
	if _, err := parseRowInputs(`{"line_no":"1"}`); err == nil {
		t.Fatal("an object instead of an array was accepted")
	}
}
