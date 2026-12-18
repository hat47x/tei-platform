package syntax_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/validation"
)

// S4 (#4365) asks for a one-factor repair per applicable rejection and for
// surface-only changes (whitespace, newlines, comments, declaration order) to
// keep the authored meaning. The existing pairs cover most rows; these tests
// add the rows they do not. They introduce no second oracle: the canonical
// meaning is already compared to the S0 fixture by
// TestRuleAuthoringExpectedFixtureCoversImplementedSurfaces, so a variant that
// equals the canonical value inherits that independent expectation.

func TestRuleSurfaceRemainingRejectionsHaveSingleFactorRepairs(t *testing.T) {
	cases := []struct {
		name       string
		broken     string
		brokeWhy   string
		repaired   string
		repairNote string
	}{
		{
			name:       "P-02 empty body",
			broken:     "namespace sales\nrule sales.quantity_positive:\n",
			brokeWhy:   "expected the constrained attribute",
			repaired:   "namespace sales\nrule sales.quantity_positive:\n  sales.order_line.quantity is positive\n",
			repairNote: "the constrained attribute clause is the only addition",
		},
		{
			name:       "P-03 missing predicate",
			broken:     "namespace sales\nrule sales.q: sales.order_line.quantity is\n",
			brokeWhy:   "expected a rule predicate",
			repaired:   "namespace sales\nrule sales.q: sales.order_line.quantity is positive\n",
			repairNote: "the predicate word is the only addition",
		},
		{
			name:       "no declaration",
			broken:     "namespace sales\n",
			brokeWhy:   "declares no rule",
			repaired:   "namespace sales\nrule sales.q: a.b is positive\n",
			repairNote: "the rule declaration is the only addition",
		},
		{
			name:       "nested namespace",
			broken:     "namespace sales.core\nrule sales.core.q: a.b is positive\n",
			brokeWhy:   "must be a top-level canonical id",
			repaired:   "namespace sales\nrule sales.core.q: a.b is positive\n",
			repairNote: "the namespace declaration is the only change",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := syntax.ParseRuleAuthoringFile(tc.broken)
			if err == nil {
				t.Fatal("the broken source was accepted")
			}
			msg, ok := syntax.ErrorMessage(err)
			if !ok || !strings.Contains(msg, tc.brokeWhy) {
				t.Fatalf("refusal reason=%q want %q", msg, tc.brokeWhy)
			}
			file, err := syntax.ParseRuleAuthoringFile(tc.repaired)
			if err != nil {
				t.Fatalf("the one-factor repair (%s) was rejected: %v", tc.repairNote, err)
			}
			if len(file.Rules) == 0 {
				t.Fatal("the repaired source parsed no rule")
			}
		})
	}
}

// The validator refusal for an undeclared relation is repaired by naming the
// declared relation, not by relaxing the rule kind or dropping the scope.
func TestRuleUnknownRelationHasSingleFactorRepair(t *testing.T) {
	const unique = "namespace sales\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number is unique per sales.order.lines\n"
	broken := strings.Replace(unique, "per sales.order.lines", "per sales.order.nope", 1)
	repaired := strings.Replace(broken, "per sales.order.nope", "per sales.order.lines", 1)

	check := func(t *testing.T, src string) []validation.Diagnostic {
		t.Helper()
		return validation.Validate(ruleValidatorWorld(mustRuleNamespace(t, src).Validations...))
	}
	violations := check(t, broken)
	found := false
	for _, d := range violations {
		if d.Code == "UNKNOWN_SEMANTIC_VALIDATION_RELATION" && d.Severity == validation.Error {
			found = true
		}
	}
	if !found {
		t.Fatalf("the undeclared relation was accepted: %v", violations)
	}
	for _, d := range check(t, repaired) {
		if d.Severity == validation.Error {
			t.Fatalf("the one-factor repair was still refused: %s %s", d.Code, d.Message)
		}
	}
	if mustRuleNamespace(t, repaired).Validations[0].Kind != semantic.ValidationRelationUnique {
		t.Fatal("the repair changed the rule kind instead of the relation")
	}
}

