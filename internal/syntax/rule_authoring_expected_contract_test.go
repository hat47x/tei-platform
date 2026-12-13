package syntax_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/scenariotest"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// This test reads the S0 design fixture independently of the candidate
// parser's output. It checks the integrity of the declared cases, then
// consumes the same evaluation expectations as the existing stub evaluator
// tests. It does not assert Provider completeness, Product Workspace
// selection, owner acceptance, or all 34 cases being executed.
type ruleExpectedCase struct {
	ID        string          `json:"id"`
	Surface   string          `json:"surface"`
	Source    string          `json:"source"`
	Input     json.RawMessage `json:"input"`
	Expected  json.RawMessage `json:"expected"`
	Status    json.RawMessage `json:"status,omitempty"`
	Note      string          `json:"note"`
	Forbidden string          `json:"forbidden"`
}

type ruleExpectedFixture struct {
	Kind        string   `json:"kind"`
	Status      string   `json:"status"`
	Revision    string   `json:"revision"`
	ParentIssue string   `json:"parentIssue"`
	S0Issue     string   `json:"s0Issue"`
	Basis       string   `json:"basis"`
	Sources     []string `json:"sources"`
	Notes       []string `json:"notes"`
	CaseGroups  []struct {
		Group string             `json:"group"`
		Cases []ruleExpectedCase `json:"cases"`
	} `json:"caseGroups"`
}

func readRuleExpectedFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repositoryRoot(t), "plan", "fixtures", "dsl-syntax-candidates", "rule_authoring_expected_20261111.json"))
	if err != nil {
		t.Fatalf("read S0 fixture: %v", err)
	}
	return raw
}

