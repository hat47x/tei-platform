package decisiongen

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

// This file generates Go from a decision table.
//
// The generated code is a pure function: it takes the values of one record and
// returns which row applies and the answer it states. It reads no database, no
// clock and no configuration, so the answer depends on the record alone.
//
// The point of generating it is that the table is the source and the Go is a
// projection: changing a cell changes the generated branch, and nothing else in
// the generated file has to be rewritten by hand. That is the claim this package
// is tested against; it is not a claim that the generated code is the product's
// only path to the answer, or that its answers are the business's answers.
//
// What the generated function does NOT do: it does not decide what the answer
// means, it does not authorise an operation, and it does not read a database.
// A record whose value is missing is reported as undecided, never filled in.

// FunctionName is the exported name of the generated function. The caller
// chooses it so the generated file does not depend on a naming rule the table
// does not state.
func FunctionName(operator core.CanonicalID) (string, error) {
	segments := strings.Split(string(operator), ".")
	if len(segments) == 0 {
		return "", fmt.Errorf("operator %q names no segments", operator)
	}
	var builder strings.Builder
	builder.WriteString("Decide")
	for _, segment := range segments {
		if segment == "" {
			return "", fmt.Errorf("operator %q has an empty segment", operator)
		}
		// An operator's segments are lower-case words, often joined by an
		// underscore. The exported function name is one Go identifier, so the
		// underscore is a word boundary rather than a character of the name.
		for _, word := range strings.Split(segment, "_") {
			if word == "" {
				continue
			}
			builder.WriteString(strings.ToUpper(word[:1]))
			builder.WriteString(word[1:])
		}
	}
	return builder.String(), nil
}

