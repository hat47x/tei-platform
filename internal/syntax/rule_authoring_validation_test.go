package syntax_test

import (
	"encoding/json"
	"errors"
	"math/big"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/stdlib"
	"tei/internal/syntax"
	"tei/internal/validation"
)

// These cases connect the rule authoring surface to the existing typed meaning:
// semantic.Validation, validation.Validate, and validationeval.Evaluate. No
// evaluator, kind, or validation rule is added here.

func mustRuleNamespace(t *testing.T, src string) semantic.Namespace {
	t.Helper()
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ns, issues := syntax.RuleNamespace(file)
	if len(issues) != 0 {
		t.Fatalf("conversion issues: %v", issues)
	}
	return ns
}

// S2 primary case: the same authored intent becomes the same
// semantic.Validation value the existing grammar produces for the reference
// workspace.
func TestRuleNamespaceMatchesExistingValidationValues(t *testing.T) {
	ns := mustRuleNamespace(t, ruleAuthoringBoth)
	if len(ns.Validations) != 2 {
		t.Fatalf("validations=%d", len(ns.Validations))
	}

	positive := ns.Validations[0]
	wantPositive := semantic.Validation{
		ID:        core.MustCanonicalID("sales.order_line.quantity_positive"),
		Symbol:    "quantity_positive",
		Kind:      semantic.ValidationPositive,
		Attribute: core.MustCanonicalID("sales.order_line.quantity"),
	}
	if !sameValidation(positive, wantPositive) {
		t.Fatalf("positive=%#v want %#v", positive, wantPositive)
	}

	unique := ns.Validations[1]
	wantUnique := semantic.Validation{
		ID:        core.MustCanonicalID("sales.order.lines.line_number_unique"),
		Symbol:    "line_number_unique",
		Kind:      semantic.ValidationRelationUnique,
		Attribute: core.MustCanonicalID("sales.order_line.line_number"),
		Relation:  core.MustCanonicalID("sales.order.lines"),
	}
	if !sameValidation(unique, wantUnique) {
		t.Fatalf("unique=%#v want %#v", unique, wantUnique)
	}
}

// The existing grammar is the independent side of that comparison: it must
// produce exactly the same two values from the reference workspace source.
func TestExistingValidationGrammarProducesTheSameValues(t *testing.T) {
	existing := `namespace sales
validation sales.order_line.quantity_positive positive {
    attribute sales.order_line.quantity
}
validation sales.order.lines.line_number_unique relation-unique {
    relation sales.order.lines
    attribute sales.order_line.line_number
}`
	ns, err := syntax.NewParser(existing).ParseSemanticFile()
	if err != nil {
		t.Fatalf("parse existing: %v", err)
	}
	converted := mustRuleNamespace(t, ruleAuthoringBoth)
	if len(ns.Validations) != len(converted.Validations) {
		t.Fatalf("counts differ: %d vs %d", len(ns.Validations), len(converted.Validations))
	}
	for i := range ns.Validations {
		if !sameValidation(ns.Validations[i], converted.Validations[i]) {
			t.Fatalf("validation %d differs:\nexisting %#v\nrule     %#v", i, ns.Validations[i], converted.Validations[i])
		}
	}
}

// stubSource is the existing evaluator's boundary, implemented by the test.
// It is not a provider and not a second evaluator.
type stubSource struct {
	number    *big.Rat
	numberErr error
	keys      []string
	keysErr   error
}

func (s stubSource) Number(core.CanonicalID) (*big.Rat, error) { return s.number, s.numberErr }
func (s stubSource) RelationKeys(core.CanonicalID, core.CanonicalID) ([]string, error) {
	return s.keys, s.keysErr
}

