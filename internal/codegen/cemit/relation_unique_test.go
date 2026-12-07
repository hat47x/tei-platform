package cemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/semantic"
)

const (
	uniqueRel      = "sales.order.lines"
	uniqueAttr     = "sales.order_line.line_number"
	uniqueRuleName = "sales.order.lines.line_number_unique"
)

// uniqueRules returns the rule and its shape. A relation-unique rule reads a
// relation and its key; it resolves no value type.
func uniqueRules() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: uniqueRuleName, Kind: semantic.ValidationRelationUnique,
			Attribute: uniqueAttr, Relation: uniqueRel,
		},
	}}
}

// TestCemitRelationUniqueFilesAndRecords checks what the emitted bundle says
// about a relation rule: its own reader, its own standard part, the relation
// number it reads, and that no value code is present.
func TestCemitRelationUniqueFilesAndRecords(t *testing.T) {
	out := cemit.Emit(cemit.Input{Prefix: "order", Rules: uniqueRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header, source := string(out.File("order_rules.h")), string(out.File("order_rules.c"))
	for _, want := range []string{"tei_unique_key", "tei_unique_read_fn", "tei_unique_relation_read_fn", "tei_check_relation_unique"} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	// A relation rule carries no value code: keys are compared by content.
	for _, unwanted := range []string{"tei_decimal_from_text", "tei_date_from_text", "tei_check_required_if"} {
		if strings.Contains(source, unwanted) {
			t.Errorf("a relation-only bundle carries value code %q", unwanted)
		}
	}
	if !strings.Contains(header, "tei_status order_rules_sales_order_lines_line_number_unique_check(") {
		t.Fatalf("the check is not declared with its relation reader:\n%s", header)
	}
	// The relation rule reads the relation, not an attribute: the check
	// receives the relation and its key as its own parameters, so the emitted
	// text names them as parameters rather than as attribute macros.
	if !strings.Contains(source, "tei_check_relation_unique(read, ctx, relation, attribute,") {
		t.Fatalf("the check does not pass the relation and its key: %s", source)
	}
	for _, trace := range out.Trace {
		if err := trace.Validate(); err != nil {
			t.Fatalf("trace: %v", err)
		}
	}
}

// TestCemitRelationUniqueDiagnostics lists the ways a relation rule is refused
// at emission.
func TestCemitRelationUniqueDiagnostics(t *testing.T) {
	noRelation := uniqueRules()[0]
	noRelation.Validation.Relation = ""
	withCompared := uniqueRules()[0]
	withCompared.Validation.Compared = "sales.order_line.other"
	for _, tc := range []struct {
		name  string
		rules []cemit.Rule
		want  string
	}{
		{"the rule names no relation", []cemit.Rule{noRelation}, "INVALID_RULE_SHAPE"},
		{"the rule names a compared attribute", []cemit.Rule{withCompared}, "INVALID_RULE_SHAPE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := cemit.Emit(cemit.Input{Rules: tc.rules})
			if out.Err() == nil || len(out.Files)+len(out.Trace)+len(out.Bindings) != 0 {
				t.Fatalf("expected a diagnostic and no output, got %+v", out)
			}
			found := false
			for _, diagnostic := range out.Diagnostics {
				found = found || diagnostic.Code == cemit.Writer+"/"+tc.want
			}
			if !found {
				t.Fatalf("wanted %s, got %+v", tc.want, out.Diagnostics)
			}
		})
	}
}
