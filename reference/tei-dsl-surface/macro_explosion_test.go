package dslsurface

import (
	"fmt"
	"strings"
	"testing"
)

// A chain of macros that each expand to two calls grows exponentially without a
// cycle. The form limit refuses it before the round limit would.
func TestMacroExpansionFormLimitIsRefused(t *testing.T) {
	var b strings.Builder
	b.WriteString("namespace sales\n")
	const levels = 13
	for i := 0; i < levels; i++ {
		fmt.Fprintf(&b, "macro m%d\n  params\n  template\n    m%d\n    m%d\n", i, i+1, i+1)
	}
	fmt.Fprintf(&b, "macro m%d\n  params\n  template\n    data D%d\n      attribute id std.text\n", levels, levels)
	fmt.Fprintf(&b, "m0\n")
	forms, err := Read([]byte(b.String()))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	_, diags := expandMacros(forms)
	if len(diags) != 1 || diags[0].Code != "E_MACRO_EXPLOSION" {
		t.Fatalf("diags = %v", diags)
	}
	if !strings.Contains(diags[0].Message, "4096") {
		t.Fatalf("message = %s", diags[0].Message)
	}
}