// The cross-grammar duplicate is repaired by changing only the candidate rule
// identity while keeping both declarations. This is the row the existing
// validator control did not pair: it validated a single candidate declaration,
// so it could not show that retaining both declarations and fixing one identity
// succeeds.
func TestRuleCrossGrammarDuplicateHasSingleFactorRepair(t *testing.T) {
	const legacySource = "namespace sales\nvalidation sales.order_line.quantity_positive positive {\n    attribute sales.order_line.quantity\n}\n"
	const candidateSource = "namespace sales\nrule sales.order_line.quantity_positive:\n  sales.order_line.quantity is positive\n"
	const repairedID = "sales.order_line.quantity_positive_legacy_pair"

	legacy, err := syntax.NewParser(legacySource).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse legacy: %v", err)
	}
	candidate := mustRuleNamespace(t, candidateSource)
	if len(legacy.Validations) != 1 || len(candidate.Validations) != 1 ||
		!sameValidation(legacy.Validations[0], candidate.Validations[0]) {
		t.Fatal("the two declarations must resolve to the same rule before the repair")
	}

	validate := func(t *testing.T, validations ...semantic.Validation) []validation.Diagnostic {
		t.Helper()
		return validation.Validate(ruleValidatorWorld(validations...))
	}
	duplicate := validate(t, append(append([]semantic.Validation{}, legacy.Validations...), candidate.Validations...)...)
	found := false
	for _, d := range duplicate {
		if d.Code == "DUPLICATE_SEMANTIC_VALIDATION" && d.Severity == validation.Error {
			found = true
		}
	}
	if !found {
		t.Fatalf("the same identity in both grammars was accepted: %v", duplicate)
	}

	repairedSource := strings.Replace(candidateSource, "rule sales.order_line.quantity_positive:", "rule "+repairedID+":", 1)
	repaired := mustRuleNamespace(t, repairedSource).Validations
	combined := append(append([]semantic.Validation{}, legacy.Validations...), repaired...)
	for _, d := range validate(t, combined...) {
		if d.Severity == validation.Error {
			t.Fatalf("the repaired pair was refused: %s %s", d.Code, d.Message)
		}
	}
	if len(combined) != 2 || combined[0].ID == combined[1].ID {
		t.Fatalf("the repaired pair is not two declarations: %#v", combined)
	}
	// The converter must produce the requested identity, not merely some other
	// valid one: an unrelated ID would still avoid the duplicate but would
	// change the rule the author asked for.
	if combined[1].ID != repairedID || combined[1].Symbol != "quantity_positive_legacy_pair" {
		t.Fatalf("repaired identity=%s/%s want %s/quantity_positive_legacy_pair", combined[1].ID, combined[1].Symbol, repairedID)
	}
	// Only the identity may differ; the meaning of the repaired declaration is
	// still the legacy one. Symbol is derived from the identity, so it moves
	// with the ID and is restored with it.
	restored := combined[1]
	restored.ID = combined[0].ID
	restored.Symbol = combined[0].Symbol
	if !sameValidation(combined[0], restored) {
		t.Fatalf("the repair changed more than the identity: %#v vs %#v", combined[0], combined[1])
	}
}

