// Package validationgenadapter applies the conformance kit (#5776) to the
// validationgen generator.
//
// It is the first generator the owner decision of 2026-12-12 applies the kit to.
// The adapter keeps the generator-specific parts — the typed design, the
// refusal diagnostics and the execution harness — and everything else is the
// kit. The kit's pass is not an acceptance or a conformance claim for every
// Workspace, only that this case's stated expectations held.
package validationgenadapter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tei/internal/codegen/conformance"
	"tei/internal/codegen/goemit"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationgen"
)

// Adapter is the validationgen adapter.
type Adapter struct{}

// ID names the generator a case must declare.
func (Adapter) ID() string { return "validationgen" }

// Design is the typed input of one validationgen case. It is the generator's
// own input contract, not an accepted Meaning: lowering one typed Rule is what
// this generator does.
type Design struct {
	Rule semantic.Validation `json:"rule"`
	// AttributeType is the resolved type of the rule's attribute.
	AttributeType string `json:"attributeType"`
}

// NumericTypes are the attribute types validationgen lowers for a positive
// rule.
var NumericTypes = []string{"std.integer", "std.decimal", "std.money"}

// DecodeDesign reads the typed design.
func DecodeDesign(raw []byte) (Design, error) {
	var design Design
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&design); err != nil {
		return Design{}, fmt.Errorf("decode the typed design: %w", err)
	}
	if design.Rule.ID == "" {
		return Design{}, fmt.Errorf("the typed design names no Rule")
	}
	if design.AttributeType == "" {
		return Design{}, fmt.Errorf("the typed design names no attribute type for %s", design.Rule.ID)
	}
	return design, nil
}

// Generate lowers the design. A design outside the generator's stated
// contract is reported as a diagnostic rather than an error, so a case can fix
// the refusal as an expectation.
func (Adapter) Generate(raw []byte) (conformance.Output, error) {
	design, err := DecodeDesign(raw)
	if err != nil {
		return conformance.Output{}, err
	}
	if design.Rule.Kind != semantic.ValidationPositive {
		return refusal("UNSUPPORTED_RULE",
			fmt.Sprintf("validationgen lowers only positive rules; the design states %s for %s", design.Rule.Kind, design.Rule.ID)), nil
	}
	if !contains(NumericTypes, design.AttributeType) {
		return refusal("UNSUPPORTED_ATTRIBUTE_TYPE",
			fmt.Sprintf("validationgen lowers positive rules over numeric attributes; the design states %s for %s", design.AttributeType, design.Rule.Attribute)), nil
	}
	attributeType := core.CanonicalID(design.AttributeType)
	// The generator's own entry point produces the rule file. goemit produces
	// the shared files it needs (result.go, decimal.go, …) and the symbols; the
	// two must agree about the rule file, so a wrapper that drifted from its
	// engine stops the case.
	ruleFile, err := validationgen.GeneratePositive(design.Rule, attributeType, "main")
	if err != nil {
		return refusal("UNSUPPORTED_ATTRIBUTE_TYPE",
			fmt.Sprintf("validationgen refused %s over %s", design.Rule.ID, design.AttributeType)), nil
	}
	emitted := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules:       []goemit.Rule{{Validation: design.Rule, AttributeType: attributeType}},
	})
	if err := emitted.Err(); err != nil {
		return refusal("UNSUPPORTED_ATTRIBUTE_TYPE",
			fmt.Sprintf("validationgen refused %s over %s", design.Rule.ID, design.AttributeType)), nil
	}
	output := conformance.Output{}
	for _, file := range emitted.Files {
		output.Files = append(output.Files, conformance.File{Path: file.Path, Content: file.Content})
	}
	if len(emitted.Trace) != 1 {
		return conformance.Output{}, fmt.Errorf("the emitted trace has %d entries, want one", len(emitted.Trace))
	}
	trace := emitted.Trace[0]
	ruleContent := []byte(nil)
	for _, file := range output.Files {
		if file.Path == trace.File {
			ruleContent = file.Content
		}
	}
	if ruleContent == nil || !bytes.Equal(ruleContent, ruleFile) {
		return conformance.Output{}, fmt.Errorf("the validationgen entry point and its engine disagree about %s", trace.File)
	}
	output.Symbols = []conformance.Symbol{{
		Element:  string(trace.Element),
		Decision: trace.Decision,
		Check:    trace.Check,
		File:     trace.File,
	}}
	return output, nil
}

// refusal is a contract refusal with a diagnostic the case can expect.
func refusal(code, message string) conformance.Output {
	return conformance.Output{Diagnostics: []conformance.Diagnostic{{Code: code, Message: message}}}
}

