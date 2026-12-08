package validationgen_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/codegen/withinexpectations"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// These expected results belong to the authored order-line example. Keep
// this table when adding a generated implementation and use it for both paths.
func TestWithinCodegenMatchesAuthoredExpectations(t *testing.T) {
	const (
		valueID  = "sales.order_line.quantity"
		highID   = "sales.order_line.max_quantity"
		mappedID = "sales.order_line.quantity_within_limit"
		strictID = "sales.order_line.quantity_within_limit_strict"
	)
	loaded, err := workspace.Load(filepath.Join("testdata", "within"))
	if err != nil {
		t.Fatal(err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("authored workspace has errors: %+v", diagnostics)
	}
	var operators validationeval.Operators
	rules := map[core.CanonicalID]semantic.Validation{}
	types := map[core.CanonicalID]core.CanonicalID{}
	for _, ns := range loaded.World.Semantics {
		operators.Declared = append(operators.Declared, ns.Operators...)
		for _, data := range ns.Data {
			for _, attribute := range data.Attributes {
				types[attribute.ID] = attribute.TypeRef
			}
		}
		for _, rule := range ns.Validations {
			rules[rule.ID] = rule
		}
	}
	if len(loaded.OperatorImplementations) != 1 ||
		loaded.OperatorImplementations[0].Operator != "sales.within" ||
		loaded.OperatorImplementations[0].Implementation != "tei.number.within" {
		t.Fatalf("unexpected Workspace implementation selection: %+v", loaded.OperatorImplementations)
	}
	selection := loaded.OperatorImplementations[0]
	operators.Implementations, err = validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: core.MustCanonicalID(selection.Operator), Implementation: selection.Implementation}},
		validationeval.BuiltinImplementations(), nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []core.CanonicalID{mappedID, strictID} {
		rule, ok := rules[id]
		if !ok || rule.Kind != semantic.ValidationOperator || rule.Operator != "sales.within" || rule.Attribute != valueID {
			t.Fatalf("wrong loaded rule for %s: %+v", id, rule)
		}
	}
	present := func(spelling string) validationeval.NumberReading {
		t.Helper()
		number, ok := new(big.Rat).SetString(spelling)
		if !ok {
			t.Fatalf("invalid expected case input %q", spelling)
		}
		return validationeval.NumberReading{State: validationeval.ValuePresent, Value: number}
	}
	type acceptanceCase struct {
		name          string
		value         string
		valueAttempt  string
		high          validationeval.NumberReading
		highAttempt   string
		rule          core.CanonicalID
		result        validationeval.Result
		undecided     validationeval.UndecidedReason
		errorContains string
	}
	authored := withinexpectations.Cases()
	cases := make([]acceptanceCase, 0, len(authored))
	for _, tc := range authored {
		high := validationeval.NumberReading{State: validationeval.ValueState(tc.HighState)}
		if high.State == validationeval.ValuePresent {
			high = present(tc.HighText)
		}
		cases = append(cases, acceptanceCase{
			name: tc.Name, value: tc.Value, valueAttempt: tc.ValueAttempt,
			high: high, highAttempt: tc.HighAttempt, rule: core.MustCanonicalID(tc.Rule),
			result: validationeval.Result(tc.WantResult), undecided: validationeval.UndecidedReason(tc.WantUndecided),
			errorContains: tc.WantError,
		})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := withinSource{
				readings: map[core.CanonicalID]validationeval.NumberReading{valueID: present(tc.value), highID: tc.high},
				attempts: map[core.CanonicalID]string{valueID: tc.valueAttempt, highID: tc.highAttempt},
			}
			got, err := validationeval.Decide(rules[tc.rule], source, operators)
			if tc.errorContains != "" {
				if err == nil || !strings.Contains(err.Error(), tc.errorContains) || got.Result != "" || got.Undecided != nil {
					t.Fatalf("expected failure %q without a decision, got %+v, %v", tc.errorContains, got, err)
				}
				return
			}
			if err != nil || got.Result != tc.result {
				t.Fatalf("decision=%+v, err=%v, want result %q", got, err, tc.result)
			}
			if tc.undecided == "" {
				if got.Undecided != nil {
					t.Fatalf("decided case has an undecided reason: %+v", got.Undecided)
				}
			} else if got.Undecided == nil || got.Undecided.Reason != tc.undecided {
				t.Fatalf("undecided=%+v, want reason %s", got.Undecided, tc.undecided)
			}
		})
	}

	t.Run("generated executable", func(t *testing.T) {
		binding := &goemit.WithinBinding{
			Operator: operators.Declared[0], Implementation: selection.Implementation,
			HighAttribute: highID, HighAttributeType: types[highID],
		}
		input := goemit.Input{PackageName: "main", Rules: []goemit.Rule{
			{Validation: rules[mappedID], AttributeType: types[valueID], Within: binding},
			{Validation: rules[strictID], AttributeType: types[valueID], Within: binding},
		}}
		out := goemit.Emit(input)
		if err := out.Err(); err != nil {
			t.Fatal(err)
		}
		traceLines, err := out.TraceLines(goemit.Writer)
		if err != nil || len(traceLines) != 4 {
			t.Fatalf("want trace lines for both generated rules: %v, %v", traceLines, err)
		}
		var dispatch strings.Builder
		for _, trace := range out.Trace {
			if trace.Attribute != valueID || trace.WithinHigh != highID {
				t.Fatalf("wrong generated attribute binding: %+v", trace)
			}
			fmt.Fprintf(&dispatch, "\t%q: %s,\n", trace.Element, trace.Check)
		}
		files := goemittest.Files(out)
		if imports, err := goemittest.TEIImports(files); err != nil || len(imports) != 0 {
			t.Fatalf("generated Go imports TEI: %v, %v", imports, err)
		}
		files["main.go"] = []byte(fmt.Sprintf(withinHarness, dispatch.String()))
		binary := filepath.Join(t.TempDir(), "within")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		goemittest.RunGo(t, goemittest.WriteModule(t, files), "build", "-o", binary, ".")
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				highText := ""
				if tc.high.Value != nil {
					highText = tc.high.Value.RatString()
				}
				data := withinProcessInput{
					Rule: string(tc.rule),
					Attributes: map[string]withinProcessReading{
						valueID: {State: "present", Number: tc.value, Attempt: tc.valueAttempt, AttemptKnown: tc.valueAttempt != ""},
						highID:  {State: string(tc.high.State), Number: highText, Attempt: tc.highAttempt, AttemptKnown: tc.highAttempt != ""},
					},
				}
				got := runWithinProcess(t, binary, data)
				wantResult := string(tc.result)
				if tc.undecided != "" {
					wantResult = "undecided"
				}
				if got.Result != wantResult || got.Reason != string(tc.undecided) ||
					(tc.errorContains == "" && got.Error != "") || !strings.Contains(got.Error, tc.errorContains) ||
					!slices.Equal(got.Reads, []string{valueID, highID}) {
					t.Fatalf("generated response %+v, want result=%q reason=%q error fragment=%q", got, wantResult, tc.undecided, tc.errorContains)
				}
				testWithinGeneratedPreflight(t, tc.name, got)
			})
		}

		t.Run("PostgreSQL contract query reader", func(t *testing.T) {
			testWithinPostgresReader(t, binary, loaded.World.Semantics, rules[mappedID], operators, highID)
		})

		wrongImplementation, wrongAttribute, missingMapping := *binding, *binding, *binding
		wrongImplementation.Implementation = "sample.not_within"
		wrongAttribute.HighAttribute = valueID
		missingMapping.Operator.Inputs = slices.Clone(binding.Operator.Inputs)
		missingMapping.Operator.Inputs[2].AbsentAs = ""
		for _, negative := range []struct {
			name    string
			binding *goemit.WithinBinding
		}{
			{"wrong implementation", &wrongImplementation},
			{"wrong resolved high attribute", &wrongAttribute},
			{"mapping omitted from declaration", &missingMapping},
		} {
			t.Run(negative.name, func(t *testing.T) {
				input.Rules[0].Within = negative.binding
				rejected := goemit.Emit(input)
				if rejected.Err() == nil || len(rejected.Files) != 0 || len(rejected.Trace) != 0 ||
					len(rejected.Diagnostics) != 1 || rejected.Diagnostics[0].Element != mappedID {
					t.Fatalf("invalid rule binding generated output: %+v", rejected)
				}
			})
		}
	})
}

