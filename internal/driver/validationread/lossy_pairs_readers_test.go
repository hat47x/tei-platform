package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Four `lossy` pairs whose loss was measured on PostgreSQL 17.12 against real
// int8 / numeric(12,3) / jsonb columns:
//
//	std.date     x int64    a day written as a number stays a number and the
//	                        date reader REFUSES it ("a int64 is not a calendar date")
//	std.date     x decimal  the number keeps a scale (20260401.000) and the date
//	                        reader still refuses it
//	std.datetime x int64    the date reader refuses a std.datetime attribute
//	std.text     x int64    an integer stays an integer and the text reader
//	                        REFUSES it ("a int64 is not a text value")
//	std.code     x json     the JSON string arrives with its quotes and the text
//	                        reader returns them, so the code's written form is
//	                        not recovered
//
// The expected answers are written from those measurements, not from the code.
const (
	dayAttribute         core.CanonicalID = "probe.row.day"
	lossyMomentAttribute core.CanonicalID = "probe.row.at"
	lossyLabelAttribute  core.CanonicalID = "probe.row.label"
	codeAttribute        core.CanonicalID = "probe.row.code"
)

var lossyData = semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
	{ID: dayAttribute, Symbol: "day", TypeRef: "std.date"},
	{ID: momentAttribute, Symbol: "at", TypeRef: "std.datetime"},
	{ID: labelAttribute, Symbol: "label", TypeRef: "std.text"},
	{ID: codeAttribute, Symbol: "code", TypeRef: "std.code"},
}}

var lossySemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.date", Kind: semantic.TypePrimitive},
		{ID: "std.datetime", Kind: semantic.TypePrimitive},
		{ID: "std.text", Kind: semantic.TypePrimitive},
		{ID: "std.code", Kind: semantic.TypePrimitive},
	}},
	{ID: "probe", Data: []semantic.Data{lossyData}},
}

var lossyRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func lossyRow(t *testing.T, attr core.CanonicalID, value any) validationread.Row {
	t.Helper()
	detail, err := validationread.NewDetail(lossySemantics, lossyRelation, lossyData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{attr: value}}},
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

// TestADayWrittenAsANumberIsNotADate pins std.date × int64 and × decimal: the
// number keeps its digits and the date reader refuses it, whether the driver
// hands back an int64 or the scaled text a numeric column produces.
func TestADayWrittenAsANumberIsNotADate(t *testing.T) {
	cases := []struct {
		value any
		about string
	}{
		{int64(20260401), "an int8 column hands back an int64"},
		{"20260401.000", "a numeric(12,3) column hands back scaled text"},
	}
	for _, c := range cases {
		if _, err := lossyRow(t, dayAttribute, c.value).ReadDate(dayAttribute); err == nil {
			t.Errorf("%v (%s) was read as a calendar date; the measurement says it is refused", c.value, c.about)
		}
	}
}

// TestAMomentWrittenAsANumberIsNotADay pins std.datetime × int64: the date
// reader refuses a std.datetime attribute outright, whatever number it holds.
func TestAMomentWrittenAsANumberIsNotADay(t *testing.T) {
	for _, value := range []int64{1774934096, 20260331123456} {
		if _, err := lossyRow(t, momentAttribute, value).ReadDate(momentAttribute); err == nil {
			t.Errorf("%d was read as a date for a std.datetime attribute", value)
		}
	}
}

// TestAnIntegerIsNotAText pins std.text × int64: the text reader refuses an
// int64 rather than spelling it back as text.
func TestAnIntegerIsNotAText(t *testing.T) {
	if _, err := lossyRow(t, labelAttribute, int64(42)).ReadText(labelAttribute); err == nil {
		t.Fatal("an int64 was read as a text; the measurement says it is refused")
	}
}

// TestACodeInJSONKeepsItsQuotes pins std.code × json: the JSON string arrives
// with its quotes and the text reader returns them, so the written form of the
// code is not recovered (a JSON reader would be needed, and none exists).
func TestACodeInJSONKeepsItsQuotes(t *testing.T) {
	stored := []byte(`"A-42"`) // what a jsonb column hands back
	reading, err := lossyRow(t, codeAttribute, stored).ReadText(codeAttribute)
	if err != nil {
		t.Fatal(err)
	}
	if reading.Value == "A-42" {
		t.Fatal("the text reader unwrapped the JSON string; the measurement keeps the quotes")
	}
	if reading.Value != `"A-42"` {
		t.Errorf("the text reader returned %q, want the quoted form %q", reading.Value, `"A-42"`)
	}
}