// Surface-only changes must keep the authored meaning. Every variant is
// compared to the canonical ruleAuthoringBoth values and, directly, to the
// identity/kind/attribute/relation the independent S0 fixture declares for
// both rules. The direct comparison keeps the fixture authoritative: a drift
// in the canonical constant cannot silently redefine the expectation.
func TestRuleSurfaceVariationsKeepTheSameMeaning(t *testing.T) {
	canonical := mustRuleNamespace(t, ruleAuthoringBoth).Validations
	if len(canonical) != 2 {
		t.Fatalf("canonical validations=%d, want 2", len(canonical))
	}

	// The two rule surfaces in the fixture declare the same expected value as
	// SF-01 and SF-03, so those rows name the independent expectation once.
	type ruleBinding struct {
		ID        core.CanonicalID        `json:"id"`
		Kind      semantic.ValidationKind `json:"kind"`
		Attribute core.CanonicalID        `json:"attribute"`
		Relation  core.CanonicalID        `json:"relation"`
	}
	bindings := map[string]ruleBinding{}
	fixture := loadRuleExpectedFixture(t)
	for _, group := range fixture.CaseGroups {
		if group.Group != "same-meaning surfaces" {
			continue
		}
		for _, c := range group.Cases {
			if c.ID != "SF-01" && c.ID != "SF-03" {
				continue
			}
			if _, exists := bindings[c.ID]; exists {
				t.Fatalf("duplicate independent binding %s", c.ID)
			}
			var b ruleBinding
			if err := json.Unmarshal(c.Expected, &b); err != nil || b.ID == "" {
				t.Fatalf("%s: invalid independent binding: %v", c.ID, err)
			}
			bindings[c.ID] = b
		}
	}
	if len(bindings) != 2 {
		t.Fatalf("S0 fixture supplied %d bindings, want 2", len(bindings))
	}

	variants := []struct {
		name     string
		source   string
		reversed bool
	}{
		{
			// One factor only: the blank-line count. Layout and token spacing
			// stay canonical so a failure names the factor that moved the meaning.
			name:   "extra blank lines only",
			source: "namespace sales\n\n\nrule sales.order_line.quantity_positive:\n  sales.order_line.quantity is positive\n\n\n\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number is unique per sales.order.lines\n",
		},
		{
			// One factor only: indentation and token spacing, with the canonical
			// line structure.
			name:   "irregular indentation and spacing only",
			source: "namespace sales\n\nrule sales.order_line.quantity_positive:\n    sales.order_line.quantity    is    positive\n\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number  is  unique  per  sales.order.lines\n",
		},
		{
			name:   "CRLF line endings",
			source: strings.ReplaceAll(ruleAuthoringBoth, "\n", "\r\n"),
		},
		{
			name:   "comments with the canonical layout",
			source: "namespace sales\n# the first rule\n\nrule sales.order_line.quantity_positive:\n  # the constrained attribute\n  sales.order_line.quantity is positive\n\n# the second rule\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number is unique per sales.order.lines\n",
		},
		{
			name:     "reversed declaration order",
			reversed: true,
			source:   "namespace sales\n\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number is unique per sales.order.lines\n\nrule sales.order_line.quantity_positive:\n  sales.order_line.quantity is positive\n",
		},
	}

	for _, variant := range variants {
		t.Run(variant.name, func(t *testing.T) {
			got := mustRuleNamespace(t, variant.source).Validations
			if len(got) != len(canonical) {
				t.Fatalf("validations=%d, want %d", len(got), len(canonical))
			}
			if variant.reversed {
				// The declaration list follows the authored order. Without this
				// check a converter that always returned the canonical sequence
				// would pass an identity-only comparison.
				if got[0].ID != canonical[1].ID || got[1].ID != canonical[0].ID {
					t.Fatalf("reversed declarations were not converted in order: %s, %s", got[0].ID, got[1].ID)
				}
			}
			for i, want := range canonical {
				at := i
				if variant.reversed {
					// A longer variant may reorder the declarations; only the
					// identity, not the position, is part of the meaning.
					found := -1
					for j := range got {
						if got[j].ID == want.ID {
							found = j
						}
					}
					if found < 0 {
						t.Fatalf("the variant dropped %s: %#v", want.ID, got)
					}
					at = found
				}
				if !sameValidation(want, got[at]) {
					t.Fatalf("variant changed the meaning of %s:\ncanonical %#v\nvariant   %#v", want.ID, want, got[at])
				}
			}
			// Independent comparison, not a second oracle: the fields come
			// from the S0 fixture rows the rule surface is defined to equal.
			for _, id := range []string{"SF-01", "SF-03"} {
				want := bindings[id]
				found := -1
				for j := range got {
					if got[j].ID == want.ID {
						found = j
					}
				}
				if found < 0 {
					t.Fatalf("%s: the variant dropped the rule the fixture names", id)
				}
				rule := got[found]
				if rule.Kind != want.Kind || rule.Attribute != want.Attribute || rule.Relation != want.Relation {
					t.Fatalf("%s: variant disagrees with the independent fixture:\ngot  %#v\nwant %#v", id, rule, want)
				}
			}
		})
	}
}

