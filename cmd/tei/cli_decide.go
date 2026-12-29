package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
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
// runDecideCommand applies one decision table to one record written as name and
// value pairs. It is the older entry; a caller that has a record file uses
// runDecideCommandWithRecord.
func runDecideCommand(workspacePath, operatorID, values string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer) error {
	return runDecideCommandWithRecord(workspacePath, operatorID, values, "", bindings, format, out)
}

func runDecideCommandWithRecord(workspacePath, operatorID, values, recordPath string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer) error {
	if workspacePath == "" {
		return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide requires -workspace"))
	}
	if operatorID == "" {
		return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide requires -operator: the decision to apply, named by its operator"))
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return decideFailure(resultCodeWorkspaceLoadFailed, 2, err)
	}
	decision, err := findDecisionTable(loaded, core.CanonicalID(operatorID))
	if err != nil {
		return err
	}
	record, err := parseDecisionRecord(decision, values)
	if err != nil {
		return decideFailure(resultCodeInvalidArgument, 2, err)
	}
	// The table's declared derivations are evaluated over the record before the
	// table is applied. An input supplied by -values and derived from the record
	// is refused: one input has one source, and picking one silently would make
	// the answer depend on which source was read first.
	var derivedInputs []workspace.DerivedInput
	if recordPath != "" {
		derivedValues, derived, err := decideDerivedValues(loaded, decision, recordPath)
		if err != nil {
			return decideFailure(resultCodeInvalidArgument, 2, err)
		}
		derivedInputs = derived
		for _, input := range derived {
			if _, supplied := record[input.Input]; supplied {
				return decideFailure(resultCodeInvalidArgument, 2,
					fmt.Errorf("input %q is derived from the record and also supplied by -values; a decision input has one source", input.Input))
			}
		}
		for name, text := range derivedValues {
			var declaration semantic.OperatorInputDeclaration
			for _, input := range decision.Inputs {
				if input.Name == name {
					declaration = input.Input
				}
			}
			value, err := decisionValue(declaration, text)
			if err != nil {
				return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("derived input %s: %w", name, err))
			}
			record[name] = value
		}
	}
	// The order is stated on the table, so the evaluation decides the
	// predecessors first and offers their answers to the inputs the caller
	// bound. With no bindings this is the same inference as before.
	ordered, err := workspace.ApplyOrderedDecision(loaded, decision.Operator, record, bindings)
	if err != nil {
		return decideFailure(resultCodeDecideFailed, 1, err)
	}
	inference := ordered.Inference
	if format == "json" || format == "markdown" {
		report := makeDecisionReport(decision, inference, ordered.Predecessors, derivedInputs)
		var err error
		if format == "json" {
			err = emitDecideJSON(out, report)
		} else {
			err = writeDecisionMarkdown(out, decision, report)
		}
		if err != nil {
			return decideFailure(resultCodeDecideFailed, 2, err)
		}
		return nil
	}
	for _, predecessor := range ordered.Predecessors {
		if _, err := writeDecisionPredecessor(out, predecessor, format); err != nil {
			return decideFailure(resultCodeDecideFailed, 2, err)
		}
	}
	writeDecisionText(out, decision, inference)
	if len(derivedInputs) != 0 {
		report := makeDecisionReport(decision, inference, ordered.Predecessors, derivedInputs)
		if err := writeDecisionDerivedCausesText(out, report); err != nil {
			return decideFailure(resultCodeDecideFailed, 2, err)
		}
	}
	return nil
}

// findDecisionTable finds the one table of an operator. A decision that names an
// operator with no table, or a Workspace where the operator has two tables, is
// refused rather than guessed. Both are semantic misses about the Workspace
// rather than bad arguments: the caller's operator name is well formed, and the
// envelope says which miss it was.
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
			return workspace.DecisionTable{}, decideFailure(resultCodeDecisionNotFound, 1,
				fmt.Errorf("the Workspace states no decision table"))
		}
		return workspace.DecisionTable{}, decideFailure(resultCodeDecisionNotFound, 1,
			fmt.Errorf("the Workspace has no decision table for %s; it states: %s", operator, strings.Join(names, ", ")))
	case 1:
		return found[0], nil
	}
	return workspace.DecisionTable{}, decideFailure(resultCodeDecisionAmbiguous, 1,
		fmt.Errorf("operator %s has %d decision tables; one decision is stated once", operator, len(found)))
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

