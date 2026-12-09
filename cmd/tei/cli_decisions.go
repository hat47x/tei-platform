package main

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/workspace"
)

// runDecisionsCommand lists the business decisions a Workspace states, with what
// each one reads and what can be proved about it.
//
// It is the read-only view a business reader starts from: which decisions exist,
// which inputs each one reads, how many rows it states, and what the analysis
// found. It does not apply a decision to a record (that is `tei decide`) and it
// does not accept a decision on the owner's behalf.
func runDecisionsCommand(workspacePath, operatorID, format string, out io.Writer) error {
	if workspacePath == "" {
		return decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decisions requires -workspace"))
	}
	loaded, err := workspace.Load(workspacePath)
	if err != nil {
		return decideFailure(resultCodeWorkspaceLoadFailed, 2, err)
	}
	decisions := loaded.DecisionTables
	if operatorID != "" {
		decisions = nil
		for _, table := range loaded.DecisionTables {
			if string(table.Operator) == operatorID {
				decisions = append(decisions, table)
			}
		}
		if len(decisions) == 0 {
			return decideFailure(resultCodeDecisionNotFound, 1,
				fmt.Errorf("the Workspace states no decision table for %s", operatorID))
		}
	}
	report := buildDecisionsReport(loaded, decisions)
	if format == "json" {
		// The listing moved into the result envelope at v1 (order 6 of #6961).
		// The report itself keeps the shape it had: decisions[] with the rows,
		// the order, the codegen verdict and the findings.
		if _, err := emitResult(out, resultEnvelope("decisions", "", report), 0); err != nil {
			return decideFailure(resultCodeDecisionsFailed, 2, err)
		}
		return nil
	}
	if format == "markdown" {
		// The Markdown form is the page a business reader shares: one section per
		// decision, with the rows and the findings. It is a projection of the
		// same table and analysis the other forms read. The findings about the
		// decisions as a whole (two tables that wait for each other) belong to
		// every page they name, so a shared page does not claim that the
		// analysis proved everything about a decision in a ring.
		graphFindings := workspace.DecisionGraphFindings(workspace.BuildDecisionGraph(loaded))
		for i, table := range decisions {
			if i != 0 {
				if _, err := fmt.Fprintln(out); err != nil {
					return decideFailure(resultCodeDecisionsFailed, 2, err)
				}
			}
			findings := workspace.DecisionFindingsAbout(graphFindings, table.Operator)
			if _, err := fmt.Fprint(out, workspace.RenderDecisionReport(table, findings).Markdown); err != nil {
				return decideFailure(resultCodeDecisionsFailed, 2, err)
			}
		}
		return nil
	}
	if format == "mermaid" {
		// The diagram form shows the shape of the model: which decisions exist and
		// which inputs each reads. It carries no row and no answer, because a
		// diagram is the structure, not the decision.
		if _, err := fmt.Fprint(out, workspace.RenderDecisionDiagramMarkdown(workspace.BuildDecisionGraph(loaded))); err != nil {
			return decideFailure(resultCodeDecisionsFailed, 2, err)
		}
		return nil
	}
	writeDecisionsText(out, report)
	return nil
}

// decisionsReport is the JSON form of the list.
type decisionsReport struct {
	Decisions []decisionEntry `json:"decisions"`
}

// decisionEntry is one decision table in the list.
type decisionEntry struct {
	Operator  string               `json:"operator"`
	File      string               `json:"file"`
	HitPolicy string               `json:"hitPolicy"`
	Inputs    []decisionInputEntry `json:"inputs"`
	Rows      []decisionRowEntry   `json:"rows"`
	// After are the decisions this one is applied after, in the order the mark
	// states them, with the input each answer reaches when the mark states one.
	After []decisionAfterEntry `json:"after,omitempty"`
	// Codegen says whether this table can be lowered into a Go function, and
	// why not when it cannot (§80, §81). A reader comparing decisions sees
	// which ones only answer at run time.
	Codegen decisionCodegenEntry `json:"codegen"`
	// Findings  []decisionFindingView
	Findings []decisionFindingView `json:"findings,omitempty"`
}

