package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The table calls std.decimal × varchar (and × text) a `declared-convention`
// with this note: "a decimal is kept only as its exact spelling; the reader
// refuses a binary float and an exponent".
//
// A varchar or text column stores the decimal as text, so what the reader
// receives is that text. Measured (semantic.ParseOperatorCaseValue):
//
//	1234.5678  read exactly          -12.5  read exactly
//	0.000      read exactly           10    read exactly
//	1e5, 1.5E3, 0.1e-2   REFUSED  (exponents)
//	" 12.5", "12.5 "     REFUSED  (surrounding space)
//	+12.5                REFUSED  (explicit plus)
//	1,234.5              REFUSED  (grouping)
//	0x10, NaN, Infinity  REFUSED
//	"", 1.2.3, --1       REFUSED
//
// So the note is precise: everything that is not the plain digits-and-point
// spelling is refused rather than converted, and an exponent is not silently
// expanded into a decimal. This file pins the reader half of that pair; the
// column half is that a varchar/text column stores the text as written (which
// is why the spelling reaches the reader at all).
const decimalTextAttribute core.CanonicalID = "sales.order.amount"

var decimalTextData = semantic.Data{
	ID: "sales.order",
	Attributes: []semantic.Attribute{
		{ID: decimalTextAttribute, Symbol: "amount", TypeRef: "std.decimal"},
	},
}

var decimalTextSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.decimal", Kind: semantic.TypePrimitive},
	}},
	{ID: "sales", Data: []semantic.Data{decimalTextData}},
}

var decimalTextRelation = semantic.Relation{
	ID: "sales.orders", Symbol: "orders",
	Target: "sales.order", Cardinality: semantic.CardinalityMany,
}

func decimalTextDetail(t *testing.T, value any) *validationread.Detail {
	t.Helper()
	detail, err := validationread.NewDetail(
		decimalTextSemantics, decimalTextRelation, decimalTextData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{decimalTextAttribute: value}}},
		validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

// TestADecimalInATextColumnKeepsOnlyItsExactSpelling pins the note on
// std.decimal × varchar / × text: the exact spelling reads, everything else is
// refused. The expected answers are written from the note, not from the parser.
func TestADecimalInATextColumnKeepsOnlyItsExactSpelling(t *testing.T) {
	cases := []struct {
		stored  string
		refused bool
	}{
		{"1234.5678", false},
		{"-12.5", false},
		{"0.000", false},
		{"10", false},
		{"1e5", true},     // an exponent
		{"1.5E3", true},   // an exponent, uppercase
		{"0.1e-2", true},  // an exponent with a sign
		{" 12.5", true},   // leading space
		{"12.5 ", true},   // trailing space
		{"+12.5", true},   // explicit plus
		{"1,234.5", true}, // a grouping separator
		{"0x10", true},    // hex
		{"NaN", true},     // not a decimal
		{"Infinity", true},
		{"", true},
		{"1.2.3", true},
		{"--1", true},
	}
	for _, c := range cases {
		detail := decimalTextDetail(t, c.stored)
		one, err := detail.Row(0)
		if err != nil {
			t.Fatal(err)
		}
		reading, err := one.ReadNumber(decimalTextAttribute)
		if c.refused {
			if err == nil {
				t.Errorf("%q was read as a decimal; the note says it is refused", c.stored)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q is the exact spelling but was refused: %v", c.stored, err)
			continue
		}
		if reading.State != validationeval.ValuePresent {
			t.Errorf("%q: state=%v, want present", c.stored, reading.State)
		}
	}
}

// TestABinaryFloatInATextColumnIsNotADecimal pins the harder half of the note:
// a value that arrives as a binary float (not as text) is refused outright,
// because the decimal the record holds cannot be recovered from it.
func TestABinaryFloatInATextColumnIsNotADecimal(t *testing.T) {
	detail := decimalTextDetail(t, 1234.5678) // float64
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.ReadNumber(decimalTextAttribute); err == nil {
		t.Fatal("a float64 was read as an exact decimal")
	}
}