// The four precondition outcomes are specified independently of the generated
// response. The test-only policy does not select operation preconditions (#5801).
func testWithinGeneratedPreflight(t *testing.T, name string, generated withinProcessResponse) {
	t.Helper()
	const operation core.CanonicalID = "sales.order_line.accept_quantity"
	expectations := map[string]struct {
		status execution.StepStatus
		detail string
	}{
		"mapped null includes zero":     {status: execution.StepReady},
		"mapped null excludes positive": {status: execution.StepBlocked, detail: "not-satisfied"},
		"null without a rule mapping":   {status: execution.StepBlocked, detail: "undecided: value-null"},
		"unread cannot use the mapping": {status: execution.StepBlocked, detail: "undecided: value-not-fetched"},
	}
	want, ok := expectations[name]
	if !ok {
		return
	}
	precondition := func(core.CanonicalID) string {
		switch generated.Result {
		case "satisfied":
			return ""
		case "undecided":
			return "undecided: " + generated.Reason
		default:
			return generated.Result
		}
	}
	got, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          semantic.RunPlan{ID: "sales.order_line.accept", Operations: []core.CanonicalID{operation}, Autonomy: "unattended", Resume: "none"},
		Preconditions: precondition,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantRunnable := want.status == execution.StepReady
	if got.Runnable != wantRunnable || len(got.Steps) != 1 {
		t.Fatalf("preflight = %+v, want runnable %t and one step", got, wantRunnable)
	}
	step := got.Steps[0]
	wantStopAt := ""
	if !wantRunnable {
		wantStopAt = string(operation)
	}
	if step.Operation != string(operation) || step.Status != want.status || step.Detail != want.detail || got.StopAt != wantStopAt {
		t.Fatalf("preflight = %+v, want step status %q detail %q stopAt %q", got, want.status, want.detail, wantStopAt)
	}
}