// Generate writes one Go file for one decision table.
//
// Every generated file declares the same record and outcome types, so one
// package holds one table (#5836).
//
// The table must already be resolved against the Workspace, so its inputs have
// the types the operator declares. A table with a hit policy this generator does
// not lower is refused rather than generated into a function that picks a row
// the table does not say to pick.
func Generate(table workspace.DecisionTable, packageName string) ([]byte, error) {
	name, err := FunctionName(table.Operator)
	if err != nil {
		return nil, err
	}
	if packageName == "" || packageName == "_" {
		return nil, fmt.Errorf("a package name is required")
	}
	if table.HitPolicy != syntax.DecisionHitPolicyUnique && table.HitPolicy != syntax.DecisionHitPolicyFirst {
		return nil, fmt.Errorf("decision %s has hit policy %q; this generator lowers unique and first only", table.Operator, table.HitPolicy)
	}
	if len(table.Rows) == 0 {
		return nil, fmt.Errorf("decision %s states no rows", table.Operator)
	}
	// A generated function decides one record and nothing else: it has no
	// Workspace, so it cannot decide the decision a table is applied after, and
	// it has no earlier answer to feed an input. Lowering such a table would
	// produce a function that silently ignores the order and the feed, and that
	// answers from an input the caller never set while the reader who wrote
	// `takes` believed the answer came from the earlier decision (§61, §78).
	// Refusing is the honest answer; lowering is not.
	for _, after := range table.After {
		return nil, fmt.Errorf(
			"decision %s is applied after %s, and a generated function has no earlier decision to decide or answer to feed; this generator does not lower a table that states an order",
			table.Operator, after.Operator,
		)
	}
	for _, input := range table.Inputs {
		switch input.Input.Type {
		case semantic.OperatorInputNumber, semantic.OperatorInputText, semantic.OperatorInputTruth:
		default:
			return nil, fmt.Errorf("decision %s reads input %s as %s, which this generator does not lower", table.Operator, input.Name, input.Input.Type)
		}
	}

	// The same refusals the list states, so the two cannot drift apart.
	if verdict := workspace.DecisionCodegenVerdictFor(table); !verdict.Lowerable {
		return nil, fmt.Errorf("decision %s: %s", table.Operator, verdict.Reason)
	}

	var file strings.Builder
	file.WriteString("// Code generated from a TEI decision table. DO NOT EDIT.\n")
	file.WriteString("//\n")
	file.WriteString("// Decision: " + string(table.Operator) + "\n")
	file.WriteString("// Source: " + table.File + "\n")
	file.WriteString("//\n")
	file.WriteString("// The table is the source. Change a condition cell or an answer there and\n")
	file.WriteString("// this file changes; it is a projection of the table, not a second statement\n")
	file.WriteString("// of the decision.\n")
	file.WriteString("\npackage " + packageName + "\n\n")

	// Unreadable marks an input the caller did not state.
	file.WriteString("// DecisionInputState says what a caller stated about one input.\n")
	file.WriteString("type DecisionInputState int\n\n")
	file.WriteString("const (\n")
	file.WriteString("\t// DecisionInputPresent: the record holds a value of the input's kind.\n")
	file.WriteString("\tDecisionInputPresent DecisionInputState = iota\n")
	file.WriteString("\t// DecisionInputNull: the record holds no value for the input.\n")
	file.WriteString("\tDecisionInputNull\n")
	file.WriteString("\t// DecisionInputUnread: the caller stated nothing, so the input was not read.\n")
	file.WriteString("\tDecisionInputUnread\n")
	file.WriteString(")\n\n")

	// The record: one field per input, each of the input's kind.
	file.WriteString("// DecisionRecord is one record offered to the decision.\n")
	file.WriteString("type DecisionRecord struct {\n")
	for _, input := range table.Inputs {
		file.WriteString(fmt.Sprintf("\t%s %s\n", workspace.DecisionFieldName(input.Name), kindName(input.Input.Type)))
	}
	file.WriteString("}\n\n")
	file.WriteString("// decisionInputNumber is one number the record states.\n")
	file.WriteString("type decisionInputNumber struct {\n")
	file.WriteString("\tState DecisionInputState\n")
	file.WriteString("\tValue string // the decimal as the record spells it\n")
	file.WriteString("}\n\n")
	file.WriteString("// decisionInputText is one text the record states.\n")
	file.WriteString("type decisionInputText struct {\n")
	file.WriteString("\tState DecisionInputState\n")
	file.WriteString("\tValue string\n")
	file.WriteString("}\n\n")
	file.WriteString("// decisionInputTruth is one truth the record states.\n")
	file.WriteString("type decisionInputTruth struct {\n")
	file.WriteString("\tState DecisionInputState\n")
	file.WriteString("\tValue bool\n")
	file.WriteString("}\n\n")

	file.WriteString("// DecisionOutcome is what the decision made of the record.\n")
	file.WriteString("type DecisionOutcome int\n\n")
	file.WriteString("const (\n")
	file.WriteString("\t// DecisionMatched: exactly one row applies.\n")
	file.WriteString("\tDecisionMatched DecisionOutcome = iota\n")
	file.WriteString("\t// DecisionNoMatch: the record holds every value the table reads and no row applies.\n")
	file.WriteString("\tDecisionNoMatch\n")
	file.WriteString("\t// DecisionConflict: more than one row applies.\n")
	file.WriteString("\tDecisionConflict\n")
	file.WriteString("\t// DecisionUndecided: a value the table reads is missing or was not read.\n")
	file.WriteString("\tDecisionUndecided\n")
	file.WriteString(")\n\n")

	file.WriteString("// DecisionAnswer is what the decision made of one record.\n")
	file.WriteString("type DecisionAnswer struct {\n")
	file.WriteString("\tOutcome DecisionOutcome\n")
	file.WriteString("\tRow     int    // 1-based; set when Outcome is DecisionMatched\n")
	file.WriteString("\tAnswer  string // set when Outcome is DecisionMatched\n")
	file.WriteString("}\n\n")

	file.WriteString(fmt.Sprintf("// %s applies the decision table of %s to one record.\n", name, table.Operator))
	file.WriteString("//\n")
	file.WriteString("// The table is the source of the branches below. A record that does not\n")
	file.WriteString("// state a value the table reads is undecided, not answered from a default.\n")
	file.WriteString(fmt.Sprintf("func %s(record DecisionRecord) (DecisionAnswer, error) {\n", name))
	// Undecided first: an input that is null or unread leaves the question open.
	file.WriteString("\t// A value nobody read comes before a value the record does not hold: reading\n")
	file.WriteString("\t// more could settle the first, and nothing settles the second.\n")
	for _, input := range table.Inputs {
		field := "record." + workspace.DecisionFieldName(input.Name)
		file.WriteString(fmt.Sprintf("\tif %s.State == DecisionInputUnread {\n", field))
		file.WriteString("\t\treturn DecisionAnswer{Outcome: DecisionUndecided}, nil\n")
		file.WriteString("\t}\n")
	}
	for _, input := range table.Inputs {
		field := "record." + workspace.DecisionFieldName(input.Name)
		file.WriteString(fmt.Sprintf("\tif %s.State == DecisionInputNull {\n", field))
		file.WriteString("\t\treturn DecisionAnswer{Outcome: DecisionUndecided}, nil\n")
		file.WriteString("\t}\n")
	}
	file.WriteString("\tmatched := 0\n")
	file.WriteString("\tanswer := \"\"\n")
	for i, row := range table.Rows {
		var conditions []string
		for column, input := range table.Inputs {
			condition, err := conditionExpression(input, row.Conditions[column])
			if err != nil {
				return nil, err
			}
			conditions = append(conditions, condition)
		}
		file.WriteString(fmt.Sprintf("\tif %s {\n", strings.Join(conditions, " && ")))
		if table.HitPolicy == syntax.DecisionHitPolicyFirst {
			// Under first the table's order is a priority: an earlier row
			// already answered, so a later row that also applies does not make
			// the answer a conflict. The generated function therefore keeps the
			// first row it saw.
			file.WriteString("\t\tif matched == 0 {\n")
			file.WriteString(fmt.Sprintf("\t\t\tmatched = %d\n", i+1))
			file.WriteString(fmt.Sprintf("\t\t\tanswer = %q\n", row.Answer))
			file.WriteString("\t\t}\n")
		} else {
			file.WriteString("\t\tif matched != 0 {\n")
			file.WriteString("\t\t\treturn DecisionAnswer{Outcome: DecisionConflict}, nil\n")
			file.WriteString("\t\t}\n")
			file.WriteString(fmt.Sprintf("\t\tmatched = %d\n", i+1))
			file.WriteString(fmt.Sprintf("\t\tanswer = %q\n", row.Answer))
		}
		file.WriteString("\t}\n")
	}
	file.WriteString("\tif matched == 0 {\n")
	file.WriteString("\t\treturn DecisionAnswer{Outcome: DecisionNoMatch}, nil\n")
	file.WriteString("\t}\n")
	file.WriteString("\treturn DecisionAnswer{Outcome: DecisionMatched, Row: matched, Answer: answer}, nil\n")
	file.WriteString("}\n")
	return []byte(file.String()), nil
}

