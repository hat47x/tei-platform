package operations

import (
	"regexp"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

var (
	refuse any = struct{}{} // refused before the write
	null   any              // SQL NULL
)

func column(storage persistence.StorageType, null persistence.Nullability, width ...int) persistence.ColumnMapping {
	c := persistence.ColumnMapping{Storage: storage, Nullability: null}
	switch len(width) {
	case 1:
		c.MaxLength = &width[0]
	case 2:
		c.Precision, c.Scale = &width[0], &width[1]
	}
	return c
}

func TestTheSharedValueCheck(t *testing.T) {
	const opt, req = persistence.Optional, persistence.Required
	text, text5 := column(persistence.StorageVarchar, req), column(persistence.StorageVarchar, req, 5)
	number, number12 := column(persistence.StorageDecimal, opt), column(persistence.StorageDecimal, opt, 12, 3)
	whole, day := column(persistence.StorageInt64, opt), column(persistence.StorageDate, opt)
	moment, truth := column(persistence.StorageDateTimeTZ, opt), column(persistence.StorageBoolean, opt)
	for _, c := range []struct {
		primitive     core.CanonicalID
		column        persistence.ColumnMapping
		valueRequired bool
		raw           string
		want          any
	}{
		// Empty: the value rule first, then the column.
		{"std.text", text, true, "", refuse},
		{"std.text", text, false, "", ""},
		{"std.text", text, false, " ", " "},
		{"std.decimal", number, true, " ", refuse},
		{"std.decimal", number, false, "", null},
		{"std.decimal", number, false, " ", refuse},
		{"std.decimal", column(persistence.StorageDecimal, req), false, "", refuse},
		{"std.date", column(persistence.StorageDate, req), false, "", refuse},
		{"std.decimal", number, false, "0", "0"},
		{"std.boolean", truth, false, "false", "false"},
		// Declared text width counts characters, not bytes.
		{"std.text", text5, false, "あいうえお", "あいうえお"},
		{"std.text", text5, false, "あいうえおか", refuse},
		{"std.text", text5, false, "12345", "12345"},
		{"std.text", text5, false, "12345 ", refuse},
		{"std.text", text5, false, "12345  ", refuse},
		{"std.text", text, false, "あいうえおか", "あいうえおか"},
		// Decimal spelling.
		{"std.decimal", number, false, "-1.50", "-1.50"},
		{"std.decimal", number, false, "1e3", refuse},
		{"std.decimal", number, false, "1_000", refuse},
		{"std.decimal", number, false, "0x1p4", refuse},
		{"std.decimal", number, false, "NaN", refuse},
		{"std.decimal", number, false, ".", refuse},
		// Declared decimal width: refuse instead of rounding. Trailing zeros carry no value.
		{"std.decimal", number, false, "1.2345", "1.2345"},
		{"std.decimal", number12, false, "1.234", "1.234"},
		{"std.decimal", number12, false, "1.2340", "1.2340"},
		{"std.decimal", number12, false, "1.2345", refuse},
		{"std.decimal", number12, false, "999999999.999", "999999999.999"},
		{"std.decimal", number12, false, "1000000000", refuse},
		{"std.decimal", number12, false, "0001000000.0", "0001000000.0"},
		// int64
		{"std.integer", whole, false, "9223372036854775807", "9223372036854775807"},
		{"std.integer", whole, false, "9223372036854775808", refuse},
		{"std.integer", whole, false, "1.0", refuse},
		// Date and moment. The year is the UTC year.
		{"std.date", day, false, "0001-01-01", "0001-01-01"},
		{"std.date", day, false, "0000-01-01", refuse},
		{"std.date", day, false, "2026-02-30", refuse},
		{"std.datetime", moment, false, "2026-12-25T09:00:00", refuse},
		{"std.datetime", moment, false, "0001-01-01T09:00:00+09:00", "0001-01-01T00:00:00.000000Z"},
		{"std.datetime", moment, false, "0001-01-01T00:00:00+09:00", refuse},
		{"std.datetime", moment, false, "2026-12-25T09:00:00+16:00", "2026-12-24T17:00:00.000000Z"},
		{"std.datetime", moment, false, "2026-12-25T09:00:00.123456Z", "2026-12-25T09:00:00.123456Z"},
		{"std.datetime", moment, false, "2026-12-25T09:00:00.1234567Z", refuse},
		{"std.datetime", moment, false, "9999-12-31T23:59:59-09:00", refuse},
		{"std.datetime", moment, false, "9999-12-31T23:59:59Z", "9999-12-31T23:59:59.000000Z"},
		{"std.boolean", truth, false, "maybe", refuse},
		// The type decides beside the column: an identifier may be a bigint, a time is kept in a varchar.
		{"std.identifier", whole, false, "", null},
		{"std.identifier", whole, false, "A-1", refuse},
		{"std.identifier", text, false, "", ""},
		{"std.time", column(persistence.StorageVarchar, opt), false, "", null},
		{"std.time", text, false, "", refuse},
		{"std.time", text, false, "09:30", "09:30"},
		{"std.time", text, false, "9:05", "09:05"},
		{"std.time", text, false, "9時", refuse},
		{"std.decimal", number, false, "+", refuse},
		{"std.integer", number12, false, "1.5", refuse},
		{"std.decimal", number12, false, "0.0005", refuse},
		{"std.decimal", number12, false, "-999999999.999", "-999999999.999"},
		{"std.datetime", moment, false, "2026-12-25T09:00:00.1234560Z", "2026-12-25T09:00:00.123456Z"},
	} {
		stored, refusal := CheckInputValue(c.primitive, &c.column, c.valueRequired, c.raw)
		var got any
		if stored != nil {
			got = *stored
		}
		if refusal != nil {
			got = refuse
		}
		// What the check accepts can be typed, one character after another.
		if pattern := regexp.MustCompile(TypingPattern(core.CanonicalID(c.primitive), &c.column)); got != refuse {
			for end := range c.raw + "." {
				if !pattern.MatchString(c.raw[:end]) {
					t.Errorf("%s %q is accepted but cannot be typed past %q (%s)", c.column.Storage, c.raw, c.raw[:end], pattern)
				}
			}
		}
		if got != c.want {
			t.Errorf("%s valueRequired=%v %q = %v (%v), want %v", c.column.Storage, c.valueRequired, c.raw, got, refusal, c.want)
		}
	}
}

// TestTheSharedValueCheckNamesTheRefusalKind: the entrance writes its own
// sentence from a closed kind, so each refusal must carry the kind of the rule
// that stopped it (C13 asked for InputValueRefusal{Code, Detail}).
func TestTheSharedValueCheckNamesTheRefusalKind(t *testing.T) {
	const opt, req = persistence.Optional, persistence.Required
	text, text5 := column(persistence.StorageVarchar, req), column(persistence.StorageVarchar, req, 5)
	number, number12 := column(persistence.StorageDecimal, opt), column(persistence.StorageDecimal, opt, 12, 3)
	whole, day := column(persistence.StorageInt64, opt), column(persistence.StorageDate, opt)
	moment, truth := column(persistence.StorageDateTimeTZ, opt), column(persistence.StorageBoolean, opt)
	for _, c := range []struct {
		primitive     core.CanonicalID
		column        persistence.ColumnMapping
		valueRequired bool
		raw           string
		code          InputValueRefusalCode
	}{
		{"std.text", text, true, "", InputValueRequired},
		{"std.decimal", column(persistence.StorageDecimal, req), false, "", InputValueNotNullable},
		{"std.text", text5, false, "123456", InputValueTooLong},
		{"std.integer", whole, false, "9223372036854775808", InputValueNotAnInteger},
		{"std.decimal", number, false, "1e3", InputValueNotANumber},
		{"std.boolean", truth, false, "maybe", InputValueNotABoolean},
		{"std.date", day, false, "2026-02-30", InputValueNotADate},
		{"std.datetime", moment, false, "2026-12-25T09:00:00", InputValueNotAMoment},
		{"std.time", text, false, "9時", InputValueNotATime},
		{"std.decimal", number12, false, "1.2345", InputValueDoesNotFit},
	} {
		_, refusal := CheckInputValue(c.primitive, &c.column, c.valueRequired, c.raw)
		if refusal == nil || refusal.Code != c.code || refusal.Detail == "" {
			t.Fatalf("%s %q: refusal=%+v, want code %q with a detail", c.primitive, c.raw, refusal, c.code)
		}
	}
}

// TestADigitPastTheDeclarationCannotBeTyped: a screen stops these at the key.
func TestADigitPastTheDeclarationCannotBeTyped(t *testing.T) {
	const opt = persistence.Optional
	text5, number12, whole := column(persistence.StorageVarchar, opt, 5), column(persistence.StorageDecimal, opt, 12, 3), column(persistence.StorageInt64, opt)
	number, moment := column(persistence.StorageDecimal, opt), column(persistence.StorageDateTimeTZ, opt)
	for _, c := range []struct {
		primitive core.CanonicalID
		column    persistence.ColumnMapping
		raw       string
	}{
		{"std.text", text5, "あいうえおか"},
		{"std.text", text5, "12345 "},
		{"std.decimal", number12, "1.2345"},
		{"std.decimal", number12, "1000000000"},
		{"std.decimal", number, "1e"},
		{"std.decimal", number, "1_"},
		{"std.identifier", whole, "1."},
		{"std.datetime", moment, "2026-12-25T09:00:00.1234567"},
		{"std.datetime", moment, "10000"},
	} {
		if pattern := TypingPattern(c.primitive, &c.column); pattern == "" || regexp.MustCompile(pattern).MatchString(c.raw) {
			t.Errorf("%s %q can be typed (%s)", c.primitive, c.raw, pattern)
		}
	}
}

// The database gets varchar(n) from the attribute's max-length when the mapping
// states no width, so the entrance reads the same n. Where both are stated, a
// value has to satisfy both.
func TestAnInputIsHeldToTheDeclaredLengthOfItsAttribute(t *testing.T) {
	const varchar, text = persistence.StorageVarchar, persistence.StorageText
	for _, c := range []struct {
		name              string
		storage           persistence.StorageType
		attribute, column int // 0 states none
		longest           int // 0 is without a limit
	}{
		{"the mapping leaves the width open", varchar, 3, 0, 3},
		{"the column is wider", varchar, 3, 5, 3},
		{"the column is narrower", varchar, 5, 3, 3},
		{"the storage carries no width", text, 3, 0, 3},
		{"only the column states one", varchar, 0, 3, 3},
		{"neither states one", varchar, 0, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			attribute := semantic.Attribute{ID: "shop.item.name"}
			mapped := column(c.storage, persistence.Required)
			mapped.Attribute = attribute.ID
			if c.attribute > 0 {
				attribute.MaxLength = &c.attribute
			}
			if c.column > 0 {
				mapped.MaxLength = &c.column
			}
			world := ir.World{
				Semantics:   []semantic.Namespace{{Data: []semantic.Data{{Attributes: []semantic.Attribute{attribute}}}}},
				Persistence: []persistence.Mapping{{Columns: []persistence.ColumnMapping{mapped}}},
			}
			found := InputColumn(world, attribute.ID, string(c.storage), "")
			for _, raw := range []string{"あいう", "あいうえ", "あいうえおか"} {
				fits := c.longest == 0 || len([]rune(raw)) <= c.longest
				if _, refusal := CheckInputValue("std.text", found, false, raw); (refusal == nil) != fits {
					t.Errorf("save %q: refusal %v, want fits %v", raw, refusal, fits)
				}
				if typed := regexp.MustCompile(TypingPattern("std.text", found)).MatchString(raw); typed != fits {
					t.Errorf("type %q: admitted %v, want %v", raw, typed, fits)
				}
			}
			if stated := world.Persistence[0].Columns[0].MaxLength; (stated == nil) != (c.column == 0) || stated != nil && *stated != c.column {
				t.Errorf("the mapping's own width became %v", stated)
			}
		})
	}
}
