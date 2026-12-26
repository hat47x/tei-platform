package detaildigest

import (
	"strings"
	"testing"
	"time"

	"tei/internal/database/persistence"
)

// momentColumn is the declared storage the moment tests exercise.
func momentColumn() Column {
	return Column{Attribute: "sales.order.recorded_at", Storage: persistence.StorageDateTimeTZ}
}

// TestOneInstantHasOneMomentText is the decision's first requirement: the same
// instant written as a time.Time in any zone and as RFC3339 text with any offset
// must have ONE canonical text. The original offset is not kept, so it cannot
// change the digest.
func TestOneInstantHasOneMomentText(t *testing.T) {
	instant := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	inputs := map[string]any{
		"time.Time in UTC":  instant,
		"time.Time in JST":  instant.In(time.FixedZone("JST", 9*60*60)),
		"time.Time in -05":  instant.In(time.FixedZone("-05", -5*60*60)),
		"RFC3339 Z":         "2026-11-30T12:00:00Z",
		"RFC3339 +09:00":    "2026-11-30T21:00:00+09:00",
		"RFC3339 -05:00":    "2026-11-30T07:00:00-05:00",
		"RFC3339 with .000": "2026-11-30T12:00:00.000Z",
		// More zeros than the canonical precision loses nothing, so it is
		// accepted and trimmed.
		"RFC3339 .0000000": "2026-11-30T12:00:00.0000000Z",
	}
	for name, raw := range inputs {
		canonical, err := CanonicalValue(momentColumn(), raw)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if canonical == nil || *canonical != "2026-11-30T12:00:00.000000Z" {
			t.Fatalf("%s became %v, want the one canonical text 2026-11-30T12:00:00.000000Z", name, canonical)
		}
	}
}

// TestAMicrosecondAndASecondBoundaryStayDistinct is the decision's precision
// requirement: the fixed six digits must keep instants one microsecond apart
// distinct, and a second boundary must split them.
func TestAMicrosecondAndASecondBoundaryStayDistinct(t *testing.T) {
	base := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	texts := map[string]time.Time{
		"base":     base,
		"plus 1us": base.Add(time.Microsecond),
		"plus 1s":  base.Add(time.Second),
	}
	seen := map[string]string{}
	for name, instant := range texts {
		canonical, err := CanonicalValue(momentColumn(), instant)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if previous, ok := seen[*canonical]; ok {
			t.Fatalf("%s and %s share the canonical text %s; the precision lost the difference", previous, name, *canonical)
		}
		seen[*canonical] = name
	}
	if _, ok := seen["2026-11-30T12:00:00.000000Z"]; !ok {
		t.Fatalf("the base instant is not among the canonical texts: %v", seen)
	}
	if _, ok := seen["2026-11-30T12:00:00.000001Z"]; !ok {
		t.Fatalf("one microsecond later is not rendered as the fixed six digits: %v", seen)
	}
}

// TestANullMomentStaysNull pins the NULL arm: SQL NULL is not a refused value.
func TestANullMomentStaysNull(t *testing.T) {
	canonical, err := CanonicalValue(momentColumn(), nil)
	if err != nil {
		t.Fatalf("NULL was refused: %v", err)
	}
	if canonical != nil {
		t.Fatalf("NULL became %q", *canonical)
	}
}

