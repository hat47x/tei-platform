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
		}}, {Attributes: map[core.CanonicalID]any{
			amountID: "7",
			flagID:   false,
			codeID:   []byte("7"),
		}}, {Attributes: map[core.CanonicalID]any{
			amountID: int64(7),
			flagID:   []byte("false"),
			codeID:   "false",
		}}, {Attributes: map[core.CanonicalID]any{
			amountID: nil,
			codeID:   "",
		}}, {Attributes: map[core.CanonicalID]any{
			amountID: "not-a-number",
			flagID:   "not-a-truth",
			codeID:   int64(7),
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

	// The same spelling in different columns must not collapse their types.
	for _, index := range []int{1, 2} {
		row, err := detail.Row(index)
		if err != nil {
			t.Fatal(err)
		}
		amount, err := row.ReadAny(amountID)
		if err != nil || amount.State != validationeval.ValuePresent ||
			amount.Value.Type != semantic.OperatorInputNumber || amount.Value.Number == nil ||
			amount.Value.Number.Cmp(big.NewRat(7, 1)) != 0 {
			t.Fatalf("row %d: number reading=%+v err=%v", index, amount, err)
		}
		flag, err := row.ReadAny(flagID)
		if err != nil || flag.State != validationeval.ValuePresent ||
			flag.Value.Type != semantic.OperatorInputTruth || flag.Value.Truth == nil || *flag.Value.Truth {
			t.Fatalf("row %d: truth reading=%+v err=%v", index, flag, err)
		}
		want := "7"
		if index == 2 {
			want = "false"
		}
		code, err := row.ReadAny(codeID)
		if err != nil || code.State != validationeval.ValuePresent ||
			code.Value.Type != semantic.OperatorInputText || code.Value.Text == nil || *code.Value.Text != want {
			t.Fatalf("row %d: text reading=%+v err=%v", index, code, err)
		}
	}

	missing, err := detail.Row(3)
	if err != nil {
		t.Fatal(err)
	}
	null, err := missing.ReadAny(amountID)
	if err != nil || null.State != validationeval.ValueNull {
		t.Fatalf("SQL NULL: reading=%+v err=%v", null, err)
	}
	unfetched, err := missing.ReadAny(flagID)
	if err != nil || unfetched.State != validationeval.ValueNotFetched {
		t.Fatalf("unfetched: reading=%+v err=%v", unfetched, err)
	}
	empty, err := missing.ReadAny(codeID)
	if err != nil || empty.State != validationeval.ValuePresent ||
		empty.Value.Type != semantic.OperatorInputText || empty.Value.Text == nil || *empty.Value.Text != "" {
		t.Fatalf("empty text: reading=%+v err=%v", empty, err)
	}

	invalid, err := detail.Row(4)
	if err != nil {
		t.Fatal(err)
	}
	for _, attribute := range []core.CanonicalID{amountID, flagID, codeID} {
		if reading, err := invalid.ReadAny(attribute); err == nil {
			t.Fatalf("%s: invalid representation was accepted: %+v", attribute, reading)
		}
	}
}
