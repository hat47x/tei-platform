package workspaceinput

import (
	"fmt"
	"go/format"
	"go/token"
	"slices"
	"sort"

	"tei/internal/codegen/goemit"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// PreparePresence lowers every operator rule of the loaded Workspace whose
// operator the Workspace implements with a built-in presence implementation
// (tei.presence.is-present or tei.presence.is-absent).
//
// Before any rule is lowered, every selection of the Workspace is resolved
// against the built-in implementations and each selected presence
// implementation is checked against its operator's examples with the same
// function validate and the evaluator use. A Workspace whose examples
// contradict the selected implementation therefore generates nothing.
//
// A Workspace with no such rule is an error: a generation that silently
// produces an empty package would look like one that checks nothing.
func PreparePresence(loaded workspace.Result, packageName string) (goemit.Input, error) {
	return preparePresence(loaded, packageName, false)
}

func preparePresence(loaded workspace.Result, packageName string, requireAllRules bool) (goemit.Input, error) {
	if !token.IsIdentifier(packageName) || packageName == "_" {
		return goemit.Input{}, fmt.Errorf("presence generation requires a target Go package, got %q", packageName)
	}
	types := map[core.CanonicalID]core.CanonicalID{}
	operators := map[core.CanonicalID]semantic.Operator{}
	var rules []semantic.Validation
	for _, namespace := range loaded.World.Semantics {
		for _, data := range namespace.Data {
			for _, attribute := range data.Attributes {
				if _, exists := types[attribute.ID]; exists {
					return goemit.Input{}, fmt.Errorf("attribute %s is declared more than once", attribute.ID)
				}
				types[attribute.ID] = attribute.TypeRef
			}
		}
		for _, operator := range namespace.Operators {
			if _, exists := operators[operator.ID]; exists {
				return goemit.Input{}, fmt.Errorf("operator %s is declared more than once", operator.ID)
			}
			operators[operator.ID] = operator
		}
		rules = append(rules, namespace.Validations...)
	}

	var selections []validationeval.ImplementationSelection
	chosen := map[core.CanonicalID]string{}
	for _, s := range loaded.OperatorImplementations {
		id := core.CanonicalID(s.Operator)
		selections = append(selections, validationeval.ImplementationSelection{Operator: id, Implementation: s.Implementation})
		chosen[id] = s.Implementation
	}
	resolved, err := validationeval.ResolveImplementations(selections, validationeval.BuiltinImplementations(), nil)
	if err != nil {
		return goemit.Input{}, err
	}
	for _, implementation := range resolved {
		name := chosen[implementation.Operator]
		if name != goemit.PresenceIsPresent && name != goemit.PresenceIsAbsent {
			continue
		}
		contract, declared := operators[implementation.Operator]
		if !declared {
			return goemit.Input{}, fmt.Errorf("the Workspace selects %s for operator %s, which it does not declare", name, implementation.Operator)
		}
		if err := validationeval.CheckImplementationMatchesContract(contract, implementation); err != nil {
			return goemit.Input{}, err
		}
	}

	input := goemit.Input{PackageName: packageName}
	seen := map[core.CanonicalID]bool{}
	for _, rule := range rules {
		if rule.Kind != semantic.ValidationOperator {
			if requireAllRules {
				return goemit.Input{}, fmt.Errorf("rule %s is not an operator rule", rule.ID)
			}
			continue
		}
		implementation := chosen[rule.Operator]
		if implementation != goemit.PresenceIsPresent && implementation != goemit.PresenceIsAbsent {
			if requireAllRules {
				return goemit.Input{}, fmt.Errorf("rule %s requires a built-in presence implementation for operator %s, selected %q", rule.ID, rule.Operator, implementation)
			}
			continue
		}
		if seen[rule.ID] {
			return goemit.Input{}, fmt.Errorf("validation %s is declared more than once", rule.ID)
		}
		seen[rule.ID] = true
		attributeType, declared := types[rule.Attribute]
		if !declared {
			return goemit.Input{}, fmt.Errorf("validation %s reads attribute %s, which the Workspace does not declare", rule.ID, rule.Attribute)
		}
		rule.Inputs = slices.Clone(rule.Inputs)
		operator := operators[rule.Operator]
		operator.Inputs = slices.Clone(operator.Inputs)
		input.Rules = append(input.Rules, goemit.Rule{
			Validation: rule, AttributeType: attributeType,
			Presence: &goemit.PresenceBinding{Operator: operator, Implementation: implementation},
		})
	}
	if len(input.Rules) == 0 {
		return goemit.Input{}, fmt.Errorf("the Workspace has no operator rule implemented by a built-in presence implementation")
	}
	sort.SliceStable(input.Rules, func(i, j int) bool { return input.Rules[i].Validation.ID < input.Rules[j].Validation.ID })
	return input, nil
}

// GeneratePresencePackage loads the Workspace at root, lowers its presence
// rules through goemit and returns the files of the generated package, keyed
// by file name. Besides goemit's files it writes presence_rules.go, which
// lists every generated check by rule ID.
func GeneratePresencePackage(root, packageName string) (map[string][]byte, error) {
	return generatePresencePackage(root, packageName, false)
}

// GenerateCompletePresencePackage requires every declared rule in a dedicated
// definition Workspace to be generated as a presence check.
func GenerateCompletePresencePackage(root, packageName string) (map[string][]byte, error) {
	return generatePresencePackage(root, packageName, true)
}

func generatePresencePackage(root, packageName string, requireAllRules bool) (map[string][]byte, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return nil, fmt.Errorf("load the Workspace: %w", err)
	}
	input, err := preparePresence(loaded, packageName, requireAllRules)
	if err != nil {
		return nil, err
	}
	out := goemit.Emit(input)
	if err := out.Err(); err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, file := range out.Files {
		files[file.Path] = file.Content
	}
	if _, taken := files[PresenceRulesFile]; taken {
		return nil, fmt.Errorf("goemit wrote %s, the file of the rule list", PresenceRulesFile)
	}
	var list []byte
	list = fmt.Appendf(list, "// Code generated by TEI; DO NOT EDIT.\n\npackage %s\n\n", packageName)
	list = append(list, "// PresenceRules lists every presence rule of this package in rule ID order.\n"...)
	list = append(list, "var PresenceRules = []struct {\n\tID    string\n\tCheck func(func(string) (PresenceReading, error)) (Result, string, error)\n}{\n"...)
	for _, trace := range out.Trace {
		list = fmt.Appendf(list, "\t{%q, %s},\n", trace.Element, trace.Check)
	}
	list = append(list, "}\n"...)
	formatted, err := format.Source(list)
	if err != nil {
		return nil, fmt.Errorf("format %s: %w", PresenceRulesFile, err)
	}
	files[PresenceRulesFile] = formatted
	return files, nil
}

// PresenceRulesFile is the file GeneratePresencePackage adds to goemit's output.
const PresenceRulesFile = "presence_rules.go"
