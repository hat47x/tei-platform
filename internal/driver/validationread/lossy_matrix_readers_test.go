package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The `lossy` notes say what the READER does when a value of another storage kind
// arrives ("the reader refuses it rather than reading a zero or a non-zero as
// false or true", "the reader refuses a non-text value for a text input instead
// of printing it"). Measured on PostgreSQL 17.12 and through the product's
// Detail, with values shaped the way each storage type hands them back:
//
//	std.boolean  accepts only a Go bool; refuses int64 0/1, date text, moment
//	             text, decimal text, json bytes and plain text
//	std.date     accepts a YYYY-MM-DD spelling; refuses a bool, an int64 and a
//	             moment spelling
//	std.datetime refuses EVERY value in this set — the program has no moment reader
//	std.decimal  accepts an int64 and a decimal spelling; refuses a bool, a date
//	             spelling, a moment spelling, json bytes and plain text
//	std.text     accepts any string (date, moment, decimal, json bytes included)
//	             and refuses a bool and an int64
//	std.code     same as std.text: a code is read through the text reader
const matrixAttribute core.CanonicalID = "probe.row.value"

var matrixSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.boolean", Kind: semantic.TypePrimitive},
		{ID: "std.code", Kind: semantic.TypePrimitive},
		{ID: "std.date", Kind: semantic.TypePrimitive},
		{ID: "std.datetime", Kind: semantic.TypePrimitive},
		{ID: "std.decimal", Kind: semantic.TypePrimitive},
		{ID: "std.text", Kind: semantic.TypePrimitive},
	}},
	{ID: "probe", Data: []semantic.Data{{ID: "probe.row", Attributes: []semantic.Attribute{
		{ID: matrixAttribute, Symbol: "value", TypeRef: "std.text"}}}}},
}

var matrixRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func matrixRow(t *testing.T, stdType string, value any) validationread.Row {
	t.Helper()
	d, err := validationread.NewDetail(matrixSemantics, matrixRelation,
		semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
			{ID: matrixAttribute, Symbol: "value", TypeRef: core.CanonicalID(stdType)},
		}},
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{matrixAttribute: value}}},
		validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	row, err := d.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	return row
}

// TestATruthReaderRefusesEveryNonTruth pins std.boolean × decimal / × int64 /
// × date / × datetime-tz: a number is never read as false or true.
func TestATruthReaderRefusesEveryNonTruth(t *testing.T) {
	for _, c := range []struct {
		about string
		value any
	}{
		{"int64 0", int64(0)},
		{"int64 1", int64(1)},
		{"a date spelling", "2026-04-01"},
		{"a moment spelling", "2026-04-01T12:34:56+09:00"},
		{"a decimal spelling", "1234.5"},
		{"json bytes", []byte(`{"a":1}`)},
	} {
		if _, err := matrixRow(t, "std.boolean", c.value).ReadTruth(matrixAttribute); err == nil {
			t.Errorf("%s was read as a truth; the note says the reader refuses it rather than reading 0 as false", c.about)
		}
	}
	// A Go bool is the one value it accepts.
	if reading, err := matrixRow(t, "std.boolean", true).ReadTruth(matrixAttribute); err != nil || reading.Value != true {
		t.Errorf("a Go bool was not read as true: %v %v", reading.Value, err)
	}
}

// TestADateReaderRefusesNumbersAndMoments pins std.date × boolean / × int64 /
// × datetime-tz: only a YYYY-MM-DD spelling is a day.
func TestADateReaderRefusesNumbersAndMoments(t *testing.T) {
	for _, c := range []struct {
		about string
		value any
	}{
		{"a bool", true},
		{"int64 0", int64(0)},
		{"int64 1", int64(1)},
		{"a moment spelling", "2026-04-01T12:34:56+09:00"},
	} {
		if _, err := matrixRow(t, "std.date", c.value).ReadDate(matrixAttribute); err == nil {
			t.Errorf("%s was read as a day", c.about)
		}
	}
	if _, err := matrixRow(t, "std.date", "2026-04-01").ReadDate(matrixAttribute); err != nil {
		t.Errorf("a date spelling was refused: %v", err)
	}
}

// TestNoReaderTakesAMomentBack pins std.datetime × every lossy storage type: the
// program has no moment reader, so even a correct spelling is refused.
func TestNoReaderTakesAMomentBack(t *testing.T) {
	for _, value := range []any{
		true,
		int64(0),
		"2026-04-01",
		"2026-04-01T12:34:56+09:00",
		[]byte(`{"a":1}`),
	} {
		if _, err := matrixRow(t, "std.datetime", value).ReadDate(matrixAttribute); err == nil {
			t.Errorf("%v was read as a moment; the program has no moment reader", value)
		}
	}
}

// TestADecimalReaderRefusesNonNumbers pins std.decimal × boolean / × date /
// × datetime-tz / × json: a number comes only from a number.
func TestADecimalReaderRefusesNonNumbers(t *testing.T) {
	for _, c := range []struct {
		about string
		value any
	}{
		{"a bool", true},
		{"a date spelling", "2026-04-01"},
		{"a moment spelling", "2026-04-01T12:34:56+09:00"},
		{"json bytes", []byte(`{"a":1}`)},
	} {
		if _, err := matrixRow(t, "std.decimal", c.value).ReadNumber(matrixAttribute); err == nil {
			t.Errorf("%s was read as a number", c.about)
		}
	}
}

// TestATextReaderRefusesNonText pins std.text × boolean / × int64: the reader
// refuses a non-text value instead of printing it.
func TestATextReaderRefusesNonText(t *testing.T) {
	for _, value := range []any{true, int64(0), int64(1)} {
		if _, err := matrixRow(t, "std.text", value).ReadText(matrixAttribute); err == nil {
			t.Errorf("%v was read as a text; the note says it is refused, not printed", value)
		}
	}
	// Any string is a text, including one that looks like a date or a moment.
	for _, spelling := range []string{"2026-04-01", "2026-04-01T12:34:56+09:00", "1234.5", "hello"} {
		if _, err := matrixRow(t, "std.text", spelling).ReadText(matrixAttribute); err != nil {
			t.Errorf("%q was refused as a text", spelling)
		}
	}
}
