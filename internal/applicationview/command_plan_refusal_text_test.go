package applicationview

import (
	"strings"
	"testing"

	"tei/internal/core"
)

// An entrance returns the reason to the caller, so it never repeats the value.
func TestCheckCommandValueNeverRepeatsTheValue(t *testing.T) {
	for _, typ := range []core.CanonicalID{"std.integer", "std.decimal", "std.money", "std.boolean", "std.date", "std.datetime", "std.time"} {
		err := checkCommandValue(typ, "typed-by-mistake", nil)
		if err == nil || strings.Contains(err.Error(), "typed-by-mistake") {
			t.Errorf("%s: %v, want a refusal without the value", typ, err)
		}
	}
}