// M-01..M-03 and M-09: the existing evaluator decides. The surface must not
// pre-chew NULL, unavailable, or empty into a pass.
func TestRuleValidationUsesTheExistingEvaluator(t *testing.T) {
	ns := mustRuleNamespace(t, ruleAuthoringBoth)
	positive := ns.Validations[0]
	unique := ns.Validations[1]
	number := func(value *big.Rat) stubSource { return stubSource{number: value} }
	keys := func(values ...string) stubSource { return stubSource{keys: values} }

	cases := []struct {
		name    string
		rule    semantic.Validation
		src     stubSource
		want    validationeval.Result
		wantErr bool
	}{
		{"EX-01 positive 2", positive, number(big.NewRat(2, 1)), validationeval.ResultSatisfied, false},
		{"EX-02 zero", positive, number(big.NewRat(0, 1)), validationeval.ResultNotSatisfied, false},
		{"EX-03 negative", positive, number(big.NewRat(-1, 1)), validationeval.ResultNotSatisfied, false},
		{"EX-04 null is not zero", positive, stubSource{}, "", true},
		{"EX-05 unavailable is an error", positive, stubSource{numberErr: errors.New("unavailable")}, "", true},
		{"EX-06 unique 1,2", unique, keys("1", "2"), validationeval.ResultSatisfied, false},
		{"EX-07 duplicate 1,1", unique, keys("1", "1"), validationeval.ResultNotSatisfied, false},
		{"EX-08 empty scope is satisfied", unique, keys(), validationeval.ResultSatisfied, false},
		{"EX-09 unavailable keys is an error", unique, stubSource{keysErr: errors.New("unavailable")}, "", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := validationeval.Evaluate(tc.rule, tc.src)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v want error=%t", err, tc.wantErr)
			}
			if !tc.wantErr && result != tc.want {
				t.Fatalf("result=%q want %q", result, tc.want)
			}
		})
	}
}

// ruleValidatorWorld builds a Workspace the existing validator can check. The
// candidate validations are merged into the Data namespace rather than added as
// a second namespace: a Workspace loader appends a parsed file into the
// namespace it already loaded, and two namespace records would themselves be a
// duplicate.
func ruleValidatorWorld(validations ...semantic.Validation) ir.World {
	sales := semantic.Namespace{
		ID: "sales",
		Types: []semantic.Type{
			{ID: "sales.order_status", Symbol: "OrderStatus", Kind: semantic.TypeAlias, Underlying: "std.code"},
		},
		Data: []semantic.Data{
			{ID: "sales.order_line", Symbol: "OrderLine",
				Attributes: []semantic.Attribute{
					{ID: "sales.order_line.quantity", Symbol: "quantity", TypeRef: "std.decimal"},
					{ID: "sales.order_line.line_number", Symbol: "lineNumber", TypeRef: "std.integer"},
				}},
			{ID: "sales.order", Symbol: "Order",
				Attributes: []semantic.Attribute{
					{ID: "sales.order.order_id", Symbol: "orderId", TypeRef: "std.identifier"},
					{ID: "sales.order.customer_id", Symbol: "customerId", TypeRef: "std.identifier"},
				},
				Relations: []semantic.Relation{
					{ID: "sales.order.lines", Symbol: "lines", Target: "sales.order_line", Cardinality: semantic.CardinalityMany},
					{ID: "sales.order.customer", Symbol: "customer", Target: "sales.order", Cardinality: semantic.CardinalityOne},
				}},
		},
		Validations: validations,
	}
	return ir.World{Semantics: []semantic.Namespace{stdlib.SemanticNamespace(), sales}}
}

