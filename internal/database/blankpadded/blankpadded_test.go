package blankpadded

import (
	"reflect"
	"testing"
)

func TestValuesRemovesOnlyThePaddingOfMarkedColumns(t *testing.T) {
	row := []any{"AB     ", "       ", nil, " AB\t ", "AB\u3000 ", []byte("AB "), "AB ", int64(7)}
	Values(row, []bool{true, true, true, true, true, true, false, true})
	want := []any{"AB", "", nil, " AB\t", "AB\u3000", []byte("AB"), "AB ", int64(7)}
	if !reflect.DeepEqual(row, want) {
		t.Fatalf("row=%#v want %#v", row, want)
	}
}
