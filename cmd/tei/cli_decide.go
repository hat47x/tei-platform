package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// runDecideCommand applies one decision table to one record, written as name
// and value pairs. It is the entry a business reader uses to ask "for this
// record, which row applies, and what does it answer?".
//
// The command reads the Workspace, finds the decision, and prints the outcome.
// It does not read a database and it does not write anything: the record is the
// one the caller wrote on the command line, so the answer is about that record
// and no other.
func runDecideCommand(workspacePath, operatorID, values string, format string, out io.Writer) error {
	if workspacePath == "" {
		return fmt.Errorf("decide requires -workspace")
	}
	if operatorID == "" {
		return fmt.Errorf("decide requires -operator: the decision to apply, named by its operator")
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return err
	}
	decision, err := findDecisionTable(loaded, core.CanonicalID(operatorID))
	if err != nil {
		return err
	}
	record, err := parseDecisionRecord(decision, values)
	if err != nil {
		return err
	}
	inference, err := workspace.ApplyDecisionTable(decision, record)
	if err != nil {
		return err
	}
	if format == "json" {
		_, emitErr := emitResult(out, resultEnvelope("decide", "", decisionReport{
			Operator: string(decision.Operator),
			File:     decision.File,
			Outcome:  string(inference.Outcome),
			Row:      inference.Row,
			Answer:   inference.Answer,
			Rows:     inference.Rows,
			Missing:  inference.Missing,
			Unread:   inference.Unread,
			Reasons:  decideReasonReports(inference.Reasons),
		}), 0)
		return emitErr
	}
	writeDecisionText(out, decision, inference)
	return nil
}

// findDecisionTable finds the one table of an operator. A decision that names an
// operator with no table, or a Workspace where the operator has two tables, is
// refused rather than guessed.
func findDecisionTable(loaded workspace.Result, operator core.CanonicalID) (workspace.DecisionTable, error) {
	var found []workspace.DecisionTable
	for _, table := range loaded.DecisionTables {
		if table.Operator == operator {
			found = append(found, table)
		}
	}
	switch len(found) {
	case 0:
		names := make([]string, 0, len(loaded.DecisionTables))
		for _, table := range loaded.DecisionTables {
			names = append(names, string(table.Operator))
		}
		if len(names) == 0 {
			return workspace.DecisionTable{}, fmt.Errorf("the Workspace states no decision table")
		}
		return workspace.DecisionTable{}, fmt.Errorf("the Workspace has no decision table for %s; it states: %s", operator, strings.Join(names, ", "))
	case 1:
		return found[0], nil
	}
	return workspace.DecisionTable{}, fmt.Errorf("operator %s has %d decision tables; one decision is stated once", operator, len(found))
}

// parseDecisionRecord reads the `-values` pairs against the inputs the decision
// reads. A value that is not written for any input, an input left out, and a
// value that is not the input's kind are all refused with the input's name.
func parseDecisionRecord(decision workspace.DecisionTable, values string) (workspace.DecisionRecord, error) {
	inputs := map[string]semantic.OperatorInputDeclaration{}
	var order []string
	for _, input := range decision.Inputs {
		inputs[input.Name] = input.Input
		order = append(order, input.Name)
	}
	record := workspace.DecisionRecord{}
	if strings.TrimSpace(values) != "" {
		for _, pair := range strings.Split(values, ",") {
			if strings.Count(pair, `"`)%2 != 0 {
				return nil, fmt.Errorf("quoted values containing commas or unmatched quotes are not supported")
			}
			name, text, ok := strings.Cut(strings.TrimSpace(pair), "=")
			if !ok {
				return nil, fmt.Errorf("value %q is not written name=value", strings.TrimSpace(pair))
			}
			name, text = strings.TrimSpace(name), strings.TrimSpace(text)
			if _, duplicate := record[name]; duplicate {
				return nil, fmt.Errorf("input %q is supplied more than once", name)
			}
			input, declared := inputs[name]
			if !declared {
				return nil, fmt.Errorf("the decision reads no input named %q; it reads: %s", name, strings.Join(order, ", "))
			}
			value, err := decisionValue(input, text)
			if err != nil {
				return nil, fmt.Errorf("input %s: %w", name, err)
			}
			record[name] = value
		}
	}
	return record, nil
}

// decisionValue reads one written value as the input's kind. The spellings are
// the ones the table's cells use, so a reader does not learn a second notation.
func decisionValue(input semantic.OperatorInputDeclaration, text string) (workspace.DecisionInputValue, error) {
	switch input.Type {
	case semantic.OperatorInputNumber:
		if text == "" || strings.EqualFold(text, "null") {
			return workspace.DecisionInputValue{State: workspace.DecisionValueNull}, nil
		}
		number, err := semantic.ParseOperatorCaseValue(text)
		if err != nil {
			return workspace.DecisionInputValue{}, err
		}
		return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Number: number}, nil
	case semantic.OperatorInputText:
		if strings.EqualFold(text, "null") {
			return workspace.DecisionInputValue{State: workspace.DecisionValueNull}, nil
		}
		return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Text: unquoteDecisionText(text)}, nil
	case semantic.OperatorInputTruth:
		switch text {
		case "true":
			return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: true}, nil
		case "false":
			return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: false}, nil
		case "null":
			return workspace.DecisionInputValue{State: workspace.DecisionValueNull}, nil
		}
		return workspace.DecisionInputValue{}, fmt.Errorf("%q is not a truth; write true, false or null", text)
	}
	return workspace.DecisionInputValue{}, fmt.Errorf("this command decides no table over a %s input", input.Type)
}