// conditionExpression writes one condition cell as a Go expression on the
// record's field.
func conditionExpression(input workspace.DecisionInput, cell workspace.DecisionCellValue) (string, error) {
	field := "record." + workspace.DecisionFieldName(input.Name)
	switch input.Input.Type {
	case semantic.OperatorInputNumber:
		if cell.Kind != syntax.DecisionCellNumberRange {
			return "", fmt.Errorf("decision input %s is a number, but the cell %q is not a range", input.Name, cell.Written)
		}
		return numberRangeExpression(field+".Value", cell.RangeValue, cell.Written)
	case semantic.OperatorInputText:
		return fmt.Sprintf("%s.Value == %q", field, cell.ExactValue), nil
	case semantic.OperatorInputTruth:
		return fmt.Sprintf("%s.Value == %t", field, cell.ExactValue == "true"), nil
	}
	return "", fmt.Errorf("decision input %s is read as %s, which this generator does not lower", input.Name, input.Input.Type)
}

// numberRangeExpression writes a range as comparisons on a decimal spelling. The
// comparison is delegated to a helper the emitted file declares, so the exact
// decimal arithmetic is written once and the branch reads as the table's cells
// do.
func numberRangeExpression(spelling string, r syntax.DecisionRange, written string) (string, error) {
	var parts []string
	if r.Lower != nil {
		operator := "<="
		if !r.LowerClosed {
			operator = "<"
		}
		parts = append(parts, fmt.Sprintf("decisionNumberAtLeast(%s, %q, %t)", spelling, r.Lower.RatString(), operator == "<="))
	}
	if r.Upper != nil {
		parts = append(parts, fmt.Sprintf("decisionNumberAtMost(%s, %q, %t)", spelling, r.Upper.RatString(), r.UpperClosed))
	}
	if len(parts) == 0 {
		return "", fmt.Errorf("condition %q states no bound", written)
	}
	return strings.Join(parts, " && "), nil
}

// kindName is the Go field type of one input kind.
func kindName(kind semantic.OperatorInput) string {
	switch kind {
	case semantic.OperatorInputNumber:
		return "decisionInputNumber"
	case semantic.OperatorInputText:
		return "decisionInputText"
	case semantic.OperatorInputTruth:
		return "decisionInputTruth"
	}
	return "decisionInputUnknown"
}