// decideDerivedValues reads the caller's record and evaluates the decision's
// declared derivations over it. The record's keys are canonical attribute ids,
// so the caller names the attribute the rules read instead of a local spelling
// this command would have to guess.
func decideDerivedValues(loaded workspace.Result, decision workspace.DecisionTable, recordPath string) (map[string]string, []workspace.DerivedInput, error) {
	raw, err := os.ReadFile(recordPath)
	if err != nil {
		return nil, nil, fmt.Errorf("the record file cannot be read: %w", err)
	}
	var attributes map[string]string
	if err := json.Unmarshal(raw, &attributes); err != nil {
		return nil, nil, fmt.Errorf("the record file is not one JSON object of canonical attribute id to value: %w", err)
	}
	record := workspace.Record{}
	for attribute, text := range attributes {
		record[core.CanonicalID(attribute)] = text
	}
	return workspace.DeriveInputs(loaded, decision, record)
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

// decisionAuthorityLimits states what a decision answer is not. It rides in the
// `authorityLimits` field of the decide envelope, so a caller reading only the
// JSON sees the same non-claims the README states: the answer is a judgement,
// not permission to execute, and an undecided record is not "no obligation".
var decisionAuthorityLimits = []string{
	"the answer is a judgement, not permission to execute (isApproval=false)",
	"approval authority, signature and host authorization belong to their owners",
	"a record the inference could not read stays undecided; undecided is not no-obligation",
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
	// AuthorityLimits states what this answer is not.
	AuthorityLimits []string `json:"authorityLimits"`
	// Reasons says why each row applies or does not, so a reader can check the
	// answer without running the table again.
	Reasons []decisionRowReasonReport `json:"reasons,omitempty"`
	// Predecessors are the earlier decisions whose answers fed this decision,
	// in the order they were decided. They are stated by the table's `after` and
	// the caller's -feed binding.
	Predecessors []decisionPredecessorReport `json:"predecessors,omitempty"`
	// Derived are the truth inputs the mark declares a derivation for, with the
	// rules the mark names and the value the derivation reached. They are only
	// present when a record was supplied with -record: that is the path that
	// reads the record the rules run over.
	Derived []decisionDerivedReport `json:"derived,omitempty"`
}

// decisionDerivedReport is one input filled from the table's declared
// derivations.
//
// Rules are the references the mark declares, in written order. They are not
// the set the evaluation reached: an earlier rule that is not satisfied ends the
// conjunction, so a later declared rule may not have been read at all.
// EvaluatedRules and UndecidedReasons describe this derivation, not a later
// value supplied by a predecessor. ReplacedByPredecessor names that source
// even when it could not supply an answer.
type decisionDerivedReport struct {
	Input                 string                           `json:"input"`
	Rules                 []string                         `json:"rules"`
	Value                 string                           `json:"value,omitempty"`
	Undecided             string                           `json:"undecided,omitempty"`
	EvaluatedRules        []string                         `json:"evaluatedRules"`
	UndecidedReasons      []decisionDerivedUndecidedReport `json:"undecidedReasons,omitempty"`
	ReplacedByPredecessor string                           `json:"replacedByPredecessor,omitempty"`
}

type decisionDerivedUndecidedReport struct {
	Rule      string `json:"rule"`
	Reason    string `json:"reason"`
	Attribute string `json:"attribute,omitempty"`
	Relation  string `json:"relation,omitempty"`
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

type decisionPredecessorReport struct {
	Operator string `json:"operator"`
	Outcome  string `json:"outcome"`
	Row      int    `json:"row,omitempty"`
	Answer   string `json:"answer,omitempty"`
	Input    string `json:"input,omitempty"`
	Offered  bool   `json:"offered"`
}

func makeDecisionPredecessor(predecessor workspace.DecisionPredecessorAnswer) decisionPredecessorReport {
	return decisionPredecessorReport{
		Operator: string(predecessor.Operator),
		Outcome:  string(predecessor.Inference.Outcome),
		Row:      predecessor.Inference.Row,
		Answer:   predecessor.Inference.Answer,
		Input:    predecessor.Input,
		Offered:  predecessor.Offered,
	}
}

func writeDecisionPredecessor(out io.Writer, predecessor workspace.DecisionPredecessorAnswer, format string) (*decisionPredecessorReport, error) {
	report := makeDecisionPredecessor(predecessor)
	if format == "json" {
		return &report, nil
	}
	if predecessor.Offered {
		_, err := fmt.Fprintf(out, "before: %s answered %s (row %d), fed %s\n",
			predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row, predecessor.Input)
		return &report, err
	}
	if predecessor.Inference.Outcome == workspace.DecisionMatched {
		if predecessor.Input != "" {
			_, err := fmt.Fprintf(out, "before: %s answered %s (row %d), could not feed %s\n",
				predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row, predecessor.Input)
			return &report, err
		}
		_, err := fmt.Fprintf(out, "before: %s answered %s (row %d)\n",
			predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row)
		return &report, err
	}
	_, err := fmt.Fprintf(out, "before: %s did not answer (%s)\n",
		predecessor.Operator, predecessor.Inference.Outcome)
	return &report, err
}

func makeDecisionReport(decision workspace.DecisionTable, inference workspace.DecisionInference, predecessors []workspace.DecisionPredecessorAnswer, derived []workspace.DerivedInput) decisionReport {
	report := decisionReport{
		Operator:        string(decision.Operator),
		File:            decision.File,
		Outcome:         string(inference.Outcome),
		Row:             inference.Row,
		Answer:          inference.Answer,
		Rows:            inference.Rows,
		Missing:         inference.Missing,
		Unread:          inference.Unread,
		Reasons:         decideReasonReports(inference.Reasons),
		AuthorityLimits: decisionAuthorityLimits,
	}
	for _, predecessor := range predecessors {
		report.Predecessors = append(report.Predecessors, makeDecisionPredecessor(predecessor))
	}
	for _, input := range derived {
		entry := makeDecisionDerivedReport(input)
		for _, predecessor := range report.Predecessors {
			if predecessor.Input == entry.Input {
				entry.ReplacedByPredecessor = predecessor.Operator
				break
			}
		}
		report.Derived = append(report.Derived, entry)
	}
	return report
}

// makeDecisionDerivedReport reports one derivation. `tei decide -record` and
// `tei view -environment` both use it.
func makeDecisionDerivedReport(input workspace.DerivedInput) decisionDerivedReport {
	entry := decisionDerivedReport{
		Input:          input.Input,
		Rules:          decisionDerivedRuleNames(input.Rules),
		Value:          input.Value,
		Undecided:      input.Undecided,
		EvaluatedRules: decisionDerivedRuleNames(input.EvaluatedRules),
	}
	for _, cause := range input.UndecidedReasons {
		entry.UndecidedReasons = append(entry.UndecidedReasons, decisionDerivedUndecidedReport{
			Rule:      string(cause.Rule),
			Reason:    string(cause.Cause.Reason),
			Attribute: string(cause.Cause.Attribute),
			Relation:  string(cause.Cause.Relation),
		})
	}
	return entry
}

// decisionDerivedRuleNames writes the declared rule references of one derived
// input as the canonical names the mark states.
func decisionDerivedRuleNames(rules []core.CanonicalID) []string {
	names := make([]string, 0, len(rules))
	for _, rule := range rules {
		names = append(names, string(rule))
	}
	return names
}

// emitDecideJSON writes one decide report as the v1 response envelope. The
// report keeps the shape it printed before the envelope; only the level around
// it changed (order 6 of #6961). The outcome of the decision itself
// (matched, no-match, conflict, undecided) is a successful answer, so it rides
// in `result` under `ok:true` and is not a failure.
func emitDecideJSON(out io.Writer, report any) error {
	_, err := emitResult(out, resultEnvelope("decide", "", report), 0)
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

// writeDecisionDerivedCausesText supplements the final undecided answer with
// observed record causes only when the record still supplies the input.
func writeDecisionDerivedCausesText(out io.Writer, report decisionReport) error {
	if report.Outcome != string(workspace.DecisionUndecided) {
		return nil
	}
	for _, input := range report.Derived {
		if input.Value != "" || input.ReplacedByPredecessor != "" {
			continue
		}
		unresolved := false
		for _, name := range report.Unread {
			unresolved = unresolved || name == input.Input
		}
		for _, name := range report.Missing {
			unresolved = unresolved || name == input.Input
		}
		if !unresolved {
			continue
		}
		for _, cause := range input.UndecidedReasons {
			if _, err := fmt.Fprintf(out, "derived %s: rule %s: %s (attribute %s", input.Input, cause.Rule, cause.Reason, cause.Attribute); err != nil {
				return err
			}
			if cause.Relation != "" {
				if _, err := fmt.Fprintf(out, ", relation %s", cause.Relation); err != nil {
					return err
				}
			}
			if _, err := fmt.Fprintln(out, ")"); err != nil {
				return err
			}
		}
	}
	return nil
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
	// The JSON form has to be known before the arguments are parsed: a refused
	// flag still owes the caller the envelope it asked for.
	jsonRequested := argvRequestsDecideJSON(args)
	fs := flag.NewFlagSet("decide", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "decide: the Workspace to read")
	operatorID := fs.String("operator", "", "decide: the decision to apply, named by its operator")
	values := fs.String("values", "", "decide: the record, as name=value pairs separated by commas")
	recordPath := fs.String("record", "", "decide: a JSON object of one record keyed by canonical attribute id; the table's declared truth inputs are derived from it")
	feeds := fs.String("feed", "", "decide: how a predecessor's answer reaches an input, as <operator>=<input> pairs separated by commas")
	recordsPath := fs.String("records", "", "decide: a JSON file of records, each an object of name to value")
	format := fs.String("format", "text", "decide: text, json or markdown")
	if err := fs.Parse(args); err != nil {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: %w", err)))
	}
	if fs.NArg() != 0 {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: unexpected argument %q", fs.Arg(0))))
	}
	if *values != "" && *recordsPath != "" {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: -values and -records state the record twice; write one")))
	}
	if *recordPath != "" && *recordsPath != "" {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: -record applies to one record and -records to a file of them; write one")))
	}
	if *format != "text" && *format != "json" && *format != "markdown" {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: -format is text, json or markdown, not %q", *format)))
	}
	// The bindings are parsed once, before either path: the flag means the
	// same thing whether the caller offers one record or a file of them.
	bindings, err := parseDecisionFeeds(*feeds)
	if err != nil {
		return finishDecideCommandLine("decide", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide: %w", err)))
	}
	if *recordsPath != "" {
		if err := runDecideRecordsCommand(*workspacePath, *operatorID, *recordsPath, bindings, *format, out); err != nil {
			return finishDecideCommandLine("decide", jsonRequested, out, 1, err)
		}
		return 0, nil
	}
	if err := runDecideCommandWithRecord(*workspacePath, *operatorID, *values, *recordPath, bindings, *format, out); err != nil {
		return finishDecideCommandLine("decide", jsonRequested, out, 1, err)
	}
	return 0, nil
}

// parseDecisionFeeds reads `-feed` as pairs of a predecessor's operator and the
// input its answer feeds.
//
// The spelling is the board's own: a predecessor and an input, joined by `=`.
// The order itself is written on the table (ﾂｧ61.1); this flag states only which
// input the answer reaches, because the table writes no binding (ﾂｧ67.2).
func parseDecisionFeeds(feeds string) ([]workspace.DecisionAnswerBinding, error) {
	if strings.TrimSpace(feeds) == "" {
		return nil, nil
	}
	var bindings []workspace.DecisionAnswerBinding
	seen := map[string]bool{}
	for _, pair := range strings.Split(feeds, ",") {
		from, to, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if !ok {
			return nil, fmt.Errorf("-feed %q is not written operator=input", strings.TrimSpace(pair))
		}
		from, to = strings.TrimSpace(from), strings.TrimSpace(to)
		if from == "" || to == "" {
			return nil, fmt.Errorf("-feed %q names no predecessor or no input", strings.TrimSpace(pair))
		}
		if seen[from] {
			return nil, fmt.Errorf("-feed names %s more than once", from)
		}
		seen[from] = true
		bindings = append(bindings, workspace.DecisionAnswerBinding{
			From: core.CanonicalID(from),
			To:   to,
		})
	}
	return bindings, nil
}

// decideRecordFile is the JSON shape of the records file: an array of objects,
// each mapping an input name to the value the record holds.
//
//	[
//	  {"member_class": "standard", "purchase_amount": "5000"},
//	  {"member_class": "premium", "purchase_amount": "0"}
//	]
//
// A value is written the way `-values` writes it: a number as decimal digits, a
// text in quotes or bare, a truth as true or false, and null for no value. A
// whole number is accepted as a JSON number too, because a file of records
// written by hand usually has one.
type decideRecordFile []map[string]any

// runDecideRecordsCommand applies one decision table to every record in a file.
func runDecideRecordsCommand(workspacePath, operatorID, recordsPath string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer) error {
	if workspacePath == "" {
		return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide requires -workspace"))
	}
	if operatorID == "" {
		return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decide requires -operator: the decision to apply, named by its operator"))
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return decideFailure(resultCodeWorkspaceLoadFailed, 2, err)
	}
	decision, err := findDecisionTable(loaded, core.CanonicalID(operatorID))
	if err != nil {
		return err
	}
	records, err := readDecisionRecords(decision, recordsPath)
	if err != nil {
		return err
	}
	// The order is stated on the table and the bindings are the caller's, so a
	// batch asks the same ordered question of every record independently. A
	// predecessor's answer for one record never feeds another.
	ordered, err := workspace.ApplyOrderedDecisionToRecords(loaded, decision.Operator, records, bindings)
	if err != nil {
		return decideFailure(resultCodeDecideFailed, 1, err)
	}
	if format == "json" {
		if err := writeDecideOrderedBatchJSON(out, decision, ordered); err != nil {
			return decideFailure(resultCodeDecideFailed, 2, err)
		}
		return nil
	}
	if format == "markdown" {
		if err := writeDecideRecordsMarkdown(out, decision, ordered); err != nil {
			return decideFailure(resultCodeDecideFailed, 2, err)
		}
		return nil
	}
	writeDecideOrderedBatchText(out, decision, ordered)
	return nil
}

// readDecisionRecords reads the records file and turns each object into a
// decision record. A value of the wrong kind for its input is refused with the
// input's name and the record's position, so the caller knows which row of the
// file to fix.
func readDecisionRecords(decision workspace.DecisionTable, path string) ([]workspace.DecisionRecord, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		// The caller named this path; a missing or unreadable file is an input
		// problem, not a broken Workspace (#7053).
		return nil, decideFailure(resultCodeInputLoadFailed, 2, fmt.Errorf("decide: %w", err))
	}
	var file decideRecordFile
	if err := json.Unmarshal(encoded, &file); err != nil {
		return nil, decideFailure(resultCodeInvalidArgument, 2,
			fmt.Errorf("decide: %s is not a JSON array of records: %w", path, err))
	}
	records := make([]workspace.DecisionRecord, 0, len(file))
	for index, object := range file {
		values := make([]string, 0, len(object))
		names := make([]string, 0, len(object))
		for name := range object {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			text, err := decideCellText(object[name])
			if err != nil {
				return nil, decideFailure(resultCodeInvalidArgument, 2,
					fmt.Errorf("decide: record %d, %s: %w", index, name, err))
			}
			values = append(values, name+"="+text)
		}
		record, err := parseDecisionRecord(decision, strings.Join(values, ","))
		if err != nil {
			return nil, decideFailure(resultCodeInvalidArgument, 2,
				fmt.Errorf("decide: record %d: %w", index, err))
		}
		records = append(records, record)
	}
	return records, nil
}

// decideCellText writes one JSON value the way `-values` writes it, so a file
// and a command line spell the same value the same way.
func decideCellText(value any) (string, error) {
	switch typed := value.(type) {
	case nil:
		return "null", nil
	case string:
		return typed, nil
	case bool:
		if typed {
			return "true", nil
		}
		return "false", nil
	case float64:
		// A JSON number arrives as a float. A decimal with a fraction is
		// written exactly enough to round-trip; a whole number is written
		// without a fraction, because `5000` and `5000.0` are the same number
		// and the shorter spelling is the one a reader expects.
		return strconv.FormatFloat(typed, 'f', -1, 64), nil
	}
	return "", fmt.Errorf("the value %v is not a text, a number, a truth or null", value)
}

// decideBatchReport is the JSON form of one decision applied to many records.
type decideBatchReport struct {
	Operator string                        `json:"operator"`
	File     string                        `json:"file"`
	Counts   workspace.DecisionBatchCounts `json:"counts"`
	// AuthorityLimits states what these answers are not.
	AuthorityLimits []string                  `json:"authorityLimits"`
	Records         []decideBatchRecordReport `json:"records"`
}

// decideBatchRecordReport is one record's answer in the batch report.
type decideBatchRecordReport struct {
	Index   int      `json:"index"`
	Outcome string   `json:"outcome"`
	Row     int      `json:"row,omitempty"`
	Answer  string   `json:"answer,omitempty"`
	Rows    []int    `json:"rows,omitempty"`
	Missing []string `json:"missing,omitempty"`
	Unread  []string `json:"unread,omitempty"`
	// Predecessors are the earlier decisions whose answers fed this record,
	// in the order they were decided. They are stated by the table's `after`
	// and the caller's -feed binding.
	Predecessors []decisionPredecessorReport `json:"predecessors,omitempty"`
}

// decideOrderedBatchRecordReport is one record of a batch, with the earlier
// answers that fed it.
func writeDecideOrderedBatchJSON(out io.Writer, decision workspace.DecisionTable, batch workspace.DecisionOrderedBatch) error {
	report := decideBatchReport{
		Operator:        string(decision.Operator),
		File:            decision.File,
		Counts:          batch.Counts(),
		AuthorityLimits: decisionAuthorityLimits,
	}
	for _, record := range batch.Records {
		entry := decideBatchRecordReport{
			Index:   record.Index,
			Outcome: string(record.Ordered.Inference.Outcome),
			Row:     record.Ordered.Inference.Row,
			Answer:  record.Ordered.Inference.Answer,
			Rows:    record.Ordered.Inference.Rows,
			Missing: record.Ordered.Inference.Missing,
			Unread:  record.Ordered.Inference.Unread,
		}
		for _, predecessor := range record.Ordered.Predecessors {
			entry.Predecessors = append(entry.Predecessors, decisionPredecessorReport{
				Operator: string(predecessor.Operator),
				Outcome:  string(predecessor.Inference.Outcome),
				Row:      predecessor.Inference.Row,
				Answer:   predecessor.Inference.Answer,
				Input:    predecessor.Input,
				Offered:  predecessor.Offered,
			})
		}
		report.Records = append(report.Records, entry)
	}
	return emitDecideJSON(out, report)
}

// writeDecideOrderedBatchText writes a batch, one line per record.
func writeDecideOrderedBatchText(out io.Writer, decision workspace.DecisionTable, batch workspace.DecisionOrderedBatch) {
	counts := batch.Counts()
	fmt.Fprintf(out, "%s\t%d records\tmatched %d\tno-match %d\tconflict %d\tundecided %d\n",
		decision.Operator, len(batch.Records), counts.Matched, counts.NoMatch, counts.Conflict, counts.Undecided)
	for _, record := range batch.Records {
		writeDecisionTextFor(out, decision, record.Index, record.Ordered.Inference)
	}
}

func writeDecideBatchJSON(out io.Writer, decision workspace.DecisionTable, batch workspace.DecisionBatch) error {
	report := decideBatchReport{
		Operator:        string(decision.Operator),
		File:            decision.File,
		Counts:          batch.Counts(),
		AuthorityLimits: decisionAuthorityLimits,
		Records:         make([]decideBatchRecordReport, 0, len(batch.Records)),
	}
	for _, record := range batch.Records {
		report.Records = append(report.Records, decideBatchRecordReport{
			Index:   record.Index,
			Outcome: string(record.Inference.Outcome),
			Row:     record.Inference.Row,
			Answer:  record.Inference.Answer,
			Rows:    record.Inference.Rows,
			Missing: record.Inference.Missing,
			Unread:  record.Inference.Unread,
		})
	}
	return emitDecideJSON(out, report)
}

// writeDecideBatchText writes one line per record, so a reader scanning a file
// sees which records were answered and which were not.
func writeDecideBatchText(out io.Writer, decision workspace.DecisionTable, batch workspace.DecisionBatch) {
	counts := batch.Counts()
	fmt.Fprintf(out, "%s\t%d records\tmatched %d\tno-match %d\tconflict %d\tundecided %d\n",
		decision.Operator, len(batch.Records), counts.Matched, counts.NoMatch, counts.Conflict, counts.Undecided)
	for _, record := range batch.Records {
		writeDecisionTextFor(out, decision, record.Index, record.Inference)
	}
}

// writeDecisionTextFor writes one batch record's answer with its position in the
// file, so a reader can find the record in the file they offered.
func writeDecisionTextFor(out io.Writer, decision workspace.DecisionTable, index int, inference workspace.DecisionInference) {
	switch inference.Outcome {
	case workspace.DecisionMatched:
		fmt.Fprintf(out, "#%d\trow %d\tanswer %s\n", index, inference.Row, inference.Answer)
	case workspace.DecisionNoMatch:
		fmt.Fprintf(out, "#%d\tno row applies\n", index)
	case workspace.DecisionConflict:
		fmt.Fprintf(out, "#%d\tmore than one row applies: rows %s\n", index, joinDecisionRows(inference.Rows))
	case workspace.DecisionUndecided:
		var parts []string
		if len(inference.Unread) != 0 {
			parts = append(parts, "not read: "+strings.Join(inference.Unread, ", "))
		}
		if len(inference.Missing) != 0 {
			parts = append(parts, "no value: "+strings.Join(inference.Missing, ", "))
		}
		fmt.Fprintf(out, "#%d\tundecided (%s)\n", index, strings.Join(parts, "; "))
	}
}