// M-03/M-04/M-05/M-08: the existing validator decides, and the codes are the
// existing ones rather than a parallel vocabulary.
func TestRuleValidationReachesTheExistingValidator(t *testing.T) {
	const positive = "namespace sales\nrule sales.order_line.quantity_positive:\n  sales.order_line.quantity is positive\n"
	const unique = "namespace sales\nrule sales.order.lines.line_number_unique:\n  sales.order_line.line_number is unique per sales.order.lines\n"
	const legacyPositive = "namespace sales\nvalidation sales.order_line.quantity_positive positive {\n    attribute sales.order_line.quantity\n}\n"

	validateSource := func(t *testing.T, src string) []validation.Diagnostic {
		t.Helper()
		return validation.Validate(ruleValidatorWorld(mustRuleNamespace(t, src).Validations...))
	}
	validateDuplicate := func(t *testing.T) []validation.Diagnostic {
		t.Helper()
		legacy, err := syntax.NewParser(legacyPositive).ParseSemanticFile()
		if err != nil {
			t.Fatal(err)
		}
		current := mustRuleNamespace(t, positive)
		if len(legacy.Validations) != 1 || len(current.Validations) != 1 ||
			!sameValidation(legacy.Validations[0], current.Validations[0]) {
			t.Fatal("the two authored declarations must resolve to the same rule")
		}
		return validation.Validate(ruleValidatorWorld(append(legacy.Validations, current.Validations...)...))
	}
	check := func(t *testing.T, diagnostics []validation.Diagnostic, wantCode string) {
		t.Helper()
		if wantCode == "" {
			for _, d := range diagnostics {
				if d.Severity == validation.Error {
					t.Fatalf("unexpected error diagnostic: %s %s", d.Code, d.Message)
				}
			}
			return
		}
		for _, d := range diagnostics {
			if d.Code == wantCode && d.Severity == validation.Error {
				return
			}
		}
		t.Fatalf("missing error %s in %v", wantCode, diagnostics)
	}

	// The input descriptors are authored fixture labels, not executable
	// syntax. Pin the mapping to existing sources explicitly; do not guess
	// a source for an edited descriptor. Expected codes come from the JSON.
	type diagnosticCase struct {
		group     string
		input     string
		broken    string
		repaired  string
		duplicate bool
	}
	cases := map[string]diagnosticCase{
		"EX-10": {"static diagnostics", `{"relation":"sales.order.customer (cardinality one)"}`, strings.Replace(unique, "sales.order.lines\n", "sales.order.customer\n", 1), unique, false},
		"EX-11": {"static diagnostics", `{"attribute":"sales.order.order_id (std.identifier)","predicate":"positive"}`, strings.Replace(positive, "sales.order_line.quantity is", "sales.order.order_id is", 1), positive, false},
		"EX-12": {"static diagnostics", `{"duplicate":"same validation id in both grammars"}`, "", positive, true},
		"EX-16": {"static diagnostics", `{"same id in old and new grammar":true}`, "", positive, true},
		"N-02":  {"negative references and presence", `{"attribute":"undeclared"}`, strings.Replace(positive, "sales.order_line.quantity is", "sales.order_line.quantity2 is", 1), positive, false},
		"N-06":  {"negative references and presence", `{"scope":"one relation"}`, strings.Replace(unique, "sales.order.lines\n", "sales.order.customer\n", 1), unique, false},
		"N-08":  {"negative references and presence", `{"attribute":"identifier type","predicate":"positive"}`, strings.Replace(positive, "sales.order_line.quantity is", "sales.order.order_id is", 1), positive, false},
	}
	fixture := loadRuleExpectedFixture(t)
	seen := make(map[string]bool)
	for _, group := range fixture.CaseGroups {
		for _, c := range group.Cases {
			tc, selected := cases[c.ID]
			if !selected {
				continue // Other case groups have separate acceptance obligations.
			}
			if group.Group != tc.group || seen[c.ID] {
				t.Fatalf("unexpected group or duplicate selected case %s", c.ID)
			}
			seen[c.ID] = true
			t.Run(c.ID, func(t *testing.T) {
				status, err := c.implementationStatus()
				if err != nil || status != "" {
					t.Fatalf("selected case status=%q, error=%v", status, err)
				}
				var gotInput, wantInput map[string]any
				if err := json.Unmarshal(c.Input, &gotInput); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(tc.input), &wantInput); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(gotInput, wantInput) {
					t.Fatalf("fixture input=%v, source adapter expects %v", gotInput, wantInput)
				}
				var expected struct {
					Code string `json:"code"`
				}
				if err := json.Unmarshal(c.Expected, &expected); err != nil || expected.Code == "" {
					t.Fatalf("missing or invalid independent diagnostic code: %v", err)
				}
				if tc.duplicate {
					check(t, validateDuplicate(t), expected.Code)
				} else {
					if tc.broken == tc.repaired {
						t.Fatal("negative and repaired source must differ")
					}
					check(t, validateSource(t, tc.broken), expected.Code)
				}
				check(t, validateSource(t, tc.repaired), "")
			})
		}
	}
	for id := range cases {
		if !seen[id] {
			t.Errorf("missing selected independent diagnostic case %s", id)
		}
	}

	t.Run("clean model", func(t *testing.T) {
		check(t, validateSource(t, ruleAuthoringBoth), "")
	})
	t.Run("unknown relation (additional regression)", func(t *testing.T) {
		check(t, validateSource(t, strings.Replace(unique, "sales.order.lines\n", "sales.order.nope\n", 1)),
			"UNKNOWN_SEMANTIC_VALIDATION_RELATION")
	})
}