// Two fixture rows were previously covered by tests that carried the ID but
// pinned a different input: N-09 named a repeated clause word on the rule
// surface, while the fixture's N-09 is the legacy attribute declaration refused
// at its second role token. EX-15/N-10 ask for an explicit rejection of reordered
// clauses and had no ID-linked assertion. This test links those four rows to
// the surface each one names. The behaviour itself is already tested; this
// supplies the ID-to-case connection without a second expectation.
func TestRuleFixtureRefusalCasesAreLinkedByID(t *testing.T) {
	const duplicateRole = "namespace sales\ndata Order {\n  attribute orderId type std.identifier role business-key role audit-amount\n}\n"
	const reorderedRule = "namespace sales\nrule sales.q: positive is a.b\n"

	groups := map[string]string{
		"EX-13": "static diagnostics",
		"N-09":  "negative references and presence",
		"EX-15": "static diagnostics",
		"N-10":  "negative references and presence",
	}
	fixture := loadRuleExpectedFixture(t)
	seen := map[string]bool{}
	for _, group := range fixture.CaseGroups {
		for _, c := range group.Cases {
			wantedGroup, selected := groups[c.ID]
			if !selected {
				continue
			}
			if seen[c.ID] {
				t.Fatalf("duplicate fixture case %s", c.ID)
			}
			if group.Group != wantedGroup {
				t.Fatalf("%s is in group %q, want %q", c.ID, group.Group, wantedGroup)
			}
			seen[c.ID] = true
			switch c.ID {
			case "EX-13", "N-09":
				var expected struct {
					RejectedAt string `json:"rejectedAt"`
					Code       string `json:"code"`
				}
				if err := json.Unmarshal(c.Expected, &expected); err != nil || expected.RejectedAt != "second role token" {
					t.Fatalf("%s: independent expectation: %+v / %v", c.ID, expected, err)
				}
				if c.ID == "EX-13" && expected.Code != "PARSE_ERROR" {
					t.Fatalf("EX-13: code=%q want PARSE_ERROR", expected.Code)
				}
				_, err := syntax.NewParser(duplicateRole).ParseSemanticFile()
				var diagnostic *syntax.ParseError
				if !errors.As(err, &diagnostic) {
					t.Fatalf("%s: the second role token was not refused as a parse error: %v", c.ID, err)
				}
				if want := strings.LastIndex(duplicateRole, "role "); diagnostic.Pos.Offset != want || !strings.Contains(diagnostic.Msg, "duplicate role option") {
					t.Fatalf("%s: diagnostic=%+v, want offset %d", c.ID, diagnostic, want)
				}
				if _, err := syntax.ParseSemanticFileAnchored(duplicateRole); err == nil {
					t.Fatalf("%s: the anchored path accepted the duplicate role", c.ID)
				}
			case "EX-15", "N-10":
				var expected struct {
					Result string `json:"result"`
				}
				if err := json.Unmarshal(c.Expected, &expected); err != nil || !strings.Contains(expected.Result, "explicit rejection") {
					t.Fatalf("%s: independent expectation: %+v / %v", c.ID, expected, err)
				}
				if _, err := syntax.ParseRuleAuthoringFile(reorderedRule); err == nil {
					t.Fatalf("%s: a reordered clause was silently interpreted", c.ID)
				}
			}
		}
	}
	for id := range groups {
		if !seen[id] {
			t.Errorf("missing selected fixture case %s", id)
		}
	}
}
