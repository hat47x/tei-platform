package cemit_test

import (
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/semantic"
)

const (
	overlapRel      = "organization.members"
	overlapStart    = "organization.membership.starts_on"
	overlapEnd      = "organization.membership.ends_on"
	overlapGroup    = "organization.membership.person"
	overlapRuleName = "organization.membership.periods_do_not_overlap"
)

// overlapRules returns the rule the shared table uses: it groups rows by
// person and does not call a period without a last day open.
func overlapRules() []cemit.Rule {
	return []cemit.Rule{{
		Validation: semantic.Validation{
			ID: overlapRuleName, Kind: semantic.ValidationNoOverlap,
			Attribute: overlapStart, Compared: overlapEnd,
			Relation: overlapRel, GroupBy: overlapGroup,
		},
		AttributeType: "std.date", ComparedType: "std.date",
	}}
}

// TestCemitNoOverlapFilesAndChecks checks what the emitted bundle says about
// a no-overlap rule: its own reader, its own standard part, and that the
// check passes the rule's own facts to the standard body.
func TestCemitNoOverlapFilesAndChecks(t *testing.T) {
	out := cemit.Emit(cemit.Input{Prefix: "members", Rules: overlapRules()})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	header, source := string(out.File("members_rules.h")), string(out.File("members_rules.c"))
	for _, want := range []string{"tei_overlap_row", "tei_overlap_read_fn", "tei_check_no_overlap", "TEI_OVERLAP_MAX_ROWS"} {
		if !strings.Contains(header+source, want) {
			t.Errorf("the emitted bundle has no %q", want)
		}
	}
	if !strings.Contains(header, "tei_status members_rules_organization_membership_periods_do_not_overlap_check(") {
		t.Fatalf("the check is not declared with its relation reader:\n%s", header)
	}
	// The check passes the relation, its two dates, the grouping attribute
	// and the `or open` declaration to the standard body.
	if !strings.Contains(source, "tei_check_no_overlap(read, ctx, TEI_ATTR_ORGANIZATION_MEMBERS, TEI_ATTR_ORGANIZATION_MEMBERSHIP_STARTS_ON, TEI_ATTR_ORGANIZATION_MEMBERSHIP_ENDS_ON, TEI_ATTR_ORGANIZATION_MEMBERSHIP_PERSON, false, true,") {
		t.Fatalf("the check does not pass the rule's own facts:\n%s", source)
	}
	for _, trace := range out.Trace {
		if err := trace.Validate(); err != nil {
			t.Fatalf("trace: %v", err)
		}
	}
}

// TestCemitNoOverlapDiagnostics lists the ways a no-overlap rule is refused
// at emission.
func TestCemitNoOverlapDiagnostics(t *testing.T) {
	noRelation := overlapRules()[0]
	noRelation.Validation.Relation = ""
	badType := overlapRules()[0]
	badType.AttributeType = "std.decimal"
	for _, tc := range []struct {
		name  string
		rules []cemit.Rule
		want  string
	}{
		{"the rule names no relation", []cemit.Rule{noRelation}, "INVALID_RULE_SHAPE"},
		{"the dates are not std.date", []cemit.Rule{badType}, "UNSUPPORTED_TYPE"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := cemit.Emit(cemit.Input{Rules: tc.rules})
			if out.Err() == nil || len(out.Files)+len(out.Trace) != 0 {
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
