package validationeval

import (
	"testing"

	"tei/internal/semantic"
)

func TestBuiltinTextNonEmpty(t *testing.T) {
	empty, space := "", " "
	var single, every NamedImplementation
	for _, impl := range BuiltinImplementations() {
		switch impl.ID {
		case "tei.text.non-empty":
			single = impl
		case "tei.text.every-non-empty":
			every = impl
		}
	}
	if single.Values == nil || every.ValueRows == nil {
		t.Fatal("missing registered text predicates")
	}
	for _, tc := range []struct {
		text *string
		want bool
	}{{&empty, false}, {&space, true}} {
		got, err := single.Values(map[string]semantic.OperatorValue{"value": {Text: tc.text}})
		if err != nil || got != tc.want {
			t.Fatalf("text %q: got %v, %v; want %v", *tc.text, got, err, tc.want)
		}
	}
	if _, err := single.Values(nil); err == nil {
		t.Fatal("missing input accepted")
	}
	blank := RowValueReading{State: ValuePresent, Value: semantic.OperatorValue{Text: &empty}}
	whitespace := RowValueReading{State: ValuePresent, Value: semantic.OperatorValue{Text: &space}}
	missing := RowValueReading{State: ValueNull}
	unread := RowValueReading{State: ValueNotFetched}
	for _, tc := range []struct {
		rows []RowValueReading
		want Tri
	}{
		{nil, TriYes}, {[]RowValueReading{whitespace}, TriYes}, {[]RowValueReading{missing}, TriMaybe},
		{[]RowValueReading{unread, whitespace}, TriMaybe}, {[]RowValueReading{unread, blank}, TriNo},
		{[]RowValueReading{blank, missing}, TriNo},
	} {
		got, err := every.ValueRows(map[string][]RowValueReading{"value": tc.rows})
		if err != nil || got != tc.want {
			t.Fatalf("rows %#v: got %v, %v; want %v", tc.rows, got, err, tc.want)
		}
	}
	if _, err := every.ValueRows(map[string][]RowValueReading{"value": {blank, {State: ValuePresent}}}); err == nil {
		t.Fatal("refutation masked an invalid reader value")
	}
}
