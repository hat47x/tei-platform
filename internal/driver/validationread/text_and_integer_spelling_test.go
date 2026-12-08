package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Three `declared-convention` pairs whose notes are about what the reader does
// with a value a text/json column hands back. Measured on PostgreSQL 17.12:
//
//	std.text    x varchar  the column refuses a text longer than its width
//	                       (22001); the reader hands the value back as written
//	std.text    x json     a jsonb string arrives as bytes WITH the quotes, and
//	                       the text reader returns them, so the text is not
//	                       recovered without unwrapping
//	std.integer x varchar  the column keeps the spelling (`007` stays `007`),
//	                       but the number reader REFUSES `007` and ACCEPTS `1.5`
//	                       as 3/2
//
// The expected answers are written from those measurements, not from the parsers.
const (
	labelAttribute  core.CanonicalID = "probe.row.label"
	amountAttribute core.CanonicalID = "probe.row.amount"
)

var readingData = semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
	{ID: labelAttribute, Symbol: "label", TypeRef: "std.text"},
	{ID: amountAttribute, Symbol: "amount", TypeRef: "std.integer"},
}}

var readingSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.text", Kind: semantic.TypePrimitive},
		{ID: "std.integer", Kind: semantic.TypePrimitive},
	}},
	{ID: "probe", Data: []semantic.Data{readingData}},
}

var readingRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func readingRow(t *testing.T, value any) validationread.Row {
	t.Helper()
	detail, err := validationread.NewDetail(readingSemantics, readingRelation, readingData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{
			labelAttribute: value, amountAttribute: value}}},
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

// TestTextInAVarcharColumnComesBackAsWritten pins std.text × varchar: the reader
// does not add or remove anything. The length bound is the column's, measured
// separately (a text longer than the width is refused with 22001, never
// truncated).
func TestTextInAVarcharColumnComesBackAsWritten(t *testing.T) {
	for _, text := range []string{"hello", "あいうえお", " leading space ", "tab\tinside"} {
		reading, err := readingRow(t, text).ReadText(labelAttribute)
		if err != nil {
			t.Errorf("%q was refused by the text reader: %v", text, err)
			continue
		}
		if reading.State != validationeval.ValuePresent {
			t.Errorf("%q: state=%v, want present", text, reading.State)
		}
		if reading.Value != text {
			t.Errorf("the text reader returned %q, want %q", reading.Value, text)
		}
	}
}

// TestAJSONStringIsNotUnwrappedByTheTextReader pins std.text × json: the stored
// JSON string arrives with its quotes, and the text reader returns them, so
// getting the text back needs unwrapping that no reader in this program does.
func TestAJSONStringIsNotUnwrappedByTheTextReader(t *testing.T) {
	// What a jsonb column hands back for the JSON string "hello".
	stored := []byte(`"hello"`)
	reading, err := readingRow(t, stored).ReadText(labelAttribute)
	if err != nil {
		t.Fatal(err)
	}
	if reading.Value == "hello" {
		t.Fatal("the text reader unwrapped the JSON string; the measured behaviour keeps the quotes")
	}
	if reading.Value != `"hello"` {
		t.Errorf("the text reader returned %q, want the quoted form %q", reading.Value, `"hello"`)
	}
}

// TestAnIntegerInAVarcharColumnIsNotAlwaysAWholeNumber pins the corrected note
// on std.integer × varchar: the column keeps the spelling, but the number
// reader refuses a leading zero and accepts a fraction.
func TestAnIntegerInAVarcharColumnIsNotAlwaysAWholeNumber(t *testing.T) {
	cases := []struct {
		stored  string
		refused bool
		want    string // RatString when accepted
	}{
		{"123", false, "123"},
		{"-42", false, "-42"},
		{"007", true, ""},     // a leading zero is not the reader's decimal form
		{"1e3", true, ""},     // an exponent is refused
		{"1.5", false, "3/2"}, // a fraction is ACCEPTED for a std.integer attribute
	}
	for _, c := range cases {
		reading, err := readingRow(t, c.stored).ReadNumber(amountAttribute)
		if c.refused {
			if err == nil {
				t.Errorf("%q was read as %s; the measurement says it is refused", c.stored, reading.Value.RatString())
			}
			continue
		}
		if err != nil {
			t.Errorf("%q was refused: %v", c.stored, err)
			continue
		}
		if reading.Value.RatString() != c.want {
			t.Errorf("%q read as %s, want %s", c.stored, reading.Value.RatString(), c.want)
		}
	}
}
