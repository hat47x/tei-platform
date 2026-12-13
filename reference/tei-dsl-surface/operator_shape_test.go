package dslsurface

import (
	"strings"
	"testing"
)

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
