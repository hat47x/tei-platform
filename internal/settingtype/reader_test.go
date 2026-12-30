package settingtype

import "testing"

// A declared type accepts a value that reads as that type.
func TestCheckAcceptsValuesOfTheDeclaredTypes(t *testing.T) {
	cases := []struct {
		typeName string
		text     string
	}{
		{"std.text", "任意の本文"},
		{"std.text", ""}, // the empty text is a text
		{"std.integer", "42"},
		{"std.integer", "-7"},
		{"std.decimal", "3.5"},
		{"std.decimal", "-0.25"},
		{"std.boolean", "true"},
		{"std.boolean", "false"},
		{"std.code", "damaged"},
		{"std.identifier", "return_reason"},
		{"std.date", "2026-12-10"},
		{"std.time", "09:30:00"},
		{"std.datetime", "2026-12-10T09:30:00Z"},
		{"std.money", "1200 JPY"},
		{"std.json", `{"threshold": 5}`},
		{"std.json", " true "},
		{"std.binary", "SGVsbG8="},
	}
	for _, c := range cases {
		if refusal := Check(c.typeName, "sample", c.text); refusal != nil {
			t.Errorf("type=%s text=%q: %v", c.typeName, c.text, refusal)
		}
	}
}

// A value that does not read as its declared type is refused.
func TestCheckRefusesMismatchedValues(t *testing.T) {
	cases := []struct {
		typeName string
		text     string
	}{
		{"std.integer", "3.5"},
		{"std.integer", "1,000"},
		{"std.decimal", "abc"},
		{"std.decimal", "Inf"},
		{"std.decimal", "1p5"},
		{"std.money", "Inf JPY"},
		{"std.money", "1200 1?x"},
		{"std.json", "not json"},
		{"std.json", `{"a": 1} {"b": 2}`},
		{"std.boolean", "yes"},
		{"std.code", "two words"},
		{"std.code", ""},
		{"std.identifier", "9th"},
		{"std.identifier", "with space"},
		{"std.date", "2026/12/10"},
		{"std.time", "9:30"},
		{"std.datetime", "2026-12-10 09:30:00"},
		{"std.money", "1200"},
		{"std.money", "1200 JPY extra"},
		{"std.json", `{"unbalanced": `},
		{"std.binary", "not base64!!"},
	}
	for _, c := range cases {
		refusal := Check(c.typeName, "sample", c.text)
		if refusal == nil {
			t.Errorf("type=%s text=%q was accepted", c.typeName, c.text)
		}
	}
}

// The refusal never quotes the value: it names the setting, the type and the
// shape, so a secret's value cannot leak into a diagnostic.
func TestRefusalNeverQuotesTheValue(t *testing.T) {
	refusal := Check("std.integer", "api_threshold", "S3cret-Value-912")
	if refusal == nil {
		t.Fatal("a non-integer was accepted")
	}
	if refusal.Setting != "api_threshold" || refusal.Type != "std.integer" {
		t.Fatalf("refusal=%+v", refusal)
	}
	for _, leak := range []string{"S3cret", "Value-912"} {
		if refusal.Error() == "" || contains(refusal.Error(), leak) {
			t.Fatalf("refusal quotes the value: %q", refusal.Error())
		}
	}
}

func contains(haystack string, needle string) bool {
	return len(needle) > 0 && len(haystack) >= len(needle) &&
		indexOf(haystack, needle) >= 0
}

func indexOf(haystack string, needle string) int {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return i
		}
	}
	return -1
}

// A type the dictionary does not know is refused: a typo'd type name must not
// pass unchecked.
func TestCheckRefusesAnUnknownType(t *testing.T) {
	refusal := Check("std.texter", "note", "任意の本文")
	if refusal == nil {
		t.Fatal("an unknown type was accepted")
	}
	if refusal.Detail != "the type dictionary does not know this type, so no value can be checked against it" {
		t.Fatalf("detail=%q", refusal.Detail)
	}
}