type withinSource struct {
	readings map[core.CanonicalID]validationeval.NumberReading
	attempts map[core.CanonicalID]string
}

func (s withinSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	reading, ok := s.readings[attribute]
	if !ok {
		return validationeval.NumberReading{}, fmt.Errorf("unexpected Attribute read: %s", attribute)
	}
	return reading, nil
}

func (s withinSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	return validationeval.RelationReading{}, fmt.Errorf("unexpected relation read: %s / %s", relation, attribute)
}

func (s withinSource) ReadAttempt(attribute core.CanonicalID) (string, bool) {
	attempt := s.attempts[attribute]
	return attempt, attempt != ""
}

type withinProcessInput struct {
	Rule       string
	Attributes map[string]withinProcessReading
}

type withinProcessReading struct {
	State, Number, Attempt string
	AttemptKnown           bool
}

type withinProcessResponse struct {
	Result, Reason, Error string
	Reads                 []string
}

func runWithinProcess(t *testing.T, binary string, data withinProcessInput) withinProcessResponse {
	t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), binary)
	command.Stdin = bytes.NewReader(raw)
	response, err := command.Output()
	if err != nil {
		t.Fatalf("execute generated rule: %v", err)
	}
	var got withinProcessResponse
	if err := json.Unmarshal(response, &got); err != nil {
		t.Fatalf("decode generated response: %v, %s", err, response)
	}
	return got
}

const withinHarness = `package main

import (
	"encoding/json"
	"fmt"
	"math/big"
	"os"
)

var rules = map[string]func(func(string) (WithinReading, error)) (Result, string, error){
%s}

func main() {
	var input struct {
		Rule string
		Attributes map[string]struct { State, Number, Attempt string; AttemptKnown bool }
	}
	if err := json.NewDecoder(os.Stdin).Decode(&input); err != nil {
		panic(err)
	}
	var reads []string
	result, reason, err := rules[input.Rule](func(id string) (WithinReading, error) {
		reads = append(reads, id)
		entry, ok := input.Attributes[id]
		if !ok {
			return WithinReading{}, fmt.Errorf("unexpected attribute %%s", id)
		}
		r := WithinReading{State: entry.State, Attempt: entry.Attempt, AttemptKnown: entry.AttemptKnown}
		if entry.Number != "" {
			r.Value, ok = new(big.Rat).SetString(entry.Number)
			if !ok {
				return WithinReading{}, fmt.Errorf("invalid number %%q", entry.Number)
			}
		}
		return r, nil
	})
	response := struct {
		Result Result
		Reason, Error string
		Reads []string
	}{Result: result, Reason: reason, Reads: reads}
	if err != nil {
		response.Error = err.Error()
	}
	if err := json.NewEncoder(os.Stdout).Encode(response); err != nil {
		panic(err)
	}
}
`