// decisionAfterEntry is one order the list states: an earlier decision and,
// when the mark writes it, the input its answer feeds.
type decisionAfterEntry struct {
	// Operator is the decision that is decided first.
	Operator string `json:"operator"`
	// Takes is the input of this decision the earlier answer feeds, when the
	// mark states one. It is empty when the mark states the order alone.
	Takes string `json:"takes,omitempty"`
}

// decisionCodegenEntry says whether a table can become a Go function.
type decisionCodegenEntry struct {
	// Lowerable is true when the generator accepts this table.
	Lowerable bool `json:"lowerable"`
	// Reason is why not, in the reader's words. It is empty when Lowerable.
	Reason string `json:"reason,omitempty"`
}

// decisionInputEntry is one input a decision reads.
type decisionInputEntry struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// decisionRowEntry is one row as the table states it, so a reader sees the
// decision without opening the document.
type decisionRowEntry struct {
	Row        int      `json:"row"`
	Conditions []string `json:"conditions"`
	Answer     string   `json:"answer"`
}

// decisionFindingView is one finding of the analysis.
type decisionFindingView struct {
	Kind string `json:"kind"`
	// Decisions are the decisions the finding is about, when it is about more
	// than the decision it is listed under. A reader of the JSON can tell
	// which decisions a finding concerns without reading the message.
	Decisions []string `json:"decisions,omitempty"`
	Message   string   `json:"message"`
	Witness   string   `json:"witness,omitempty"`
	Rows      []int    `json:"rows,omitempty"`
}

// decisionsReport builds the list from the tables and the analysis.
func buildDecisionsReport(loaded workspace.Result, tables []workspace.DecisionTable) decisionsReport {
	report := decisionsReport{Decisions: make([]decisionEntry, 0, len(tables))}
	graph := workspace.BuildDecisionGraph(loaded)
	graphFindings := workspace.DecisionGraphFindings(graph)
	for _, table := range tables {
		entry := decisionEntry{
			Operator:  string(table.Operator),
			File:      table.File,
			HitPolicy: string(table.HitPolicy),
		}
		// The order is part of what the table states, so the list shows it: a
		// reader comparing decisions sees which one waits for which (§61), and
		// which input an earlier answer reaches (§78).
		for _, after := range table.After {
			entry.After = append(entry.After, decisionAfterEntry{
				Operator: string(after.Operator),
				Takes:    after.Takes,
			})
		}
		// Whether the table can become code is stated beside the rows, so a
		// reader does not have to run the generator to learn it (§81).
		verdict := workspace.DecisionCodegenVerdictFor(table)
		entry.Codegen = decisionCodegenEntry{Lowerable: verdict.Lowerable, Reason: verdict.Reason}
		for _, input := range table.Inputs {
			entry.Inputs = append(entry.Inputs, decisionInputEntry{Name: input.Name, Type: string(input.Input.Type)})
		}
		for i, row := range table.Rows {
			rendered := decisionRowEntry{Row: i + 1, Answer: row.Answer}
			for column, input := range table.Inputs {
				rendered.Conditions = append(rendered.Conditions, renderDecisionCondition(input, row.Conditions[column].Written))
			}
			entry.Rows = append(entry.Rows, rendered)
		}
		for _, finding := range workspace.AnalyzeDecisionTable(table) {
			entry.Findings = append(entry.Findings, decisionFindingView{
				Kind:    string(finding.Kind),
				Message: finding.Message,
				Witness: renderDecisionWitnessText(finding.Witness),
				Rows:    finding.Rows,
			})
		}
		report.Decisions = append(report.Decisions, entry)
	}
	// A finding about two decisions belongs to the list rather than to one
	// table, so it is attached to the first decision it names that the list
	// holds. A finding that names no listed decision is not attached to one:
	// it is about decisions this listing is not about, and putting it under an
	// unrelated decision would say something false about that decision.
	for _, finding := range graphFindings {
		entry := decisionNamedBy(report.Decisions, finding.Decisions)
		if entry == nil {
			continue
		}
		entry.Findings = append(entry.Findings, decisionFindingView{
			Kind:      string(finding.Kind),
			Decisions: decisionNames(finding.Decisions),
			Message:   finding.Message,
		})
	}
	return report
}

