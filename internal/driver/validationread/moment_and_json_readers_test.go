package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Two `declared-convention` pairs whose notes are about which reader takes the
// value back. Measured on PostgreSQL 17.12 (real varchar / text columns) and by
// asking the product's Detail:
//
//	std.datetime x varchar  the column keeps the text with or without a zone;
//	                        ReadDate REFUSES the attribute (it is not a calendar
//	                        date), and ReadText / ReadAny hand the text back.
//	                        The reader set has no moment reader at all.
//	std.json     x varchar  the JSON text is kept as written; ReadText returns it
//	                        and ReadAny reads it as text. No JSON reader exists.
//
// The expected answers are written from those measurements, not from the code.
const (
	atAttribute  core.CanonicalID = "probe.row.at"
	docAttribute core.CanonicalID = "probe.row.doc"
)

var temporalData = semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
	{ID: atAttribute, Symbol: "at", TypeRef: "std.datetime"},
	{ID: docAttribute, Symbol: "doc", TypeRef: "std.json"},
}}

var temporalSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.datetime", Kind: semantic.TypePrimitive},
		{ID: "std.json", Kind: semantic.TypePrimitive},
	}},
	{ID: "probe", Data: []semantic.Data{temporalData}},
}

var temporalRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func temporalRow(t *testing.T, value any) validationread.Row {
	t.Helper()
	detail, err := validationread.NewDetail(temporalSemantics, temporalRelation, temporalData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{
			atAttribute: value, docAttribute: value}}},
		validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	row, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// TestAMomentInATextColumnIsNotTakenBackByAnyReader pins std.datetime × varchar /
// × text: the text reader and the any reader hand the text back, the date reader
// refuses the attribute, and there is no moment reader to take it back as a
// moment. Both spellings a column keeps are exercised, because the column does
// not enforce the zone.
func TestAMomentInATextColumnIsNotTakenBackByAnyReader(t *testing.T) {
	for _, stored := range []string{
		"2026-03-31T12:34:56+09:00", // with a zone
		"2026-03-31T12:34:56",       // without one: the column keeps this too
	} {
		row := temporalRow(t, stored)

		// The date reader refuses the attribute outright.
		if _, err := row.ReadDate(atAttribute); err == nil {
			t.Errorf("%q was read as a calendar date; a moment is not a day", stored)
		}

		// The text reader hands the stored text back unchanged.
		text, err := row.ReadText(atAttribute)
		if err != nil {
			t.Errorf("%q: the text reader refused: %v", stored, err)
			continue
		}
		if text.Value != stored {
			t.Errorf("the text reader returned %q, want %q", text.Value, stored)
		}

		// The any reader hands the text back as a text, not as a moment.
		any, err := row.ReadAny(atAttribute)
		if err != nil {
			t.Errorf("%q: the any reader refused: %v", stored, err)
			continue
		}
		if string(any.Value.Type) != "text" {
			t.Errorf("%q read as %q by the any reader, want text", stored, any.Value.Type)
		}
	}
}

// TestAJSONTextIsReadBackAsText pins std.json × varchar / × text: the stored
// JSON text comes back through the text reader unchanged, and no reader
// interprets it as JSON.
func TestAJSONTextIsReadBackAsText(t *testing.T) {
	doc := `{"b":1,"a":2}`
	row := temporalRow(t, doc)

	text, err := row.ReadText(docAttribute)
	if err != nil {
		t.Fatalf("the text reader refused the JSON text: %v", err)
	}
	if text.Value != doc {
		t.Errorf("the text reader returned %q, want %q", text.Value, doc)
	}

	// The any reader sees this as text too: an object is not a bare word that
	// could be read as a number, a date or a truth.
	any, err := row.ReadAny(docAttribute)
	if err != nil {
		t.Fatalf("the any reader refused the JSON text: %v", err)
	}
	if string(any.Value.Type) != "text" {
		t.Errorf("the JSON text read as %q by the any reader, want text", any.Value.Type)
	}
}
