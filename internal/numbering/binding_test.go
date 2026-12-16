package numbering_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/numbering"
	"tei/internal/semantic"
)

func numberingWorld() ir.World {
	return ir.World{Semantics: []semantic.Namespace{{
		ID: "seq",
		Data: []semantic.Data{{
			ID: "seq.number",
			Attributes: []semantic.Attribute{
				{ID: "seq.number.counter", TypeRef: "std.integer", Role: numbering.RoleCounter},
				{ID: "seq.number.digits", TypeRef: "std.integer", Role: numbering.RoleDigits},
				{ID: "seq.number.prefix", TypeRef: "std.text", Role: numbering.RolePrefix},
				{ID: "seq.number.check", TypeRef: "std.code", Role: numbering.RoleCheck},
				{ID: "seq.number.overflow", TypeRef: "std.code", Role: numbering.RoleOverflow},
				{ID: "seq.number.date_part", TypeRef: "std.code", Role: numbering.RoleDatePart},
				{ID: "seq.number.reset", TypeRef: "std.code", Role: numbering.RoleReset},
				{ID: "seq.number.gaps", TypeRef: "std.code", Role: numbering.RoleGaps},
			},
		}},
	}}}
}

func numberingRow(counter, digits, prefix, check, overflow string) map[core.CanonicalID]string {
	row := map[core.CanonicalID]string{
		"seq.number.counter": counter,
		"seq.number.digits":  digits,
		"seq.number.reset":   "never",
		"seq.number.gaps":    "allowed",
	}
	if prefix != "" {
		row["seq.number.prefix"] = prefix
	}
	if check != "" {
		row["seq.number.check"] = check
	}
	if overflow != "" {
		row["seq.number.overflow"] = overflow
	}
	return row
}

// TestResolveReadsTheDeclaredRoles checks that the binder takes the attributes
// from the declaration.
func TestResolveReadsTheDeclaredRoles(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	if declaration.Counter != "seq.number.counter" || declaration.Digits != "seq.number.digits" {
		t.Fatalf("declaration=%+v", declaration)
	}
	if declaration.Prefix != "seq.number.prefix" {
		t.Fatalf("prefix role lost: %+v", declaration)
	}
}

// TestResolveRefusesAMissingRequiredRole checks that the counter and the digit
// width cannot be omitted.
func TestResolveRefusesAMissingRequiredRole(t *testing.T) {
	world := numberingWorld()
	world.Semantics[0].Data[0].Attributes = world.Semantics[0].Data[0].Attributes[:1]
	if _, err := numbering.Resolve(world, "seq.number"); err == nil {
		t.Fatal("a numbering declaration without a digit width was accepted")
	}
	other := numberingWorld()
	other.Semantics[0].Data[0].ID = "seq.other"
	if _, err := numbering.Resolve(other, "seq.number"); err == nil {
		t.Fatal("an undeclared numbering data was accepted")
	}
}

// TestBindBuildsTheContractAndState checks that one row becomes a contract and
// the counter it holds, and that the contract issues the expected number.
func TestBindBuildsTheContractAndState(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	contract, state, err := declaration.Bind(numberingRow("41", "5", "ORD-", "T", ""))
	if err != nil {
		t.Fatal(err)
	}
	if contract.Digits != 5 || contract.Prefix != "ORD-" || contract.CheckDigit != numbering.CheckDigitModulus10Weighted {
		t.Fatalf("contract=%+v", contract)
	}
	if state.Current != 41 {
		t.Fatalf("state=%+v", state)
	}
	value, next, err := contract.Next(state)
	if err != nil {
		t.Fatal(err)
	}
	if len(value) != len("ORD-")+5+1 {
		t.Fatalf("value=%q", value)
	}
	if next.Current != 42 {
		t.Fatalf("next=%+v", next)
	}
}

// TestBindDefaultsAreNotInventedFromEmptyColumns checks that an empty optional
// column keeps the contract default: no prefix, no check digit, stop at the limit.
func TestBindDefaultsAreNotInventedFromEmptyColumns(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	contract, _, err := declaration.Bind(numberingRow("9", "1", "", "F", ""))
	if err != nil {
		t.Fatal(err)
	}
	if contract.Prefix != "" || contract.CheckDigit != numbering.CheckDigitNone {
		t.Fatalf("contract=%+v", contract)
	}
	if contract.Overflow != "" {
		t.Fatalf("overflow was invented: %q", contract.Overflow)
	}
	if _, _, err := contract.Next(numbering.State{Current: 9}); err == nil {
		t.Fatal("a full counter did not stop at the limit")
	}
}

