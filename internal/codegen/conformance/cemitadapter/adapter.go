// Package cemitadapter applies the conformance kit (#5776) to the C generator.
//
// It is the second generator the kit runs: the first (validationgen) is a Go
// Target, this one is a C Target. Nothing in the kit is specific to
// validationgen, and nothing here is specific to Go, so a generator a customer
// supplies can be held to the same case contract. The adapter keeps only the
// generator-specific parts — the typed design, the refusal diagnostics, and the
// execution harness — and everything else is the kit.
//
// A pass is not an acceptance or a conformance claim for every Workspace; it is
// that this case's stated expectations held.
package cemitadapter

import (
	"bytes"
	"encoding/json"
	"fmt"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/conformance"
	"tei/internal/codegen/diag"
	"tei/internal/core"
	"tei/internal/semantic"
)

// Adapter is the C generator's conformance adapter.
type Adapter struct{}

// ID names the generator a case must declare.
func (Adapter) ID() string { return "cemit" }

// Design is the typed input of one C generation. It is the generator's own
// input contract, not an accepted Meaning: it names the Rules this generator
// lowers and the fixed-point bundle they are written into.
type Design struct {
	// Prefix is the C bundle's name prefix; empty selects the generator default.
	Prefix string `json:"prefix"`
	// Rules are the Rules to lower.
	Rules []DesignRule `json:"rules"`
}

// DesignRule is the part of one Rule this adapter's contract states.
type DesignRule struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Attribute     string `json:"attribute"`
	AttributeType string `json:"attributeType"`
}

// NumericTypes are the attribute types this generator lowers a value rule for.
// A type outside this set is a refusal the design states, not an adapter crash.
var NumericTypes = []string{"std.integer", "std.decimal", "std.money"}

// DecodeDesign reads the typed design.
func DecodeDesign(raw []byte) (Design, error) {
	var design Design
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&design); err != nil {
		return Design{}, fmt.Errorf("decode the typed design: %w", err)
	}
	if len(design.Rules) == 0 {
		return Design{}, fmt.Errorf("the typed design names no Rule")
	}
	for i, rule := range design.Rules {
		if rule.ID == "" {
			return Design{}, fmt.Errorf("the typed design's rule %d names no Rule", i+1)
		}
		if rule.AttributeType == "" {
			return Design{}, fmt.Errorf("the typed design names no attribute type for %s", rule.ID)
		}
	}
	return design, nil
}

// Generate lowers the design to one C bundle. A design outside the generator's
// stated contract is reported as a diagnostic rather than an error, so a case
// can fix the refusal as an expectation.
func (Adapter) Generate(raw []byte) (conformance.Output, error) {
	design, err := DecodeDesign(raw)
	if err != nil {
		return conformance.Output{}, err
	}
	if refused, ok := refusalOf(design); ok {
		return refused, nil
	}
	emitted := cemit.Emit(designInput(design))
	output := conformance.Output{}
	for _, file := range emitted.Files {
		output.Files = append(output.Files, conformance.File{Path: file.Path, Content: file.Content})
	}
	for _, record := range emitted.Diagnostics {
		output.Diagnostics = append(output.Diagnostics, diagnosticOf(record))
	}
	for _, binding := range emitted.Bindings {
		output.Symbols = append(output.Symbols, conformance.Symbol{
			Element:  string(binding.Element),
			Decision: binding.Decision,
			Check:    binding.Check,
			File:     binding.File,
		})
	}
	return output, nil
}

// Execute builds the generated C with a small harness and answers each example
// row from real execution of the generated rule functions. The harness supplies
// the row's reading (present text, null, or not fetched) and prints the
// three-valued answer the generated check gave.
//
// Only positive rules are run; a design with another kind is reported per row
// as a stated failure, so a case that declares execution is not-run rather than
// passed. A machine without a C compiler is reported the same way.
func (a Adapter) Execute(design []byte, output conformance.Output, examples conformance.Examples) ([]conformance.ExampleAnswers, error) {
	decoded, err := DecodeDesign(design)
	if err != nil {
		return nil, err
	}
	emitted := cemit.Emit(designInput(decoded))
	return executePositive(design, emitted, examples)
}

// The rule kinds this adapter's contract lowers. They are the value rules a
// single reader can answer: "positive" (zero is not satisfied) and
// "non-negative" (zero is satisfied).
const (
	kindPositive        = "positive"
	kindNonNegative     = "non-negative"
	nonNegativeOperator = "tei.number.non-negative"
)

// refusalOf states the contract violations this adapter refuses, if any.
func refusalOf(design Design) (conformance.Output, bool) {
	for _, rule := range design.Rules {
		if !supportedKind(rule.Kind) {
			return refusal("UNSUPPORTED_RULE",
				fmt.Sprintf("cemit lowers positive and non-negative rules in this adapter's contract; the design states %s for %s", rule.Kind, rule.ID)), true
		}
		if !contains(NumericTypes, rule.AttributeType) {
			return refusal("UNSUPPORTED_ATTRIBUTE_TYPE",
				fmt.Sprintf("cemit lowers value rules over numeric attributes; the design states %s for %s", rule.AttributeType, rule.Attribute)), true
		}
	}
	return conformance.Output{}, false
}

// supportedKind states whether this adapter lowers one rule kind.
func supportedKind(kind string) bool {
	return kind == kindPositive || kind == kindNonNegative
}

// designInput turns the decoded design into the C generator's input. A design
// outside this adapter's contract is reported by the caller as a diagnostic, so
// this function only builds the rules the contract accepts.
func designInput(design Design) cemit.Input {
	rules := make([]cemit.Rule, 0, len(design.Rules))
	for _, rule := range design.Rules {
		if rule.Kind == kindNonNegative {
			rules = append(rules, cemit.Rule{
				Validation: semantic.Validation{
					ID:        core.CanonicalID(rule.ID),
					Kind:      semantic.ValidationOperator,
					Attribute: core.CanonicalID(rule.Attribute),
					Operator:  nonNegativeOperator,
				},
				AttributeType: core.CanonicalID(rule.AttributeType),
				NonNegative:   true,
			})
			continue
		}
		rules = append(rules, cemit.Rule{
			Validation: semantic.Validation{
				ID:        core.CanonicalID(rule.ID),
				Kind:      semantic.ValidationPositive,
				Attribute: core.CanonicalID(rule.Attribute),
			},
			AttributeType: core.CanonicalID(rule.AttributeType),
		})
	}
	return cemit.Input{Prefix: design.Prefix, Rules: rules}
}

// refusal turns a stated contract violation into the kit's diagnostic form.
func refusal(code, message string) conformance.Output {
	return conformance.Output{Diagnostics: []conformance.Diagnostic{{Code: code, Message: message}}}
}

func diagnosticOf(record diag.Record) conformance.Diagnostic {
	return conformance.Diagnostic{Code: record.Code, Message: record.Message}
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}