// TestARefusedMomentNamesTheReason pin the decision's refusal list. Every one of
// these is a value the canonical form cannot hold without guessing or rounding,
// so it is refused with the existing value-type code and a message that names
// the cause.
func TestARefusedMomentNamesTheReason(t *testing.T) {
	refused := map[string]string{
		"zone-less text":           "2026-11-30T12:00:00",
		"zone-less with fraction":  "2026-11-30T12:00:00.000",
		"day only":                 "2026-11-30",
		"Go String form":           "2026-11-30 12:00:00 +0000 UTC",
		"space instead of T":       "2026-11-30 12:00:00Z",
		"lowercase t":              "2026-11-30t12:00:00Z",
		"lowercase z":              "2026-11-30T12:00:00z",
		"surrounding whitespace":   " 2026-11-30T12:00:00Z ",
		"leading whitespace":       " 2026-11-30T12:00:00Z",
		"leap second":              "2026-11-30T12:00:60Z",
		"year zero":                "0000-01-01T00:00:00Z",
		"seven digits that differ": "2026-11-30T12:00:00.0000001Z",
		"eight digits that differ": "2026-11-30T12:00:00.00000001Z",
		"empty":                    "",
	}
	for name, text := range refused {
		_, err := CanonicalValue(momentColumn(), text)
		if err == nil {
			t.Fatalf("%s (%q) was accepted; it cannot be canonicalized without guessing or rounding", name, text)
		}
		schemaError, ok := err.(*SchemaError)
		if !ok {
			t.Fatalf("%s refused with %T, want a *SchemaError", name, err)
		}
		if schemaError.Code != "DETAIL_DIGEST_VALUE_TYPE" {
			t.Fatalf("%s refused with code %q, want DETAIL_DIGEST_VALUE_TYPE", name, schemaError.Code)
		}
		if !strings.Contains(schemaError.Message, "a moment column") {
			t.Fatalf("%s message does not name the moment: %q", name, schemaError.Message)
		}
	}

	// A wrong Go type is refused too, and says what arrived.
	if _, err := CanonicalValue(momentColumn(), 42); err == nil {
		t.Fatalf("an int was accepted as a moment")
	}
}

// Review #2 on #9009: the typed and text arms must refuse the same silent loss
// and the parser must not accept a comma fraction, an out-of-range offset, or
// a year that only becomes 0001 after the UTC conversion.
func TestMomentRefusesRoundingAndOutOfRangeInput(t *testing.T) {
	refused := map[string]any{
		"time.Time with 100ns": time.Date(2026, 11, 30, 12, 0, 0, 100, time.UTC),
		"comma fraction":       "2026-11-30T12:00:00,0000001Z",
		"offset +24:00":        "2026-11-30T12:00:00+24:00",
		"offset minute 60":     "2026-11-30T12:00:00+00:60",
		"input year 0000":      "0000-12-31T23:00:00-02:00",
		"text before 0001 UTC": "0001-01-01T00:00:00+09:00",
		"text after 9999 UTC":  "9999-12-31T23:59:59-05:00",
	}
	for name, raw := range refused {
		if _, err := CanonicalValue(momentColumn(), raw); err == nil {
			t.Fatalf("%s (%#v) was accepted; it would be rounded or misread", name, raw)
		}
	}

	// Controls: a whole microsecond in time.Time and a valid boundary offset
	// remain acceptable; this is not a blanket refusal.
	ok := map[string]any{
		"time.Time one microsecond": time.Date(2026, 11, 30, 12, 0, 0, 1000, time.UTC),
		"offset +23:59":             "2026-11-30T12:00:00+23:59",
	}
	for name, raw := range ok {
		canonical, err := CanonicalValue(momentColumn(), raw)
		if err != nil || canonical == nil {
			t.Fatalf("%s was refused: %v", name, err)
		}
	}
}

// A stored moment before the years a caller may write still has one text, so the
// digest compares it, as it does a stored day. One after them is refused: a save
// may not be able to read it back.
func TestAStoredMomentBeforeTheWritableYearsIsCompared(t *testing.T) {
	first := time.Date(1, 1, 1, 0, 0, 0, 0, time.FixedZone("JST", 9*60*60))
	for want, instant := range map[string]time.Time{
		"0000-12-31T15:00:00.000000Z":  first,
		"0000-12-31T15:00:00.000001Z":  first.Add(time.Microsecond),
		"-0001-01-02T00:00:00.000000Z": time.Date(-1, 1, 2, 0, 0, 0, 0, time.UTC),
		"9999-12-31T23:59:59.999999Z":  time.Date(9999, 12, 31, 23, 59, 59, 999999000, time.UTC),
	} {
		canonical, err := CanonicalValue(momentColumn(), instant)
		if err != nil || canonical == nil || *canonical != want {
			t.Errorf("%v became %v (%v), want %s", instant, canonical, err, want)
		}
	}
	if _, err := CanonicalValue(momentColumn(), time.Date(9999, 12, 31, 19, 0, 0, 0, time.FixedZone("-05", -5*60*60))); err == nil {
		t.Error("a stored moment in the UTC year 10000 was accepted")
	}
}