// TestBindRefusesAWrapRow checks that an existing row asking for a wrap is
// refused, and that "stop" stays accepted.
func TestBindRefusesAWrapRow(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = declaration.Bind(numberingRow("9", "1", "", "", "wrap"))
	if !errors.Is(err, numbering.ErrNumbering) || !strings.Contains(err.Error(), `"wrap" is no longer supported`) {
		t.Fatalf("err=%v", err)
	}
	if _, _, err := declaration.Bind(numberingRow("9", "1", "", "", "stop")); err != nil {
		t.Fatal(err)
	}
}

// TestResetAndGapsHaveNoDefault checks that a declaration or a row leaving
// either unstated is a design error.
func TestResetAndGapsHaveNoDefault(t *testing.T) {
	for _, role := range []string{numbering.RoleReset, numbering.RoleGaps} {
		world := numberingWorld()
		data := &world.Semantics[0].Data[0]
		kept := data.Attributes[:0:0]
		for _, attribute := range data.Attributes {
			if attribute.Role != role {
				kept = append(kept, attribute)
			}
		}
		data.Attributes = kept
		if _, err := numbering.Resolve(world, "seq.number"); err == nil || !strings.Contains(err.Error(), role) {
			t.Fatalf("a declaration without %s: err=%v", role, err)
		}
	}
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range []core.CanonicalID{"seq.number.reset", "seq.number.gaps"} {
		for _, value := range []string{"", "sometimes"} {
			row := numberingRow("1", "4", "", "", "")
			row[column] = value
			if _, _, err := declaration.Bind(row); err == nil {
				t.Fatalf("%s=%q was accepted", column, value)
			}
		}
	}
}

// TestBindReportsUnparsableValues checks that bad rows name the attribute.
func TestBindReportsUnparsableValues(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	cases := []map[core.CanonicalID]string{
		numberingRow("41", "", "", "", ""),
		numberingRow("forty-one", "5", "", "", ""),
		numberingRow("41", "0", "", "", ""),
		numberingRow("41", "5", "", "maybe", ""),
		numberingRow("-1", "5", "", "", ""),
	}
	for index, row := range cases {
		if _, _, err := declaration.Bind(row); err == nil {
			t.Fatalf("case %d was accepted", index)
		}
	}
}

// TestBindSaysHowToMigrateALegacyWrapRowInOneStep checks that a row that asks
// for a wrap in any capitalisation, and also lacks reset and gaps and a counter,
// gets the migration message rather than a message about the missing columns.
func TestBindSaysHowToMigrateALegacyWrapRowInOneStep(t *testing.T) {
	declaration, err := numbering.Resolve(numberingWorld(), "seq.number")
	if err != nil {
		t.Fatal(err)
	}
	for _, overflow := range []string{"wrap", "WRAP", "Wrap"} {
		row := map[core.CanonicalID]string{"seq.number.digits": "4", "seq.number.overflow": overflow}
		_, _, err := declaration.Bind(row)
		if !errors.Is(err, numbering.ErrNumbering) || !strings.Contains(err.Error(), `"wrap" is no longer supported`) {
			t.Fatalf("%s: err=%v", overflow, err)
		}
	}
}

// TestResolveRefusesARoleDeclaredTwice checks that the declaration order never
// picks between two attributes of one numbering role.
func TestResolveRefusesARoleDeclaredTwice(t *testing.T) {
	for _, role := range []string{
		numbering.RoleCounter, numbering.RoleDigits, numbering.RolePrefix, numbering.RoleCheck,
		numbering.RoleOverflow, numbering.RoleDatePart, numbering.RoleReset, numbering.RoleGaps, numbering.RoleRule,
	} {
		world := numberingWorld()
		data := &world.Semantics[0].Data[0]
		data.Attributes = []semantic.Attribute{{ID: "seq.number.first", Role: role}, {ID: "seq.number.second", Role: role}}
		_, err := numbering.Resolve(world, "seq.number")
		if err == nil || !strings.Contains(err.Error(), "on both seq.number.first and seq.number.second") {
			t.Fatalf("%s: err=%v", role, err)
		}
	}
}
