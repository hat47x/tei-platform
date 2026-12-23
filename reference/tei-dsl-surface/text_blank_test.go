package dslsurface

import "testing"

// Expectations are written from the meaning of tei.text.blank: only the empty
// text and U+0020 are blank, and a missing value is blank only because the
// declaration says `absent as empty`.
func TestTextBlankReadsOnlySpacesAsBlank(t *testing.T) {
	const source = `namespace demo
data Item
  attribute code std.text
operator demo.blank
  takes value: text absent as empty
implement demo.blank use tei.text.blank
rule demo.item.code_blank:
  demo.item.code is demo.blank
`
	w, err := lowerSource(t, source)
	if err != nil {
		t.Fatal(err)
	}
	text := func(value string) TypedValue { return TypedValue{Kind: ValueText, Text: value} }
	for _, test := range []struct {
		value TypedValue
		want  string
	}{
		{text(""), StateSatisfied}, {text("       "), StateSatisfied}, {TypedValue{Kind: ValueAbsent}, StateSatisfied},
		{text("P1"), StateNotSatisfied}, {text("\t"), StateNotSatisfied}, {text("\u3000"), StateNotSatisfied},
	} {
		got, err := w.Decide("demo.item.code_blank", Rows{"demo.item": RowSet{
			Rows: []Row{{"demo.item.code": test.value}}, Coverage: CoverageComplete,
		}})
		if err != nil || got.State != test.want {
			t.Errorf("%+v: got %+v, %v; want %s", test.value, got, err, test.want)
		}
	}
}
