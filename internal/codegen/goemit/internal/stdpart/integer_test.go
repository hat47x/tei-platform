package stdpart

import "testing"

// The integer parser reads whole numbers only. A value the type cannot carry
// is an error, never a rounded number.
func TestParseIntegerAcceptsWholeNumbers(t *testing.T) {
	for _, text := range []string{"0", "3", "-1", "12345678901234567890", "-12345678901234567890"} {
		value, err := ParseInteger(text)
		if err != nil {
			t.Fatalf("%q was refused: %v", text, err)
		}
		if value == nil {
			t.Fatalf("%q produced no value", text)
		}
		if !value.IsInt() {
			t.Fatalf("%q produced %v, which is not an integer", text, value)
		}
	}
}

func TestParseIntegerRefusesWhatAnIntegerCannotCarry(t *testing.T) {
	for _, text := range []string{"", "-", "1.5", "5.", ".5", "1e3", "1,000", "+1", " 1", "1 ", "007", "0x10", "abc", "1/2"} {
		if value, err := ParseInteger(text); err == nil {
			t.Fatalf("%q was read as %v", text, value)
		}
	}
}

// The message names what an integer is, so a caller can correct the input
// without reading the source.
func TestTheIntegerRefusalNamesTheForm(t *testing.T) {
	_, err := ParseInteger("1.5")
	if err == nil {
		t.Fatal("a fraction was accepted")
	}
	if got := err.Error(); got == "" || !contains(got, "integer") {
		t.Fatalf("the refusal does not say what an integer is: %q", got)
	}
}

func contains(text, part string) bool {
	return len(text) >= len(part) && (text == part || indexOf(text, part) >= 0)
}

func indexOf(text, part string) int {
	for i := 0; i+len(part) <= len(text); i++ {
		if text[i:i+len(part)] == part {
			return i
		}
	}
	return -1
}
