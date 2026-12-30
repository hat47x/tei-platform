package dslsurface

import (
	"strings"
	"testing"
)

func TestOperatorInputKindsAreAccepted(t *testing.T) {
	w, err := lowerSource(t, `namespace sales
operator sales.kinds
  takes num: number
  takes day: date
  takes txt: text
  takes flag: truth
  takes anything: any
  takes present: presence
`)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	op, ok := w.Operators["sales.kinds"]
	if !ok {
		t.Fatalf("operator missing")
	}
	want := map[string]string{
		"num": "number", "day": "date", "txt": "text",
		"flag": "truth", "anything": "any", "present": "presence",
	}
	if len(op.Inputs) != len(want) {
		t.Fatalf("inputs = %d", len(op.Inputs))
	}
	for _, in := range op.Inputs {
		if want[in.Name] != string(in.Type) {
			t.Fatalf("input %s = %q, want %q", in.Name, in.Type, want[in.Name])
		}
	}
}

func TestOperatorInputKindIsRefused(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
operator sales.kinds
  takes value: blob
`)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATOR_INPUT_TYPE" || !strings.Contains(ds.Items[0].Message, "blob") {
		t.Fatalf("err = %v", err)
	}
}

func TestOperatorDuplicateInputNameIsRefused(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
operator sales.within
  takes value: number
  takes value: number
`)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATOR_SHAPE" || !strings.Contains(ds.Items[0].Message, "twice") {
		t.Fatalf("err = %v", err)
	}
}

func TestOperatorWithoutInputIsRefused(t *testing.T) {
	_, err := lowerSource(t, `namespace sales
operator sales.within
`)
	ds, ok := err.(*Diagnostics)
	if !ok || ds.Items[0].Code != "E_OPERATOR_SHAPE" || !strings.Contains(ds.Items[0].Message, "declares no input") {
		t.Fatalf("err = %v", err)
	}
}
