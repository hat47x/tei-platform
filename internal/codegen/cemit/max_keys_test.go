package cemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/semantic"
)

// uniqueRuleFor returns a relation-unique rule over the fixture's relation.
func uniqueRuleFor() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: "sales.order.lines.line_number_unique", Kind: semantic.ValidationRelationUnique,
			Attribute: "sales.order_line.line_number", Relation: "sales.order.lines",
		},
	}}
}

// TestGeneratedLimitsMatchTheInput writes the limits the input declares into
// the bundle: a caller sized its memory for them, so the generated arrays
// must be that size, and a bundle without the rule carries no limit at all.
func TestGeneratedLimitsMatchTheInput(t *testing.T) {
	out := cemit.Emit(cemit.Input{Prefix: "order", Rules: uniqueRuleFor(), MaxKeys: 128})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header := string(out.File("order_rules.h"))
	if !strings.Contains(header, "#define TEI_UNIQUE_MAX_KEYS 128") {
		t.Fatalf("the bundle does not carry the declared key limit:\n%s", header)
	}

	// Zero keeps the standard part's default: the standard part's #ifndef
	// stands, so the bundle states no limit of its own. The check looks for
	// the *generated* define (before the standard part's include guard text),
	// so it searches for the two lines only a generated limit writes.
	out = cemit.Emit(cemit.Input{Prefix: "order", Rules: uniqueRuleFor()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header = string(out.File("order_rules.h"))
	if strings.Contains(header, "#define TEI_UNIQUE_MAX_KEYS 128") {
		t.Fatalf("a bundle with no declared limit states one anyway:\n%s", header)
	}
	if !strings.Contains(header, "#ifndef TEI_UNIQUE_MAX_KEYS\n#define TEI_UNIQUE_MAX_KEYS 64") {
		t.Fatalf("the standard part no longer has a default:\n%s", header)
	}
}
