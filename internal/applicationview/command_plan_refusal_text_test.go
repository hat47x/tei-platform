package applicationview

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
)

// An entrance returns the reason to the caller, so it never repeats the value.
func TestInputRefusalNeverRepeatsTheValue(t *testing.T) {
	for _, typ := range []core.CanonicalID{"std.integer", "std.decimal", "std.money", "std.boolean", "std.date", "std.datetime", "std.time"} {
		_, _, sentence := checkInput(ir.World{}, nil, "s.d.a", typ, "typed-by-mistake", nil, nil)
		if sentence == "" || strings.Contains(sentence, "typed-by-mistake") {
			t.Errorf("%s: %q, want a refusal without the value", typ, sentence)
		}
	}
	width, precision, scale := 5, 12, 3
	column := &persistence.ColumnMapping{Storage: persistence.StorageDecimal, MaxLength: &width, Precision: &precision, Scale: &scale}
	for code, want := range map[operations.InputValueRefusalCode]string{
		operations.InputValueTooLong:    "5文字を超えています",
		operations.InputValueDoesNotFit: "全体12桁・小数3桁に収まりません",
	} {
		if got := refusalSentence(code, column); got != want {
			t.Errorf("%s: %q, want %q", code, got, want)
		}
	}
}