// unquoteDecisionText reads a text the way a table cell writes it: the text in
// double quotes. An unquoted text is accepted as the text itself, because on a
// command line the quotes are the shell's to remove.
func unquoteDecisionText(text string) string {
	if len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`) {
		return text[1 : len(text)-1]
	}
	return text
}

// decisionReport is the JSON form of one decision applied to one record.
type decisionReport struct {
	Operator string   `json:"operator"`
	File     string   `json:"file"`
	Outcome  string   `json:"outcome"`
	Row      int      `json:"row,omitempty"`
	Answer   string   `json:"answer,omitempty"`
	Rows     []int    `json:"rows,omitempty"`
	Missing  []string `json:"missing,omitempty"`
	Unread   []string `json:"unread,omitempty"`
	// Reasons says why each row applies or does not, so a reader can check the
	// answer without running the table again.
	Reasons []decisionRowReasonReport `json:"reasons,omitempty"`
}

// decisionRowReasonReport is why one row applies or does not.
type decisionRowReasonReport struct {
	Row        int                       `json:"row"`
	Applies    bool                      `json:"applies"`
	Conditions []decisionConditionReport `json:"conditions"`
}

// decisionConditionReport is one condition of one row and whether it held.
type decisionConditionReport struct {
	Input   string `json:"input"`
	Stated  string `json:"stated"`
	Held    string `json:"held"`
	Matched bool   `json:"matched"`
}

func writeDecisionJSON(out io.Writer, decision workspace.DecisionTable, inference workspace.DecisionInference) error {
	report := decisionReport{
		Operator: string(decision.Operator),
		File:     decision.File,
		Outcome:  string(inference.Outcome),
		Row:      inference.Row,
		Answer:   inference.Answer,
		Rows:     inference.Rows,
		Missing:  inference.Missing,
		Unread:   inference.Unread,
		Reasons:  decideReasonReports(inference.Reasons),
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(append(encoded, byte(10)))
	return err
}

// decideReasonReports turns the inference's reasons into their report form.
func decideReasonReports(reasons []workspace.DecisionRowReason) []decisionRowReasonReport {
	if len(reasons) == 0 {
		return nil
	}
	out := make([]decisionRowReasonReport, 0, len(reasons))
	for _, reason := range reasons {
		report := decisionRowReasonReport{Row: reason.Row, Applies: reason.Applies}
		for _, condition := range reason.Conditions {
			report.Conditions = append(report.Conditions, decisionConditionReport{
				Input:   condition.Input,
				Stated:  condition.Stated,
				Held:    condition.Held,
				Matched: condition.Matched,
			})
		}
		out = append(out, report)
	}
	return out
}

// writeDecisionText writes the answer the way a business reader reads it: which
// row applied and what it answers, or which values the record did not let the
// table be decided from.
func writeDecisionText(out io.Writer, decision workspace.DecisionTable, inference workspace.DecisionInference) {
	switch inference.Outcome {
	case workspace.DecisionMatched:
		fmt.Fprintf(out, "%s\trow %d\tanswer %s\n", decision.Operator, inference.Row, inference.Answer)
	case workspace.DecisionNoMatch:
		fmt.Fprintf(out, "%s\tno row applies to this record\n", decision.Operator)
	case workspace.DecisionConflict:
		fmt.Fprintf(out, "%s\tmore than one row applies: rows %s\n", decision.Operator, joinDecisionRows(inference.Rows))
	case workspace.DecisionUndecided:
		var parts []string
		if len(inference.Unread) != 0 {
			parts = append(parts, "not read: "+strings.Join(inference.Unread, ", "))
		}
		if len(inference.Missing) != 0 {
			parts = append(parts, "no value: "+strings.Join(inference.Missing, ", "))
		}
		fmt.Fprintf(out, "%s\tundecided (%s)\n", decision.Operator, strings.Join(parts, "; "))
	}
}

// joinDecisionRows writes row numbers for a business reader.
func joinDecisionRows(rows []int) string {
	parts := make([]string, 0, len(rows))
	for _, row := range rows {
		parts = append(parts, fmt.Sprintf("%d", row))
	}
	return strings.Join(parts, ", ")
}

// runDecideCommandLine parses the command's own flags and runs it. The command
// reads three values and writes one, so it parses its own FlagSet rather than
// joining the shared one: a flag it does not read is refused here.
func runDecideCommandLine(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "decide: the Workspace to read")
	operatorID := fs.String("operator", "", "decide: the decision to apply, named by its operator")
	values := fs.String("values", "", "decide: the record, as name=value pairs separated by commas")
	format := fs.String("format", "text", "decide: text or json")
	if err := fs.Parse(args); err != nil {
		return 2, fmt.Errorf("decide: %w", err)
	}
	if fs.NArg() != 0 {
		return 2, fmt.Errorf("decide: unexpected argument %q", fs.Arg(0))
	}
	if *format != "text" && *format != "json" {
		return 2, fmt.Errorf("decide: -format is text or json, not %q", *format)
	}
	if err := runDecideCommand(*workspacePath, *operatorID, *values, *format, out); err != nil {
		return 1, err
	}
	return 0, nil
}