// M-07: a bare attribute name is ambiguous. The conversion must refuse it
// rather than pick a Data by proximity.
func TestRuleConversionRefusesBareReferences(t *testing.T) {
	src := "namespace sales\nrule sales.q: quantity is positive\n"
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ns, issues := syntax.RuleNamespace(file)
	if len(ns.Validations) != 0 {
		t.Fatalf("ambiguous reference produced a validation: %#v", ns.Validations)
	}
	if len(issues) != 1 {
		t.Fatalf("issues=%v", issues)
	}
	issue := issues[0]
	if got := src[issue.Span.Start.Offset:issue.Span.End.Offset]; got != "quantity" {
		t.Fatalf("issue span=%q", got)
	}
	if !strings.Contains(issue.Msg, "not a qualified canonical id") {
		t.Fatalf("message=%q", issue.Msg)
	}
}

// A bad rule must not hide a good one: every issue is reported, and a rule with
// an issue contributes no validation, so a half-resolved rule never reaches the
// validator as plausible meaning.
func TestRuleConversionReportsEveryIssue(t *testing.T) {
	src := `namespace sales
rule sales.a: bare is positive
rule sales.order_line.quantity_positive:
  sales.order_line.quantity is positive
`
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	ns, issues := syntax.RuleNamespace(file)
	if len(issues) != 1 {
		t.Fatalf("issues=%v", issues)
	}
	if len(ns.Validations) != 1 || ns.Validations[0].ID != "sales.order_line.quantity_positive" {
		t.Fatalf("good rule was dropped with the bad one: %#v", ns.Validations)
	}
}

// A rule whose operator declares an input over every row is asked of a relation,
// so it writes a scope. The declaration decides that: the same scope on a rule
// whose operator reads one record's values is refused.
func TestRowScopedOperatorRuleCarriesItsRelation(t *testing.T) {
	const rowOperator = "namespace sales\n" +
		"operator sales.at_most:\n" +
		"  takes value: number of each row\n"
	src := rowOperator +
		"rule sales.order.lines.at_most:\n" +
		"  sales.order_line.line_number is sales.at_most per sales.order.lines\n"
	file, err := syntax.ParseRuleAuthoringFile(src)
	if err != nil {
		t.Fatalf("a row-scoped operator rule with a scope was refused: %v", err)
	}
	namespace, issues := syntax.RuleNamespace(file)
	if len(issues) != 0 {
		t.Fatalf("conversion refused the rule: %+v", issues)
	}
	if len(namespace.Validations) != 1 {
		t.Fatalf("validations=%d, want 1", len(namespace.Validations))
	}
	rule := namespace.Validations[0]
	if rule.Relation != "sales.order.lines" {
		t.Fatalf("relation=%q, want sales.order.lines", rule.Relation)
	}

	// The same rule without a scope cannot say which rows it is about.
	withoutScope := rowOperator +
		"rule sales.order.lines.at_most:\n" +
		"  sales.order_line.line_number is sales.at_most\n"
	file2, err := syntax.ParseRuleAuthoringFile(withoutScope)
	if err != nil {
		t.Fatalf("the parser refused a rule that writes no scope: %v", err)
	}
	_, issues2 := syntax.RuleNamespace(file2)
	if len(issues2) == 0 || !strings.Contains(issues2[0].Msg, "requires a scope") {
		t.Fatalf("issues=%+v, want a refusal naming the missing scope", issues2)
	}
}
