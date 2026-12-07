package validationread_test

import (
	"math/big"
	"testing"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The correspondence table (`internal/typemapping`) states that `std.integer`
// stored in a `decimal` column is `declared-convention`, not `exact`, and gives
// the reason: the column keeps an integer exactly, but it also admits a
// fraction the integer meaning forbids, and nothing at the column rejects
// `1.5`. The design document's section 8 item 1 asks for that claim to be
// settled by measurement rather than by reading the code.
//
// This test settles the reader half of it. The reader decides an attribute
// declared `std.integer` exactly the way it decides `std.decimal`: both are
// kindNumber, so a `1.5` handed to a `std.integer` attribute is read as a
// number and accepted. The expectation is written from that rule, not from the
// run.
//
// What this does NOT settle: whether the database column itself rejects `1.5`.
// A `decimal` column does not (that is the point of the `declared-convention`
// label), but a provider that realized the column as `int8` would truncate or
// refuse it. The storage-type side of the claim is measured separately, and the
// design document keeps the item open until that is done.
const integerSeat core.CanonicalID = "organization.membership.seat_number"

var integerOnlySemantics = []semantic.Namespace{
	{ID: "organization",
		Data: []semantic.Data{{
			ID: "organization.membership",
			Attributes: []semantic.Attribute{
				{ID: integerSeat, Symbol: "seatNumber", TypeRef: "std.integer"},
			},
		}},
	},
	{ID: "std", Types: []semantic.Type{
		{ID: "std.integer", Kind: semantic.TypePrimitive},
		{ID: "std.decimal", Kind: semantic.TypePrimitive},
	}},
}

var integerSeatRelation = semantic.Relation{
	ID: "organization.membership.seats", Symbol: "seats",
	Target: "organization.membership", Cardinality: semantic.CardinalityMany,
}

func integerSeatRow(value any) driver.ContractQueryRow {
	return driver.ContractQueryRow{Attributes: map[core.CanonicalID]any{integerSeat: value}}
}

func readIntegerSeat(t *testing.T, value any) validationeval.NumberReading {
	t.Helper()
	detail, err := validationread.NewDetail(
		integerOnlySemantics, integerSeatRelation, integerOnlySemantics[0].Data[0],
		[]driver.ContractQueryRow{integerSeatRow(value)}, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	reading, err := one.ReadNumber(integerSeat)
	if err != nil {
		t.Fatalf("value=%v: %v", value, err)
	}
	return reading
}

// TestAnIntegerAttributeReadsAFractionAsANumber pins the reader half of the
// `declared-convention` label: `std.integer` is a number for the reader, so a
// fractional value is accepted rather than refused. If this ever starts failing
// because the reader learned to refuse a fraction for an integer, the table's
// label moves to `exact` and the design document's section 8 item 1 is settled
// the other way.
func TestAnIntegerAttributeReadsAFractionAsANumber(t *testing.T) {
	reading := readIntegerSeat(t, "1.5")
	if reading.State != validationeval.ValuePresent {
		t.Fatalf("state=%v, want present", reading.State)
	}
	if reading.Value.Cmp(new(big.Rat).SetFrac64(3, 2)) != 0 {
		t.Fatalf("value=%v, want 3/2", reading.Value)
	}
	// The fraction the integer meaning forbids survives the reader unchanged:
	// that is the loss the label names.
}

// TestAnIntegerAttributeReadsAWholeNumberExactly is the other half: the reading
// of a whole number is exact, which is why the label is not `lossy`.
func TestAnIntegerAttributeReadsAWholeNumberExactly(t *testing.T) {
	reading := readIntegerSeat(t, "7")
	if reading.State != validationeval.ValuePresent {
		t.Fatalf("state=%v, want present", reading.State)
	}
	if reading.Value.Cmp(new(big.Rat).SetInt64(7)) != 0 {
		t.Fatalf("value=%v, want 7", reading.Value)
	}
}

// TestAnIntegerAttributeRefusesABinaryFloat pins the boundary the label depends
// on. Reading a `std.integer` attribute is the same as reading `std.decimal`,
// and that reader refuses a binary float: the exact decimal the record holds
// cannot be recovered from it. So `decimal` (exact text) is a declared
// convention, while a float column would be a loss the reader cannot even read.
func TestAnIntegerAttributeRefusesABinaryFloat(t *testing.T) {
	detail, err := validationread.NewDetail(
		integerOnlySemantics, integerSeatRelation, integerOnlySemantics[0].Data[0],
		[]driver.ContractQueryRow{integerSeatRow(float64(1.5))}, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.ReadNumber(integerSeat); err == nil {
		t.Fatal("a binary float was read as an integer")
	}
}
