package applicationview

import (
	"errors"
	"tei/internal/operations"
	"tei/internal/semantic"
	"testing"

	"tei/internal/core"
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
	if _, refusal := operations.CheckInputValue(primitiveTypeOf(typeRef, types), nil, false, value); refusal != "" {
		return errors.New(refusal)
	}
	return nil
}