func decodeRuleExpectedFixture(raw []byte) (ruleExpectedFixture, error) {
	// A repeated input or expected member must not be overwritten before
	// the independent comparison sees it. Reuse the Scenario JSON check.
	if err := scenariotest.RejectDuplicateJSONMembers(raw); err != nil {
		return ruleExpectedFixture{}, fmt.Errorf("S0 fixture: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var fixture ruleExpectedFixture
	if err := decoder.Decode(&fixture); err != nil {
		return fixture, fmt.Errorf("S0 fixture has an unknown field or invalid JSON: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return fixture, fmt.Errorf("S0 fixture must contain exactly one JSON object, trailing decode=%v", err)
	}
	return fixture, nil
}

func TestRuleExpectedFixtureDecoderRejectsDuplicateMembers(t *testing.T) {
	// Each mutation adds exactly one member, retaining the last value that
	// encoding/json would otherwise accept. These exercise the decoder,
	// not a second rule oracle or a mutation run of the evaluator.
	const valid = `{"status":"INDEPENDENT_EXPECTED_NOT_OWNER_ACCEPTED","caseGroups":[{"group":"evaluation distinction","cases":[{"id":"EX-01","input":{"quantity":"2"},"expected":{"result":"satisfied"}}]}]}`
	if _, err := decodeRuleExpectedFixture([]byte(valid)); err != nil {
		t.Fatalf("valid decoder control: %v", err)
	}
	for _, tc := range []struct {
		name        string
		original    string
		replacement string
		member      string
	}{
		{"root status", `"status":"INDEPENDENT_EXPECTED_NOT_OWNER_ACCEPTED"`, `"status":"other","status":"INDEPENDENT_EXPECTED_NOT_OWNER_ACCEPTED"`, "status"},
		{"case identity", `"id":"EX-01"`, `"id":"EX-99","id":"EX-01"`, "id"},
		{"nested input", `"quantity":"2"`, `"quantity":"0","quantity":"2"`, "quantity"},
		{"nested expected", `"result":"satisfied"`, `"result":"not-satisfied","result":"satisfied"`, "result"},
		{"escaped member", `"quantity":"2"`, `"\u0071uantity":"0","quantity":"2"`, "quantity"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Count(valid, tc.original) != 1 {
				t.Fatal("decoder control must change exactly one location")
			}
			mutated := strings.Replace(valid, tc.original, tc.replacement, 1)
			_, err := decodeRuleExpectedFixture([]byte(mutated))
			if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("duplicate JSON member %q", tc.member)) {
				t.Fatalf("duplicate member was not rejected: %v", err)
			}
		})
	}
}

func loadRuleExpectedFixture(t *testing.T) ruleExpectedFixture {
	t.Helper()
	fixture, err := decodeRuleExpectedFixture(readRuleExpectedFixture(t))
	if err != nil {
		t.Fatal(err)
	}
	return fixture
}

func (c ruleExpectedCase) implementationStatus() (string, error) {
	if len(c.Status) == 0 {
		return "", nil
	}
	var status *string
	if err := json.Unmarshal(c.Status, &status); err != nil || status == nil || *status != "NOT IMPLEMENTED" {
		return "", fmt.Errorf("%s has unrecognized implementation status %s", c.ID, c.Status)
	}
	return *status, nil
}

func TestRuleExpectedFixtureCatalogIntegrity(t *testing.T) {
	fixture := loadRuleExpectedFixture(t)
	if fixture.Kind != "tei-dsl-syntax-candidate-expected-fixture" || fixture.Status != "INDEPENDENT_EXPECTED_NOT_OWNER_ACCEPTED" {
		t.Fatalf("fixture identity/status: %q / %q", fixture.Kind, fixture.Status)
	}
	// Minimum inventory is a guard against silently dropping a case group,
	// not evidence that every case is exercised by a Go test.
	minimum := map[string]int{
		"same-meaning surfaces":            6,
		"evaluation distinction":           9,
		"static diagnostics":               7,
		"negative references and presence": 12,
	}
	seenCases := map[string]bool{}
	seenGroups := map[string]bool{}
	for _, group := range fixture.CaseGroups {
		min, known := minimum[group.Group]
		if !known || seenGroups[group.Group] {
			t.Fatalf("unknown or repeated case group %q", group.Group)
		}
		seenGroups[group.Group] = true
		if len(group.Cases) < min {
			t.Fatalf("group %q has %d cases, expected at least %d", group.Group, len(group.Cases), min)
		}
		for _, c := range group.Cases {
			if c.ID == "" || seenCases[c.ID] {
				t.Fatalf("empty or duplicate S0 case ID %q", c.ID)
			}
			seenCases[c.ID] = true
			if len(c.Expected) == 0 || bytes.Equal(bytes.TrimSpace(c.Expected), []byte("null")) {
				t.Fatalf("%s has no expected value", c.ID)
			}
			status, err := c.implementationStatus()
			if err != nil {
				t.Fatal(err)
			}
			if group.Group == "same-meaning surfaces" && c.Source == "" {
				t.Fatalf("%s has no authored surface", c.ID)
			}
			if c.ID == "SF-06" {
				// An Operator call without an authored rule ID must not
				// borrow the identity of SF-A/B from the expected fixture.
				var expected map[string]json.RawMessage
				if err := json.Unmarshal(c.Expected, &expected); err != nil {
					t.Fatalf("SF-06 expected: %v", err)
				}
				if status != "NOT IMPLEMENTED" || !bytes.Equal(bytes.TrimSpace(expected["id"]), []byte("null")) {
					t.Fatal("SF-06 must keep unresolved rule identity and NOT IMPLEMENTED status")
				}
			}
		}
	}
	if len(seenGroups) != len(minimum) {
		t.Fatalf("S0 fixture has %d groups, expected %d", len(seenGroups), len(minimum))
	}
}

// This observer wraps the existing stub rather than implementing an evaluator.
// A wrong read must fail the observation even when an error is expected.
type ruleExpectedObservation struct {
	stubSource
	attribute core.CanonicalID
	relation  core.CanonicalID
	reads     int
	wrongRead bool
}

func (s *ruleExpectedObservation) Number(attribute core.CanonicalID) (*big.Rat, error) {
	s.reads++
	if s.relation != "" || attribute != s.attribute {
		s.wrongRead = true
		return nil, fmt.Errorf("unexpected number read %s", attribute)
	}
	return s.stubSource.Number(attribute)
}

func (s *ruleExpectedObservation) RelationKeys(relation, attribute core.CanonicalID) ([]string, error) {
	s.reads++
	if s.relation == "" || relation != s.relation || attribute != s.attribute {
		s.wrongRead = true
		return nil, fmt.Errorf("unexpected relation read %s / %s", relation, attribute)
	}
	return s.stubSource.RelationKeys(relation, attribute)
}

func (s *ruleExpectedObservation) check() error {
	if s.wrongRead || s.reads != 1 {
		return fmt.Errorf("expected exactly one read of %s / %s, reads=%d wrongRead=%t", s.relation, s.attribute, s.reads, s.wrongRead)
	}
	return nil
}

func TestRuleExpectedFixtureEvaluationCases(t *testing.T) {
	fixture := loadRuleExpectedFixture(t)
	rules := mustRuleNamespace(t, ruleAuthoringBoth).Validations
	if len(rules) != 2 {
		t.Fatalf("test fixture produced %d validations, expected two", len(rules))
	}

	// Resolve the actual candidate by identity, not its position. The target
	// identity and reference fields are supplied by the independent SF cases.
	type ruleBinding struct {
		ID        core.CanonicalID        `json:"id"`
		Kind      semantic.ValidationKind `json:"kind"`
		Attribute core.CanonicalID        `json:"attribute"`
		Relation  core.CanonicalID        `json:"relation"`
	}
	bindings := map[string]ruleBinding{}
	for _, group := range fixture.CaseGroups {
		if group.Group != "same-meaning surfaces" {
			continue
		}
		for _, c := range group.Cases {
			if c.ID != "SF-01" && c.ID != "SF-03" {
				continue
			}
			if _, exists := bindings[c.ID]; exists {
				t.Fatalf("duplicate binding %s", c.ID)
			}
			var b ruleBinding
			if err := json.Unmarshal(c.Expected, &b); err != nil || b.ID == "" || b.Attribute == "" {
				t.Fatalf("%s invalid binding: %+v / %v", c.ID, b, err)
			}
			bindings[c.ID] = b
		}
	}
	selected := map[string]semantic.Validation{}
	for _, id := range []string{"SF-01", "SF-03"} {
		b, ok := bindings[id]
		if !ok {
			t.Fatalf("missing independent binding %s", id)
		}
		if (id == "SF-01" && (b.Kind != semantic.ValidationPositive || b.Relation != "")) ||
			(id == "SF-03" && (b.Kind != semantic.ValidationRelationUnique || b.Relation == "")) {
			t.Fatalf("%s invalid binding shape: %+v", id, b)
		}
		for _, rule := range rules {
			if rule.ID != b.ID {
				continue
			}
			if _, exists := selected[id]; exists || rule.Kind != b.Kind || rule.Attribute != b.Attribute || rule.Relation != b.Relation {
				t.Fatalf("%s ambiguous or incorrect rule binding: %+v, expected %+v", id, rule, b)
			}
			selected[id] = rule
		}
		if _, ok := selected[id]; !ok {
			t.Fatalf("%s did not resolve rule %s", id, b.ID)
		}
	}
	if selected["SF-01"].ID == selected["SF-03"].ID {
		t.Fatal("two independent bindings selected the same rule")
	}

	// These are execution obligations and input descriptors, not expected
	// results. Each expected result continues to come from the S0 JSON.
	type evaluationCase struct {
		group   string
		binding string
		input   string
	}
	cases := map[string]evaluationCase{
		"EX-01": {"evaluation distinction", "SF-01", `{"quantity":"2"}`},
		"EX-02": {"evaluation distinction", "SF-01", `{"quantity":"0"}`},
		"EX-03": {"evaluation distinction", "SF-01", `{"quantity":"-1"}`},
		"EX-04": {"evaluation distinction", "SF-01", `{"quantity":null}`},
		"EX-05": {"evaluation distinction", "SF-01", `{"quantity":"unavailable"}`},
		"EX-06": {"evaluation distinction", "SF-03", `{"line_number":["1","2"]}`},
		"EX-07": {"evaluation distinction", "SF-03", `{"line_number":["1","1"]}`},
		"EX-08": {"evaluation distinction", "SF-03", `{"line_number":[]}`},
		"EX-09": {"evaluation distinction", "SF-03", `{"line_number":"unavailable"}`},
		"N-01":  {"negative references and presence", "SF-01", `{"quantity":"NULL"}`},
		"N-03":  {"negative references and presence", "SF-03", `{"line_number":[]}`},
		"N-04":  {"negative references and presence", "SF-03", `{"scope":"unavailable"}`},
	}
	seen := map[string]bool{}
	for _, group := range fixture.CaseGroups {
		for _, c := range group.Cases {
			tc, known := cases[c.ID]
			if !known {
				if group.Group == "evaluation distinction" {
					t.Fatalf("unknown evaluation case %s", c.ID)
				}
				continue
			}
			if group.Group != tc.group || seen[c.ID] {
				t.Fatalf("unexpected group or repeated evaluation case %s", c.ID)
			}
			seen[c.ID] = true
			t.Run(c.ID, func(t *testing.T) {
				status, err := c.implementationStatus()
				if err != nil || status != "" {
					t.Fatalf("evaluation case status=%q / %v", status, err)
				}
				var actualInput, wantedInput map[string]any
				if err := json.Unmarshal(c.Input, &actualInput); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal([]byte(tc.input), &wantedInput); err != nil || !reflect.DeepEqual(actualInput, wantedInput) {
					t.Fatalf("input %v does not match case binding %v / %v", actualInput, wantedInput, err)
				}
				var input map[string]json.RawMessage
				if err := json.Unmarshal(c.Input, &input); err != nil {
					t.Fatal(err)
				}
				var expected struct {
					Result string `json:"result"`
				}
				if err := json.Unmarshal(c.Expected, &expected); err != nil {
					t.Fatal(err)
				}
				switch expected.Result {
				case "error", "satisfied", "not-satisfied":
				default:
					t.Fatalf("invalid expected result %q", expected.Result)
				}
				b := bindings[tc.binding]
				src := &ruleExpectedObservation{attribute: b.Attribute, relation: b.Relation}
				switch c.ID {
				case "N-01":
					// This exact fixture label means the EX-04 nil-number
					// observation, not a general string-to-number conversion.
				case "N-04":
					src.keysErr = errors.New("unavailable")
				default:
					if q, ok := input["quantity"]; ok {
						if !bytes.Equal(bytes.TrimSpace(q), []byte("null")) {
							var value string
							if err := json.Unmarshal(q, &value); err != nil {
								t.Fatal(err)
							}
							if value == "unavailable" {
								src.numberErr = errors.New("unavailable")
							} else {
								n, ok := new(big.Rat).SetString(value)
								if !ok {
									t.Fatalf("invalid rational number %q", value)
								}
								src.number = n
							}
						}
					} else if keys, ok := input["line_number"]; ok {
						if strings.HasPrefix(strings.TrimSpace(string(keys)), "[") {
							if err := json.Unmarshal(keys, &src.keys); err != nil {
								t.Fatal(err)
							}
							// Empty is complete only under this legacy stub.
						} else {
							var value string
							if err := json.Unmarshal(keys, &value); err != nil || value != "unavailable" {
								t.Fatalf("unexpected relation input %s / %v", keys, err)
							}
							src.keysErr = errors.New("unavailable")
						}
					} else {
						t.Fatal("unsupported evaluation input")
					}
				}
				rule := selected[tc.binding]
				got, err := validationeval.Evaluate(rule, src)
				if readErr := src.check(); readErr != nil {
					t.Fatal(readErr)
				}
				if expected.Result == "error" {
					if err == nil || got != "" {
						t.Fatalf("expected evaluation error with no result, got %q / %v", got, err)
					}
				} else if err != nil || string(got) != expected.Result {
					t.Fatalf("got %q / %v, expected %q", got, err, expected.Result)
				}
			})
		}
	}
	for id := range cases {
		if !seen[id] {
			t.Errorf("missing evaluation case %s", id)
		}
	}

	// Single-factor controls: retain the observed value and change only the
	// requested attribute or relation. An error cannot conceal a wrong read.
	for _, tc := range []struct {
		name    string
		binding string
		change  func(*semantic.Validation)
	}{
		{"positive wrong attribute", "SF-01", func(r *semantic.Validation) { r.Attribute = "sales.order_line.other" }},
		{"unique wrong attribute", "SF-03", func(r *semantic.Validation) { r.Attribute = "sales.order_line.other" }},
		{"unique wrong relation", "SF-03", func(r *semantic.Validation) { r.Relation = "sales.order.other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := bindings[tc.binding]
			rule := selected[tc.binding]
			newSource := func() *ruleExpectedObservation {
				return &ruleExpectedObservation{
					stubSource: stubSource{number: big.NewRat(2, 1), keys: []string{"1", "2"}},
					attribute:  b.Attribute, relation: b.Relation,
				}
			}
			correct := newSource()
			got, err := validationeval.Evaluate(rule, correct)
			if err != nil || got != validationeval.ResultSatisfied || correct.check() != nil {
				t.Fatalf("correct reference control failed: %q / %v / %v", got, err, correct.check())
			}
			tc.change(&rule)
			wrong := newSource()
			got, err = validationeval.Evaluate(rule, wrong)
			if err == nil || got != "" || wrong.check() == nil || !wrong.wrongRead {
				t.Fatalf("wrong reference was not distinguished: %q / %v / %+v", got, err, wrong)
			}
		})
	}
}
