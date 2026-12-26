package applicationview

import (
	"errors"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// The Owner decision for a moment (#8981) accepts only an RFC3339 instant with
// an offset. The command input check now states the same rule as the digest,
// so a timezone-less wall clock is refused as INVALID_COMMAND_INPUT with the
// field name before the save is attempted.
func TestCheckCommandValueRequiresAnOffsetForStdDatetime(t *testing.T) {
	accepted := []string{"2026-12-24T09:30:00Z", "2026-12-24T09:30:00+09:00"}
	for _, value := range accepted {
		if err := checkDeclared("std.datetime", value, nil); err != nil {
			t.Fatalf("%q has an offset and was refused: %v", value, err)
		}
	}
	refused := []string{"2026-12-24T09:30", "2026-12-24T09:30:00", "2026-12-24"}
	for _, value := range refused {
		if err := checkDeclared("std.datetime", value, nil); err == nil {
			t.Fatalf("%q has no offset and was accepted by the input check", value)
		}
	}
}

// Go parses these, but no number or day of the calendar is written this way.
func TestCheckCommandValueRefusesWhatOnlyGoReads(t *testing.T) {
	for typ, values := range map[core.CanonicalID][2][]string{
		"std.decimal":  {{"0", "-1.50"}, {"1e3", "1_000", "NaN", "nan", "Inf", "-Infinity"}},
		"std.money":    {{"0"}, {"NaN"}},
		"std.date":     {{"0001-01-01", "9999-12-31"}, {"0000-12-31"}},
		"std.datetime": {{"0001-01-01T00:00:00Z"}, {"0000-12-31T23:59:59Z", "0001-01-01T00:00:00+09:00"}},
	} {
		for _, value := range values[0] {
			if err := checkDeclared(typ, value, nil); err != nil {
				t.Errorf("%s %s: %v", typ, value, err)
			}
		}
		for _, value := range values[1] {
			if err := checkDeclared(typ, value, nil); err == nil {
				t.Errorf("%s accepted %s", typ, value)
			}
		}
	}
}

func checkDeclared(typeRef core.CanonicalID, value string, types map[core.CanonicalID]semantic.Type) error {
	if _, _, refusal := checkInput(ir.World{}, nil, "", typeRef, value, nil, types); refusal != "" {
		return errors.New(refusal)
	}
	return nil
}

// An update stores what the caller sent, and asks the column only about a value
// that differs from the one the row was read with.
func TestAnUpdateChecksOnlyAChangedValueAgainstItsColumn(t *testing.T) {
	width, precision, scale, declared := 5, 12, 3, 3
	column := func(name string, storage persistence.StorageType) persistence.ColumnMapping {
		return persistence.ColumnMapping{Attribute: core.CanonicalID("s.d." + name), Column: name, Storage: storage, Nullability: persistence.Optional}
	}
	code, amount := column("code", persistence.StorageVarchar), column("amount", persistence.StorageDecimal)
	code.MaxLength, amount.Precision, amount.Scale = &width, &precision, &scale
	world := ir.World{Persistence: []persistence.Mapping{{SemanticData: "s.d", Columns: []persistence.ColumnMapping{
		code, amount, column("clock", persistence.StorageVarchar), column("day", persistence.StorageDate),
		column("note", persistence.StorageText), column("name", persistence.StorageText), column("owner", persistence.StorageInt64),
	}}}, Semantics: []semantic.Namespace{{ID: "s", Data: []semantic.Data{{ID: "s.d", Attributes: []semantic.Attribute{
		{ID: "s.d.note", Symbol: "note", TypeRef: "std.text", MaxLength: &declared},
		{ID: "s.d.name", Symbol: "name", TypeRef: "std.text", Required: true},
	}}}}}}
	for _, c := range []struct {
		kind             semantic.DataEffectKind
		name, typ        string
		read, value      string
		stored, sentence string
		null             bool
	}{
		{"update", "clock", "std.time", "9:05", "9:05", "9:05", "", false},
		{"update", "clock", "std.time", "", "", "", "値が空です", false},
		{"update", "clock", "std.time", "9:05", "9:06", "9:06", "", false},
		{"update", "amount", "std.decimal", "1.2345", "1.2345", "1.2345", "", false},
		{"update", "amount", "std.decimal", "1.234", "1.2345", "1.2345", "1.2345は全体12桁・小数3桁に収まりません", false},
		{"update", "amount", "std.decimal", "NaN", "NaN", "NaN", "NaNは数値ではありません", false},
		{"update", "code", "std.text", "ABCDEFG", "ABCDEFG", "ABCDEFG", "", false},
		{"update", "code", "std.text", "ABCDE", "ABCDEF", "ABCDEF", "ABCDEFは5文字を超えています", false},
		{"update", "day", "std.date", "2026-12-26", "", "", "値が空です", false},
		// The text column has no width; the attribute declares three characters.
		{"update", "note", "std.text", "ABCD", "ABCD", "ABCD", "", false},
		{"update", "note", "std.text", "ABC", "ABCD", "ABCD", "ABCDは3文字を超えています", false},
		{"create", "note", "std.text", "", "ABCD", "ABCD", "ABCDは3文字を超えています", false},
		// A required text cannot be emptied; one stored empty may be sent back.
		{"update", "name", "std.text", "Ada", "", "", "値が空です", false},
		{"update", "name", "std.text", "", "", "", "", false},
		{"update", "note", "std.text", "ABC", "", "", "", false},
		// An identifier kept as a number is still asked for a number.
		{"update", "owner", "std.identifier", "X-1", "X-1", "X-1", "X-1は整数ではありません", false},
		{"update", "owner", "std.identifier", "7", "7", "7", "", false},
		{"create", "clock", "std.time", "9:05", "9:05", "09:05", "", false},
		{"create", "amount", "std.decimal", "1.2345", "1.2345", "1.2345", "1.2345は全体12桁・小数3桁に収まりません", false},
		{"create", "day", "std.date", "", "", "", "", true},
	} {
		attribute := core.CanonicalID("s.d." + c.name)
		stored, null, sentence := checkInput(world, &CommandEffect{Kind: string(c.kind), Data: "s.d"}, attribute, core.CanonicalID(c.typ), c.value,
			map[string]string{"expected:" + string(attribute): c.read}, nil)
		if stored != c.stored || null != c.null || sentence != c.sentence {
			t.Errorf("%s %s read %q sent %q: %q null=%v %q", c.kind, c.name, c.read, c.value, stored, null, sentence)
		}
	}
}
