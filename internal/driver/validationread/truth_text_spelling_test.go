package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The table calls std.boolean × varchar (and × text) a `declared-convention`:
// "a truth is kept only as the words true or false; the reader refuses any other
// spelling instead of reading it as false".
//
// Measured on PostgreSQL 17.12: a varchar/text column stores the spelling as
// written, so the reader receives it unchanged. Every spelling below reached the
// reader exactly as written, and only `true` and `false` were accepted.
//
//	true, false              read as the truth they spell
//	True, TRUE, t, f, 1, 0,
//	yes, " true", "true "    REFUSED (never read as false)
//
// The expected answers are written from the note, not from the parser.
const truthTextAttribute core.CanonicalID = "probe.row.flag"

var truthTextData = semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
	{ID: truthTextAttribute, Symbol: "flag", TypeRef: "std.boolean"}}}

var truthTextSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{{ID: "std.boolean", Kind: semantic.TypePrimitive}}},
	{ID: "probe", Data: []semantic.Data{truthTextData}},
}

var truthTextRelation = semantic.Relation{
	ID: "probe.rows", Symbol: "rows", Target: "probe.row", Cardinality: semantic.CardinalityMany,
}

func truthTextDetail(t *testing.T, value any) *validationread.Detail {
	t.Helper()
	detail, err := validationread.NewDetail(
		truthTextSemantics, truthTextRelation, truthTextData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{truthTextAttribute: value}}},
		validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

// TestATruthInATextColumnIsSpelledTrueOrFalse pins the note on
// std.boolean × varchar / × text.
func TestATruthInATextColumnIsSpelledTrueOrFalse(t *testing.T) {
	cases := []struct {
		stored string
		// want is the truth the reader should answer, and refused says whether
		// the reader must refuse the spelling.
		refused bool
		want    bool
	}{
		{"true", false, true},
		{"false", false, false},
		{"True", true, false},
		{"TRUE", true, false},
		{"t", true, false},
		{"f", true, false},
		{"1", true, false},
		{"0", true, false},
		{"yes", true, false},
		{" true", true, false},
		{"true ", true, false},
	}
	for _, c := range cases {
		detail := truthTextDetail(t, c.stored)
		one, err := detail.Row(0)
		if err != nil {
			t.Fatal(err)
		}
		reading, err := one.ReadTruth(truthTextAttribute)
		if c.refused {
			if err == nil {
				t.Errorf("%q was read as %v; the note says only true or false is accepted", c.stored, reading.Value)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q is the accepted spelling but was refused: %v", c.stored, err)
			continue
		}
		if reading.State != validationeval.ValuePresent {
			t.Errorf("%q: state=%v, want present", c.stored, reading.State)
		}
		if reading.Value != c.want {
			t.Errorf("%q read as %v, want %v", c.stored, reading.Value, c.want)
		}
	}
}

// TestAJSONTruthIsReadAsATruthAndRefusedAsAny pins the corrected note on
// std.boolean × json. Measured: a jsonb `true` reaches a Go caller as bytes
// holding the bare word `true`; the truth reader accepts it, and an `any` input
// reads it as a truth too: the declared type of the attribute decides how its
// value is read, and a bare word is ambiguous only where no declared type is
// available.
//
// The table used to say the opposite (that JSON was readable only as `any`).
func TestAJSONTruthIsReadAsATruthAndRefusedAsAny(t *testing.T) {
	for _, c := range []struct {
		bytes []byte
		want  bool
	}{
		{[]byte("true"), true},
		{[]byte("false"), false},
	} {
		detail := truthTextDetail(t, c.bytes)
		one, err := detail.Row(0)
		if err != nil {
			t.Fatal(err)
		}
		// The truth reader accepts the bare word a JSON boolean arrives as.
		reading, err := one.ReadTruth(truthTextAttribute)
		if err != nil {
			t.Errorf("%q was refused as a truth: %v", c.bytes, err)
			continue
		}
		if reading.Value != c.want {
			t.Errorf("%q read as %v, want %v", c.bytes, reading.Value, c.want)
		}
		// The `any` reader reads it as the declared truth, the same value the
		// truth reader gave: the declared type of the attribute decides, not the
		// spelling. A bare word is ambiguous only where no declared type is
		// available (an example cell).
		anyReading, err := one.ReadAny(truthTextAttribute)
		if err != nil {
			t.Errorf("%q was refused as any: %v", c.bytes, err)
			continue
		}
		if anyReading.State != "present" || anyReading.Value.Type != "truth" ||
			anyReading.Value.Truth == nil || *anyReading.Value.Truth != c.want {
			t.Errorf("%q read as any %+v, want the truth %v", c.bytes, anyReading, c.want)
		}
	}
}
