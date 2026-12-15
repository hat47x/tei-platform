package validationread_test

import (
	"math/big"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// Exercise the public row reader rather than a separate type inference helper.
func TestAnyReadingRejectsUnsupportedRepresentations(t *testing.T) {
	const attribute core.CanonicalID = "probe.row.value"
	day, err := semantic.ParseCalendarDate("2026-04-01")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		typ  core.CanonicalID
		raw  any
	}{
		{"calendar date", "std.date", day},
		{"calendar date as text", "std.date", "2026-04-01"},
		{"moment", "std.datetime", time.Date(2026, 4, 1, 23, 30, 0, 0, time.UTC)},
		{"inexact number", "std.decimal", float64(0.5)},
		{"nil rational", "std.decimal", (*big.Rat)(nil)},
		{"unsupported text value", "std.identifier", struct{}{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := semantic.Data{ID: "probe.row", Attributes: []semantic.Attribute{
				{ID: attribute, Symbol: "value", TypeRef: tc.typ},
			}}
			relation := semantic.Relation{ID: "probe.rows", Symbol: "rows", Target: data.ID, Cardinality: semantic.CardinalityMany}
			semantics := []semantic.Namespace{
				{ID: "std", Types: []semantic.Type{{ID: tc.typ, Kind: semantic.TypePrimitive}}},
				{ID: "probe", Data: []semantic.Data{data}},
			}
			detail, err := validationread.NewDetail(semantics, relation, data,
				[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{attribute: tc.raw}}},
				validationeval.CoverageComplete)
			if err != nil {
				t.Fatal(err)
			}
			row, err := detail.Row(0)
			if err != nil {
				t.Fatal(err)
			}
			if reading, err := row.ReadAny(attribute); err == nil {
				t.Fatalf("unsupported representation was accepted: %+v", reading)
			}
		})
	}
}
