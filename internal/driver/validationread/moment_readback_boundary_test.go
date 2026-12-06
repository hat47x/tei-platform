package validationread_test

import (
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The correspondence table (`internal/typemapping`) marks `std.datetime` stored
// in `datetime-tz` as `exact` for storage and read-back, but the read-back is
// `unsupported` for a rule. This file pins where that stops: a rule that
// declares a `date` input cannot be decided from a `std.datetime` attribute,
// because a moment has a time of day and a calendar date has none.
//
// It is not a defect to fix here. Adding a `moment` operator-input kind changes
// the operator signature vocabulary that the rule decision fixes (§3), which is
// an Owner decision, not a reader bug. What this file does is make the current
// boundary measured rather than assumed: a moment handed to a date input is
// refused with a message naming the attribute, before its value can be read as
// a date in the machine's time zone.
const momentAttribute core.CanonicalID = "sales.order.ordered_at"

var momentData = semantic.Data{
	ID: "sales.order",
	Attributes: []semantic.Attribute{
		{ID: momentAttribute, Symbol: "orderedAt", TypeRef: "std.datetime"},
	},
}

var momentSemantics = []semantic.Namespace{
	{ID: "std", Types: []semantic.Type{
		{ID: "std.datetime", Kind: semantic.TypePrimitive},
		{ID: "std.date", Kind: semantic.TypePrimitive},
	}},
	{ID: "sales", Data: []semantic.Data{momentData}},
}

var orderRelation = semantic.Relation{
	ID: "sales.orders", Symbol: "orders",
	Target: "sales.order", Cardinality: semantic.CardinalityMany,
}

func momentRow(value any) driver.ContractQueryRow {
	return driver.ContractQueryRow{Attributes: map[core.CanonicalID]any{momentAttribute: value}}
}

func momentDetail(t *testing.T, value any) *validationread.Detail {
	t.Helper()
	detail, err := validationread.NewDetail(
		momentSemantics, orderRelation, momentData,
		[]driver.ContractQueryRow{momentRow(value)}, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

// TestAMomentIsNotReadAsACalendarDate pins the refusal that makes the
// `unsupported` read-back honest. The reader refuses a moment for a date input
// before it looks at the value at all: `std.datetime` is not a calendar date
// kind, so the attribute is not answered as a day. The refusal names the
// attribute rather than the time of day, which is the more precise stop —
// nothing about the value could make the answer a day.
func TestAMomentIsNotReadAsACalendarDate(t *testing.T) {
	detail := momentDetail(t, time.Date(2026, 4, 1, 23, 30, 0, 0, time.UTC))
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	day, err := one.ReadDate(momentAttribute)
	if err == nil {
		t.Fatalf("a moment was read as a calendar date: %+v", day)
	}
	// The refusal names the attribute and says it is not a calendar date, so a
	// reader learns which declaration to change.
	if !strings.Contains(err.Error(), "not declared as a calendar date") {
		t.Fatalf("the refusal does not say the attribute is not a calendar date: %v", err)
	}
}

// TestAMomentAtMidnightIsAlsoRefused pins that the refusal is not about a
// non-midnight time. Turning a moment into a calendar date requires a time
// zone. Even a moment at midnight UTC can fall on a different date elsewhere.
func TestAMomentAtMidnightIsAlsoRefused(t *testing.T) {
	detail := momentDetail(t, time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC))
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.ReadDate(momentAttribute); err == nil || !strings.Contains(err.Error(), "not declared as a calendar date") {
		t.Fatalf("ReadDate at midnight: %v, want the calendar-date declaration error", err)
	}
}

func TestAMomentIsRefusedAsNumberAndTruth(t *testing.T) {
	detail := momentDetail(t, time.Date(2026, 4, 1, 23, 30, 0, 0, time.UTC))
	one, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := one.ReadNumber(momentAttribute); err == nil {
		t.Fatal("a moment was read as a number")
	}
	if _, err := one.ReadTruth(momentAttribute); err == nil {
		t.Fatal("a moment was read as a truth")
	}
}