// Execute builds the generated output with a tiny caller and runs each example
// row. The caller parses the attribute by its declared type, asks the
// generated decision function and prints `element:answer`, so one generated
// program is exercised rather than a copy of its logic.
func (Adapter) Execute(designRaw []byte, output conformance.Output, examples conformance.Examples) ([]conformance.ExampleAnswers, error) {
	design, err := DecodeDesign(designRaw)
	if err != nil {
		return nil, err
	}
	if len(output.Symbols) != 1 {
		return nil, fmt.Errorf("the output has %d generated symbols, want one", len(output.Symbols))
	}
	symbol := output.Symbols[0]
	dir, err := os.MkdirTemp("", "tei-conformance-validationgen-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	for _, file := range output.Files {
		path := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, file.Content, 0o644); err != nil {
			return nil, err
		}
	}
	harness := harnessSource(string(design.Rule.Attribute), symbol.Element, symbol.Check, design.AttributeType)
	if err := os.WriteFile(filepath.Join(dir, "conformance_caller.go"), []byte(harness), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/conformance\n\ngo 1.26\n"), 0o644); err != nil {
		return nil, err
	}
	binaryPath := filepath.Join(dir, "app")
	if os.PathSeparator == '\\' {
		binaryPath += ".exe"
	}
	build := exec.Command(goTool(), "build", "-trimpath", "-o", binaryPath, ".")
	build.Dir = dir
	build.Env = append(os.Environ(),
		"GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if out, err := build.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("build the generated output: %v\n%s", err, out)
	}
	answers := make([]conformance.ExampleAnswers, 0, len(examples.Rows))
	for _, row := range examples.Rows {
		answer := conformance.ExampleAnswers{Name: row.Name, Answers: map[string]string{}}
		// The record is what the generated caller reads: an attribute the row
		// does not state is not fetched, and null is a record with no value.
		record := map[string]*string{}
		if value, ok := row.Values[string(design.Rule.Attribute)]; ok {
			record[string(design.Rule.Attribute)] = value
		}
		raw, err := json.Marshal(record)
		if err != nil {
			return nil, err
		}
		recordPath := filepath.Join(dir, "record.json")
		if err := os.WriteFile(recordPath, raw, 0o644); err != nil {
			return nil, err
		}
		run := exec.Command(binaryPath, recordPath)
		run.Dir = dir
		out, err := run.CombinedOutput()
		if err != nil {
			answer.Failure = fmt.Sprintf("the generated output exited with an error: %v\n%s", err, out)
			answers = append(answers, answer)
			continue
		}
		parsed, err := parseAnswers(out)
		if err != nil {
			answer.Failure = err.Error()
			answers = append(answers, answer)
			continue
		}
		for key, value := range parsed {
			answer.Answers[key] = value
		}
		answers = append(answers, answer)
	}
	return answers, nil
}

// harnessSource is the generated caller for one supported rule.
func harnessSource(attribute, element, decision, attributeType string) string {
	parser := "ParseDecimal"
	if attributeType == "std.integer" {
		parser = "ParseInteger"
	}
	template := `// Code generated by the TEI conformance kit; DO NOT EDIT.

package main

import (
	"encoding/json"
	"fmt"
	"os"
)

func main() {
	raw, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	var record map[string]*string
	if err := json.Unmarshal(raw, &record); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	cell, held := record[__ATTRIBUTE__]
	if !held || cell == nil {
		fmt.Printf("__ELEMENT__:undecided\n")
		return
	}
	value, err := __PARSER__(*cell)
	if err != nil {
		fmt.Printf("__ELEMENT__:undecided\n")
		return
	}
	fmt.Printf("__ELEMENT__:%s\n", string(__DECISION__(value)))
}
`
	return strings.NewReplacer(
		"__ATTRIBUTE__", fmt.Sprintf("%q", attribute),
		"__ELEMENT__", element,
		"__PARSER__", parser,
		"__DECISION__", decision,
	).Replace(template)
}

// parseAnswers reads the `element:answer` lines the caller printed.
func parseAnswers(raw []byte) (map[string]string, error) {
	answers := map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSuffix(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		colon := strings.LastIndex(line, ":")
		if colon <= 0 || colon == len(line)-1 {
			return nil, fmt.Errorf("the caller printed %q, which is not element:answer", line)
		}
		key := line[:colon]
		if _, exists := answers[key]; exists {
			return nil, fmt.Errorf("the caller printed more than one answer for %q", key)
		}
		answers[key] = line[colon+1:]
	}
	if len(answers) == 0 {
		return nil, fmt.Errorf("the caller printed no answer")
	}
	return answers, nil
}

var goToolCached string

// goTool finds the go command the build uses, once.
func goTool() string {
	if goToolCached != "" {
		return goToolCached
	}
	path, err := exec.LookPath("go")
	if err != nil {
		return "go"
	}
	goToolCached = path
	return goToolCached
}

func contains(list []string, want string) bool {
	for _, one := range list {
		if one == want {
			return true
		}
	}
	return false
}
