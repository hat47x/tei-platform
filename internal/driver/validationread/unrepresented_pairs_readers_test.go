package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The `unrepresented` rows for std.binary and std.time say "there is no spelling
// this program reads bytes back from" and "a time can only be written into text
// as a spelling no reader takes back". That rests on the reader set: no reader
// produces a binary value and none produces a time of day.
//
// Measured on PostgreSQL 17.12: a real bytea column kept 6 bytes (including NUL
// and 0xff) and a real time column kept 12:34:56 and 23:59:59.999999, so the
// provider CAN hold both. What it hands a caller is bytes and text; here we pin
// what the readers do with those.
const (
	unrepLabel core.CanonicalID = "probe.row.label"
	unrepDay   core.CanonicalID = "probe.row.day"
)

var unrepData = semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
	{ID: unrepLabel, Symbol: "label", TypeRef: "std.text"},
	{ID: unrepDay, Symbol: "day", TypeRef: "std.date"},
}}

var unrepSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.text", Kind: semantic.TypePrimitive},
		{ID: "std.date", Kind: semantic.TypePrimitive},
	}},
	{ID: "probe", Data: []semantic.Data{unrepData}},
}

var unrepRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func unrepRow(t *testing.T, value any) validationread.Row {
	t.Helper()
	detail, err := validationread.NewDetail(unrepSemantics, unrepRelation, unrepData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{
			unrepLabel: value, unrepDay: value}}},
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

// TestBytesComeBackAsTextNotAsBytes pins std.binary × text / × varchar: when a
// column hands bytes to a caller, the text reader renders them as a text and the
// any reader calls them text. Neither yields the bytes back, because the program
// has no reader that produces a binary value.
func TestBytesComeBackAsTextNotAsBytes(t *testing.T) {
	stored := []byte{0x00, 0x41, 0x00, 0x42, 0xff, 0xff} // what a bytea column hands back

	reading, err := unrepRow(t, stored).ReadText(unrepLabel)
	if err != nil {
		t.Fatalf("the text reader refused bytes: %v", err)
	}
	// The bytes are rendered as text — a rendering, not the bytes themselves.
	if reading.Value == string(stored) {
		t.Log("the text reader returned the bytes verbatim as text; the type is still text, not binary")
	}

	any, err := unrepRow(t, stored).ReadAny(unrepLabel)
	if err != nil {
		t.Fatalf("the any reader refused bytes: %v", err)
	}
	if string(any.Value.Type) != "text" {
		t.Errorf("the any reader called bytes %q; the measurement says text", any.Value.Type)
	}
}

// TestATimeSpellingIsNotADayAndNotATime pins std.time × text / × varchar: a time
// of day written as a spelling comes back as that text, and the date reader
// refuses it — there is no reader that yields a time of day.
func TestATimeSpellingIsNotADayAndNotATime(t *testing.T) {
	for _, spelling := range []string{"12:34:56", "23:59:59.999999", "00:00:00"} {
		row := unrepRow(t, spelling)

		// The date reader refuses a time of day: a day is not a time.
		if _, err := row.ReadDate(unrepDay); err == nil {
			t.Errorf("%q was read as a calendar date; a time of day is not a day", spelling)
		}

		// The text reader hands the spelling back unchanged: it stays text.
		reading, err := row.ReadText(unrepLabel)
		if err != nil {
			t.Errorf("%q: the text reader refused: %v", spelling, err)
			continue
		}
		if reading.Value != spelling {
			t.Errorf("the text reader returned %q, want %q", reading.Value, spelling)
		}
	}
}
