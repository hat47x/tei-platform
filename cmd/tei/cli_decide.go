package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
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
func runDecideCommand(workspacePath, operatorID, values string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer) error {
	return runDecideCommandWithScope(workspacePath, operatorID, values, bindings, format, out, false)
}

func runDecideCommandWithScope(workspacePath, operatorID, values string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer, scoped bool) error {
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
	inputs, addresses, err := decisionInputVocabulary(loaded, decision, scoped)
	if err != nil {
		return err
	}
	record, err := parseDecisionRecord(inputs, values)
	if err != nil {
		return err
	}
	// The order is stated on the table, so the evaluation decides the
	// predecessors first and offers their answers to the inputs the caller
	// bound. With no bindings this is the same inference as before.
	var ordered workspace.DecisionOrderedInference
	if scoped {
		batch, err := workspace.ApplyOrderedDecisionToScopedRecords(loaded, decision.Operator,
			[]workspace.DecisionScopedRecord{scopeDecisionRecord(record, addresses)}, bindings)
		if err != nil {
			return err
		}
		ordered = batch.Records[0].Ordered
	} else {
		ordered, err = workspace.ApplyOrderedDecision(loaded, decision.Operator, record, bindings)
		if err != nil {
			return err
		}
	}
	for _, predecessor := range ordered.Predecessors {
		if _, err := writeDecisionPredecessor(out, predecessor, format); err != nil {
			return err
		}
	}
	inference := ordered.Inference
	if format == "json" {
		return writeDecisionJSONWithPredecessors(out, decision, inference, ordered.Predecessors)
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

// decisionInputAddress is a CLI adapter address, not a new DSL identifier.
// The declaration's operator ID and local port remain separate in evaluation.
type decisionInputAddress struct {
	operator core.CanonicalID
	port     string
}

// decisionInputVocabulary collects reachable input declarations. The old
// flat spelling remains the default. Explicit scoped mode uses operator:port
// and never accepts a bare port or infers sharing from its local name.
func decisionInputVocabulary(loaded workspace.Result, root workspace.DecisionTable, scoped bool) (workspace.DecisionTable, map[string]decisionInputAddress, error) {
	result := root
	result.Inputs = nil
	seen := map[core.CanonicalID]bool{}
	names := map[string]workspace.DecisionInput{}
	addresses := map[string]decisionInputAddress{}
	var visit func(workspace.DecisionTable) error
	visit = func(table workspace.DecisionTable) error {
		if seen[table.Operator] {
			return nil
		}
		seen[table.Operator] = true
		for _, input := range table.Inputs {
			port := input.Name
			if scoped {
				input.Name = string(table.Operator) + ":" + port
			}
			if prior, exists := names[input.Name]; exists {
				if scoped {
					return fmt.Errorf("decision %s declares input %q more than once", table.Operator, port)
				}
				if prior.Input.Type != input.Input.Type {
					return fmt.Errorf("input %q has incompatible kinds in %s (%s) and %s (%s); use -scoped with operator:port",
						input.Name, addresses[input.Name].operator, prior.Input.Type, table.Operator, input.Input.Type)
				}
				continue
			}
			names[input.Name] = input
			addresses[input.Name] = decisionInputAddress{operator: table.Operator, port: port}
			result.Inputs = append(result.Inputs, input)
		}
		for _, after := range table.After {
			predecessor, err := findDecisionTable(loaded, after.Operator)
			if err != nil {
				return err
			}
			if err := visit(predecessor); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(root); err != nil {
		return workspace.DecisionTable{}, nil, err
	}
	return result, addresses, nil
}

// scopeDecisionRecord receives only keys already checked against the explicit
// vocabulary. No unqualified fallback or cross-operator copying is performed.
func scopeDecisionRecord(record workspace.DecisionRecord, addresses map[string]decisionInputAddress) workspace.DecisionScopedRecord {
	scoped := workspace.DecisionScopedRecord{}
	for key, value := range record {
		address := addresses[key]
		local := scoped[address.operator]
		if local == nil {
			local = workspace.DecisionRecord{}
			scoped[address.operator] = local
		}
		local[address.port] = value
	}
	return scoped
}

// parseDecisionRecord reads the `-values` pairs against the input vocabulary.
// Unknown names and incorrect kinds are refused with the input's name.
// An omitted input remains unread; evaluation, not parsing, decides whether
// it is required.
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
	// Predecessors are the earlier decisions whose answers fed this decision,
	// in the order they were decided. They are stated by the table's `after` and
	// the caller's -feed binding.
	Predecessors []decisionPredecessorReport `json:"predecessors,omitempty"`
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
	Operator     string                      `json:"operator"`
	Outcome      string                      `json:"outcome"`
	Row          int                         `json:"row,omitempty"`
	Answer       string                      `json:"answer,omitempty"`
	Input        string                      `json:"input,omitempty"`
	Offered      bool                        `json:"offered"`
	Rows         []int                       `json:"rows,omitempty"`
	Missing      []string                    `json:"missing,omitempty"`
	Unread       []string                    `json:"unread,omitempty"`
	Reasons      []decisionRowReasonReport   `json:"reasons,omitempty"`
	Predecessors []decisionPredecessorReport `json:"predecessors,omitempty"`
	CycleCut     bool                        `json:"cycleCut,omitempty"`
}

func decisionPredecessorEvidence(predecessor workspace.DecisionPredecessorAnswer) decisionPredecessorReport {
	report := decisionPredecessorReport{
		Operator:  string(predecessor.Operator),
		Outcome:   string(predecessor.Inference.Outcome),
		Row:       predecessor.Inference.Row,
		Answer:    predecessor.Inference.Answer,
		Input:     predecessor.Input,
		Offered:   predecessor.Offered,
		Rows:      predecessor.Inference.Rows,
		Missing:   predecessor.Inference.Missing,
		Unread:    predecessor.Inference.Unread,
		Reasons:   decideReasonReports(predecessor.Inference.Reasons),
		CycleCut:  predecessor.CycleCut,
	}
	for _, earlier := range predecessor.Predecessors {
		report.Predecessors = append(report.Predecessors, decisionPredecessorEvidence(earlier))
	}
	return report
}

func writeDecisionPredecessor(out io.Writer, predecessor workspace.DecisionPredecessorAnswer, format string) (*decisionPredecessorReport, error) {
	evidence := decisionPredecessorEvidence(predecessor)
	report := &evidence
	if format == "json" {
		return report, nil
	}
	for _, earlier := range predecessor.Predecessors {
		if _, err := writeDecisionPredecessor(out, earlier, format); err != nil {
			return report, err
		}
	}
	if predecessor.CycleCut {
		_, err := fmt.Fprintf(out, "before: %s did not answer (cycle cut)\n", predecessor.Operator)
		return report, err
	}
	if predecessor.Offered {
		_, err := fmt.Fprintf(out, "before: %s answered %s (row %d), fed %s\n",
			predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row, predecessor.Input)
		return report, err
	}
	if predecessor.Inference.Outcome == workspace.DecisionMatched {
		if predecessor.Input != "" {
			_, err := fmt.Fprintf(out, "before: %s answered %s (row %d), could not feed %s\n",
				predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row, predecessor.Input)
			return report, err
		}
		_, err := fmt.Fprintf(out, "before: %s answered %s (row %d)\n",
			predecessor.Operator, predecessor.Inference.Answer, predecessor.Inference.Row)
		return report, err
	}
	_, err := fmt.Fprintf(out, "before: %s did not answer (%s)\n",
		predecessor.Operator, predecessor.Inference.Outcome)
	return report, err
}

func writeDecisionJSONWithPredecessors(
	out io.Writer,
	decision workspace.DecisionTable,
	inference workspace.DecisionInference,
	predecessors []workspace.DecisionPredecessorAnswer,
) error {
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
	for _, predecessor := range predecessors {
		entry, err := writeDecisionPredecessor(out, predecessor, "json")
		if err != nil {
			return err
		}
		report.Predecessors = append(report.Predecessors, *entry)
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(encoded))
	return err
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
	feeds := fs.String("feed", "", "decide: how a predecessor's answer reaches an input, as <operator>=<input> pairs separated by commas")
	recordsPath := fs.String("records", "", "decide: a JSON file of records, each an object of name to value")
	format := fs.String("format", "text", "decide: text or json")
	scoped := fs.Bool("scoped", false, "decide: input names are operator:port in -values or -records; no bare names")
	if err := fs.Parse(args); err != nil {
		return 2, fmt.Errorf("decide: %w", err)
	}
	if fs.NArg() != 0 {
		return 2, fmt.Errorf("decide: unexpected argument %q", fs.Arg(0))
	}
	if *values != "" && *recordsPath != "" {
		return 2, fmt.Errorf("decide: -values and -records state the record twice; write one")
	}
	if *format != "text" && *format != "json" {
		return 2, fmt.Errorf("decide: -format is text or json, not %q", *format)
	}
	// The bindings are parsed once, before either path: the flag means the
	// same thing whether the caller offers one record or a file of them.
	bindings, err := parseDecisionFeeds(*feeds)
	if err != nil {
		return 2, fmt.Errorf("decide: %w", err)
	}
	if *recordsPath != "" {
		if err := runDecideRecordsCommandWithScope(*workspacePath, *operatorID, *recordsPath, bindings, *format, out, *scoped); err != nil {
			return 1, err
		}
		return 0, nil
	}
	if err := runDecideCommandWithScope(*workspacePath, *operatorID, *values, bindings, *format, out, *scoped); err != nil {
		return 1, err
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

// runDecideRecordsCommand applies one decision table to every record in a file.
func runDecideRecordsCommand(workspacePath, operatorID, recordsPath string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer) error {
	return runDecideRecordsCommandWithScope(workspacePath, operatorID, recordsPath, bindings, format, out, false)
}

func runDecideRecordsCommandWithScope(workspacePath, operatorID, recordsPath string, bindings []workspace.DecisionAnswerBinding, format string, out io.Writer, scoped bool) error {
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
	inputs, addresses, err := decisionInputVocabulary(loaded, decision, scoped)
	if err != nil {
		return err
	}
	records, err := readDecisionRecords(inputs, recordsPath)
	if err != nil {
		return err
	}
	// The order is stated on the table and the bindings are the caller's, so a
	// batch asks the same ordered question of every record independently. A
	// predecessor's answer for one record never feeds another.
	var ordered workspace.DecisionOrderedBatch
	if scoped {
		scopedRecords := make([]workspace.DecisionScopedRecord, 0, len(records))
		for _, record := range records {
			scopedRecords = append(scopedRecords, scopeDecisionRecord(record, addresses))
		}
		ordered, err = workspace.ApplyOrderedDecisionToScopedRecords(loaded, decision.Operator, scopedRecords, bindings)
	} else {
		ordered, err = workspace.ApplyOrderedDecisionToRecords(loaded, decision.Operator, records, bindings)
	}
	if err != nil {
		return err
	}
	if format == "json" {
		return writeDecideOrderedBatchJSON(out, decision, ordered)
	}
	writeDecideOrderedBatchText(out, decision, ordered)
	return nil
}

// readDecisionRecords decodes JSON records directly against the input vocabulary.
// JSON strings are data, not fragments of the comma-separated -values syntax.
// An absent key, JSON null, and a literal text "null" have different meanings.
// Decimal strings and true/false strings remain supported for existing files.
func readDecisionRecords(decision workspace.DecisionTable, path string) ([]workspace.DecisionRecord, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("decide: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	inputs := make(map[string]semantic.OperatorInputDeclaration, len(decision.Inputs))
	for _, input := range decision.Inputs {
		inputs[input.Name] = input.Input
	}
	open, err := decoder.Token()
	if err != nil || open != json.Delim('[') {
		return nil, fmt.Errorf("decide: %s is not a JSON array of records", path)
	}
	records := make([]workspace.DecisionRecord, 0)
	for decoder.More() {
		index := len(records)
		open, err := decoder.Token()
		if err != nil || open != json.Delim('{') {
			return nil, fmt.Errorf("decide: record %d is not a JSON object", index)
		}
		record := workspace.DecisionRecord{}
		for decoder.More() {
			key, err := decoder.Token()
			if err != nil {
				return nil, fmt.Errorf("decide: record %d: %w", index, err)
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("decide: record %d has a non-string key", index)
			}
			if _, duplicate := record[name]; duplicate {
				return nil, fmt.Errorf("decide: record %d, input %q is supplied more than once", index, name)
			}
			input, declared := inputs[name]
			if !declared {
				return nil, fmt.Errorf("decide: record %d, unknown input %q", index, name)
			}
			var raw any
			if err := decoder.Decode(&raw); err != nil {
				return nil, fmt.Errorf("decide: record %d, %s: %w", index, name, err)
			}
			value, err := decisionJSONValue(input, raw)
			if err != nil {
				return nil, fmt.Errorf("decide: record %d, %s: %w", index, name, err)
			}
			record[name] = value
		}
		close, err := decoder.Token()
		if err != nil || close != json.Delim('}') {
			return nil, fmt.Errorf("decide: record %d has no closing object delimiter", index)
		}
		records = append(records, record)
	}
	close, err := decoder.Token()
	if err != nil || close != json.Delim(']') {
		return nil, fmt.Errorf("decide: %s has no closing array delimiter", path)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return nil, fmt.Errorf("decide: %s has data after the JSON array of records", path)
	}
	return records, nil
}

func decisionJSONValue(input semantic.OperatorInputDeclaration, raw any) (workspace.DecisionInputValue, error) {
	if raw == nil {
		return workspace.DecisionInputValue{State: workspace.DecisionValueNull}, nil
	}
	switch input.Type {
	case semantic.OperatorInputText:
		if text, ok := raw.(string); ok {
			return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Text: text}, nil
		}
	case semantic.OperatorInputNumber:
		var text string
		switch value := raw.(type) {
		case json.Number:
			var err error
			text, err = decisionJSONNumberText(value)
			if err != nil {
				return workspace.DecisionInputValue{}, err
			}
		case string:
			text = strings.TrimSpace(value)
		default:
			return workspace.DecisionInputValue{}, fmt.Errorf("expected a JSON number or decimal string, got %T", raw)
		}
		number, err := semantic.ParseOperatorCaseValue(text)
		if err != nil {
			return workspace.DecisionInputValue{}, err
		}
		return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Number: number}, nil
	case semantic.OperatorInputTruth:
		switch value := raw.(type) {
		case bool:
			return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: value}, nil
		case string:
			switch strings.TrimSpace(value) {
			case "true":
				return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: true}, nil
			case "false":
				return workspace.DecisionInputValue{State: workspace.DecisionValuePresent, Truth: false}, nil
			}
		}
	}
	return workspace.DecisionInputValue{}, fmt.Errorf("expected a %s value, got %T (%v)", input.Type, raw, raw)
}

// decisionJSONNumberText preserves the exact decimal value of a JSON number.
// The DSL number reader accepts decimal digits, not exponent notation. Expand
// JSON exponent notation without a binary float or rounding. Bound expansion
// explicitly so a short input cannot request an arbitrarily large allocation.
func decisionJSONNumberText(number json.Number) (string, error) {
	text := number.String()
	i := strings.IndexAny(text, "eE")
	if i < 0 {
		return text, nil
	}
	exponent, err := strconv.Atoi(text[i+1:])
	if err != nil || exponent < -10000 || exponent > 10000 {
		return "", fmt.Errorf("JSON number %q has an exponent outside the supported range -10000..10000", text)
	}
	mantissa := text[:i]
	sign := ""
	if strings.HasPrefix(mantissa, "-") {
		sign, mantissa = "-", mantissa[1:]
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := whole + fraction
	point := len(whole) + exponent
	switch {
	case point <= 0:
		return sign + "0." + strings.Repeat("0", -point) + digits, nil
	case point >= len(digits):
		return sign + digits + strings.Repeat("0", point-len(digits)), nil
	default:
		return sign + digits[:point] + "." + digits[point:], nil
	}
}

// decideBatchReport is the JSON form of one decision applied to many records.
type decideBatchReport struct {
	Operator string                        `json:"operator"`
	File     string                        `json:"file"`
	Counts   workspace.DecisionBatchCounts `json:"counts"`
	Records  []decideBatchRecordReport     `json:"records"`
}

// decideBatchRecordReport is one record's answer in the batch report.
type decideBatchRecordReport struct {
	Index   int                       `json:"index"`
	Outcome string                    `json:"outcome"`
	Row     int                       `json:"row,omitempty"`
	Answer  string                    `json:"answer,omitempty"`
	Rows    []int                     `json:"rows,omitempty"`
	Missing []string                  `json:"missing,omitempty"`
	Unread  []string                  `json:"unread,omitempty"`
	Reasons []decisionRowReasonReport `json:"reasons,omitempty"`
	// Predecessors are the earlier decisions whose answers fed this record,
	// in the order they were decided. They are stated by the table's `after`
	// and the caller's -feed binding.
	Predecessors []decisionPredecessorReport `json:"predecessors,omitempty"`
}

// decideOrderedBatchRecordReport is one record of a batch, with the earlier
// answers that fed it.
func writeDecideOrderedBatchJSON(out io.Writer, decision workspace.DecisionTable, batch workspace.DecisionOrderedBatch) error {
	report := decideBatchReport{
		Operator: string(decision.Operator),
		File:     decision.File,
		Counts:   batch.Counts(),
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
			Reasons: decideReasonReports(record.Ordered.Inference.Reasons),
		}
		for _, predecessor := range record.Ordered.Predecessors {
			entry.Predecessors = append(entry.Predecessors, decisionPredecessorEvidence(predecessor))
		}
		report.Records = append(report.Records, entry)
	}
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, string(encoded))
	return err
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
		Operator: string(decision.Operator),
		File:     decision.File,
		Counts:   batch.Counts(),
		Records:  make([]decideBatchRecordReport, 0, len(batch.Records)),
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
	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	_, err = out.Write(append(encoded, byte(10)))
	return err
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
