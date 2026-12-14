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

// The declared type of an attribute decides how a value of an `any` input is
// read: a number column is a number however the driver spelled it, a truth
// column is a truth, and a text column is a text even when its text spells a
// number. This is the same authority the other readers use, so a value of an
// any input keeps its declared type instead of a guess from the spelling.
func TestAnyReadingKeepsTheDeclaredType(t *testing.T) {
	const (
		thingID  core.CanonicalID = "organization.probe.things"
		amountID core.CanonicalID = "organization.thing.amount"
		flagID   core.CanonicalID = "organization.thing.flag"
		codeID   core.CanonicalID = "organization.thing.code"
	)
	data := semantic.Data{ID: "organization.thing", Attributes: []semantic.Attribute{
		{ID: amountID, Symbol: "amount", TypeRef: "std.decimal"},
		{ID: flagID, Symbol: "flag", TypeRef: "std.boolean"},
		{ID: codeID, Symbol: "code", TypeRef: "std.identifier"},
	}}
	relation := semantic.Relation{ID: thingID, Symbol: "things", Target: "organization.thing", Cardinality: semantic.CardinalityMany}
	semantics := []semantic.Namespace{
		{ID: "organization", Data: []semantic.Data{data}},
		{ID: "std", Types: []semantic.Type{
			{ID: "std.decimal", Kind: semantic.TypePrimitive},
			{ID: "std.boolean", Kind: semantic.TypePrimitive},
			{ID: "std.identifier", Kind: semantic.TypePrimitive},
		}},
	}
	detail, err := validationread.NewDetail(semantics, relation, data,
		[]driver.ContractQueryRow{{Attributes: map[core.CanonicalID]any{
			// The driver hands back the text of the column for all three. The
			// declared type, not the spelling, says what each value is.
			amountID: "10.000",
			flagID:   "false",
			codeID:   "7",
		}}}, validationeval.CoverageComplete)
	if err != nil {
		t.Fatal(err)
	}
	row, err := detail.Row(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name      string
		attribute core.CanonicalID
		want      semantic.OperatorInput
	}{
		{"a decimal column spelled with decimals", amountID, semantic.OperatorInputNumber},
		{"a boolean column spelled as a truth", flagID, semantic.OperatorInputTruth},
		{"a text column spelled as a number", codeID, semantic.OperatorInputText},
	} {
		reading, err := row.ReadAny(tc.attribute)
		if err != nil {
			t.Fatalf("%s was refused: %v", tc.name, err)
		}
		if reading.State != validationeval.ValuePresent {
			t.Fatalf("%s state=%q, want present", tc.name, reading.State)
		}
		if reading.Value.Type != tc.want {
			t.Fatalf("%s type=%q, want %q", tc.name, reading.Value.Type, tc.want)
		}
	}
	// The values keep their declared types: the decimal is the number ten, the
	// boolean is false, and the identifier is the text "7".
	amount, err := row.ReadAny(amountID)
	if err != nil {
		t.Fatal(err)
	}
	if amount.Value.Number.Cmp(big.NewRat(10, 1)) != 0 {
		t.Fatalf("amount=%s, want 10", amount.Value.Number.RatString())
	}
	flag, err := row.ReadAny(flagID)
	if err != nil {
		t.Fatal(err)
	}
	if *flag.Value.Truth {
		t.Fatal("flag reads true, want false")
	}
	code, err := row.ReadAny(codeID)
	if err != nil {
		t.Fatal(err)
	}
	if *code.Value.Text != "7" {
		t.Fatalf("code=%q, want the text 7", *code.Value.Text)
	}
}
