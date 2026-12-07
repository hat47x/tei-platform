package validationread_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// SQLite declares `datetime-tz` as TEXT, and SQLite is dynamically typed: a
// TEXT column keeps whatever string is written into it. Measured on
// modernc.org/sqlite in `:memory:`, four spellings of a moment coexist in one
// column and all read back as `typeof = text`:
//
//	"2026-03-31T12:34:56Z"      Go time.Parse(RFC3339) succeeds
//	"2026-03-31T12:34:56+09:00" Go time.Parse(RFC3339) succeeds
//	"2026-03-31 12:34:56"       Go time.Parse(RFC3339) fails
//	"2026-03-31"                Go time.Parse(RFC3339) fails
//
// Two of those are the same instant in different spellings, and SQLite orders
// them as text:
//
//	'2026-03-31 12:34:56' < '2026-03-31T12:34:56Z'  is true
//
// So a moment column on SQLite can hold one instant twice and order them apart.
// This file pins what TEI does about it, which is the part that matters:
//
//   - a moment is NOT read as a calendar date (kindOther, not kindDate), so a
//     rule about days cannot be answered from a moment column at all;
//   - a moment read as `any` arrives as the stored text, so a rule comparing
//     moments as text is comparing spellings, not instants. That is a real
//     limit, and it is recorded here rather than papered over.
//
// The expected answers are written from the reader's contract, not from the
// stored values.
const momentTextAttribute core.CanonicalID = "sales.order.ordered_at"

var momentTextData = semantic.Data{
	ID: "sales.order",
	Attributes: []semantic.Attribute{
		{ID: momentTextAttribute, Symbol: "orderedAt", TypeRef: "std.datetime"},
	},
}

var momentTextSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.datetime", Kind: semantic.TypePrimitive},
		{ID: "std.text", Kind: semantic.TypePrimitive},
	}},
	{ID: "sales", Data: []semantic.Data{momentTextData}},
}

var momentTextRelation = semantic.Relation{
	ID: "sales.orders", Symbol: "orders",
	Target: "sales.order", Cardinality: semantic.CardinalityMany,
}

func momentTextDetail(t *testing.T, value any) *validationread.Detail {
	t.Helper()
	detail, err := validationread.NewDetail(
		momentTextSemantics, momentTextRelation, momentTextData,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{momentTextAttribute: value}}},
		validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
		return nil
	}
	return detail
}

// TestAMomentColumnOnSQLiteIsNotReadAsACalendarDate pins that the day reader
// refuses a moment column outright. On SQLite a day column accepts a moment
// (measured), so the reader is where the day/moment line is held.
func TestAMomentColumnOnSQLiteIsNotReadAsACalendarDate(t *testing.T) {
	detail := momentTextDetail(t, "2026-03-31T12:34:56Z")
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.ReadDate(momentTextAttribute); err == nil {
		t.Fatal("a moment column was read as a calendar date")
	}
}

// TestAMomentReadAsAnyArrivesAsTheStoredText pins the limit rather than hiding
// it: a moment reaches an `any` input as the text the column holds, so two
// spellings of one instant are two different values to the rule.
func TestAMomentReadAsAnyArrivesAsTheStoredText(t *testing.T) {
	for _, stored := range []string{
		"2026-03-31T12:34:56Z",
		"2026-03-31 12:34:56",
		"2026-03-31T12:34:56+09:00",
		"2026-03-31",
	} {
		detail := momentTextDetail(t, stored)
		one, err := detail.Row(0)
		if err != nil {
			t.Fatal(err)
		}
		reading, err := one.ReadAny(momentTextAttribute)
		if err != nil {
			t.Fatalf("%q was not readable as any: %v", stored, err)
		}
		if reading.State != validationeval.ValuePresent {
			t.Fatalf("%q: state=%v, want present", stored, reading.State)
		}
		// The value the rule sees is the stored text: that is why two
		// spellings of one moment compare apart.
		if got := reading.Value.Text; got == nil || *got != stored {
			t.Fatalf("%q reached the rule as %v", stored, reading.Value.Text)
		}
	}
}