// decisionNamedBy finds the first decision the finding is about that the list
// holds. The finding names the decisions it concerns, so it is attached to one
// of them and not to whichever decision happens to come first in the list.
func decisionNamedBy(decisions []decisionEntry, named []core.CanonicalID) *decisionEntry {
	for _, candidate := range named {
		for i := range decisions {
			if decisions[i].Operator == string(candidate) {
				return &decisions[i]
			}
		}
	}
	return nil
}

// decisionNames writes the decisions a finding is about the way a reader names
// them.
func decisionNames(named []core.CanonicalID) []string {
	if len(named) == 0 {
		return nil
	}
	names := make([]string, 0, len(named))
	for _, decision := range named {
		names = append(names, string(decision))
	}
	return names
}

// renderDecisionCondition writes one condition the way the table writes it.
func renderDecisionCondition(input workspace.DecisionInput, written string) string {
	return input.Name + " " + written
}

// renderDecisionWitnessText writes a witness record for a reader.
func renderDecisionWitnessText(witness []workspace.DecisionWitnessValue) string {
	parts := make([]string, 0, len(witness))
	for _, value := range witness {
		parts = append(parts, value.Input+" = "+value.Value)
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.Join(parts, ", ")
}

// writeDecisionsText writes the list the way a business reader reads it: one
// block per decision, the rows as the table states them, and the findings.
func writeDecisionsText(out io.Writer, report decisionsReport) {
	if len(report.Decisions) == 0 {
		fmt.Fprintln(out, "no decision table is stated")
		return
	}
	for i, decision := range report.Decisions {
		if i != 0 {
			fmt.Fprintln(out)
		}
		fmt.Fprintf(out, "%s\t%s\t%s\n", decision.Operator, decision.HitPolicy, decision.File)
		for _, input := range decision.Inputs {
			fmt.Fprintf(out, "\treads %s: %s\n", input.Name, input.Type)
		}
		// The order is stated per decision, so a reader scanning the list sees
		// which decisions wait for which, and which input an answer reaches.
		for _, after := range decision.After {
			if after.Takes != "" {
				fmt.Fprintf(out, "\tafter %s\ttakes %s\n", after.Operator, after.Takes)
				continue
			}
			fmt.Fprintf(out, "\tafter %s\n", after.Operator)
		}
		// A table that cannot become code says so where the reader is already
		// looking, rather than only in the generator's refusal (§81).
		if !decision.Codegen.Lowerable {
			fmt.Fprintf(out, "\tgenerated Go: not lowered (%s)\n", decision.Codegen.Reason)
		}
		for _, row := range decision.Rows {
			fmt.Fprintf(out, "\trow %d\t%s\tanswer %s\n", row.Row, strings.Join(row.Conditions, " / "), row.Answer)
		}
		for _, finding := range decision.Findings {
			line := fmt.Sprintf("\t%s\t%s", finding.Kind, finding.Message)
			if finding.Witness != "" {
				line += " (" + finding.Witness + ")"
			}
			fmt.Fprintln(out, line)
		}
	}
}

// runDecisionsCommandLine parses the command's own flags and runs it.
func runDecisionsCommandLine(args []string, out io.Writer) (int, error) {
	// The JSON form has to be known before the arguments are parsed: a refused
	// flag still owes the caller the envelope it asked for.
	jsonRequested := argvRequestsDecideJSON(args)
	fs := flag.NewFlagSet("decisions", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "decisions: the Workspace to read")
	operatorID := fs.String("operator", "", "decisions: list only this decision")
	format := fs.String("format", "text", "decisions: text, json, markdown or mermaid")
	if err := fs.Parse(args); err != nil {
		return finishDecideCommandLine("decisions", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decisions: %w", err)))
	}
	if fs.NArg() != 0 {
		return finishDecideCommandLine("decisions", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decisions: unexpected argument %q", fs.Arg(0))))
	}
	if *format != "text" && *format != "json" && *format != "markdown" && *format != "mermaid" {
		return finishDecideCommandLine("decisions", jsonRequested, out, 2,
			decideFailure(resultCodeInvalidArgument, 2, fmt.Errorf("decisions: -format is text, json, markdown or mermaid, not %q", *format)))
	}
	if err := runDecisionsCommand(*workspacePath, *operatorID, *format, out); err != nil {
		return finishDecideCommandLine("decisions", jsonRequested, out, 1, err)
	}
	return 0, nil
}
