package studiohost

import "tei/internal/workspace"

// This file projects the business decisions a Workspace states as a read-only
// document for the Studio.
//
// The document is a projection, not an acceptance: it shows the tables, their
// rows, the findings the analysis proves, and one page per decision. It grants
// nothing, and a Studio surface that shows it is showing what the source says,
// not what the business has accepted.

// DecisionProjection is what the Studio shows for the decisions of one
// Workspace.
type DecisionProjection struct {
	// Operator is the decision's operator.
	Operator string `json:"operator"`
	// File is where the table is written.
	File string `json:"file"`
	// HitPolicy is the policy the table states.
	HitPolicy string `json:"hitPolicy"`
	// AnswerKind is the kind every answer is written as, when the mark states
	// one.
	AnswerKind string `json:"answerKind,omitempty"`
	// Inputs are the table's inputs.
	Inputs []DecisionProjectionInput `json:"inputs"`
	// Rows are the body rows, in the table's own order.
	Rows []DecisionProjectionRow `json:"rows"`
	// After names the decisions this one is applied after.
	After []string `json:"after,omitempty"`
	// Findings are what the analysis proved about this table, with the record
	// each finding is about.
	Findings []DecisionProjectionFinding `json:"findings,omitempty"`
	// Page is the Markdown page the same reader can share.
	Page string `json:"page,omitempty"`
}

// DecisionProjectionInput is one input of a decision.
type DecisionProjectionInput struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// DecisionProjectionRow is one row of a decision, with its cells as written.
type DecisionProjectionRow struct {
	Row        int      `json:"row"`
	Conditions []string `json:"conditions"`
	Answer     string   `json:"answer"`
}

// DecisionProjectionFinding is one finding of the analysis.
type DecisionProjectionFinding struct {
	Kind string `json:"kind"`
	// Message is the finding in the words of the table.
	Message string `json:"message"`
	// Witness is one record the finding is about, when it carries one.
	Witness string `json:"witness,omitempty"`
	// Rows are the row numbers the finding is about.
	Rows []int `json:"rows,omitempty"`
}

// DecisionProjectionDocument is the read-only document the Studio shows.
type DecisionProjectionDocument struct {
	// Decisions are the tables the Workspace states, in the order the Load
	// read them.
	Decisions []DecisionProjection `json:"decisions"`
	// Graph is the decisions and inputs as a Mermaid flowchart.
	Graph string `json:"graph,omitempty"`
}

// DecisionProjectionResponse distinguishes a loaded document from a failure.
type DecisionProjectionResponse struct {
	OK      bool                        `json:"ok"`
	Value   *DecisionProjectionDocument `json:"value,omitempty"`
	Failure *Failure                    `json:"failure,omitempty"`
}

// InspectDecisions projects the decisions of one Workspace, and nothing else.
//
// The projection reads the same Load the other inspections read, so the table
// the Studio shows is the table the validator checked. A decision table the
// Load refused does not reach the projection: an unreadable table is not a
// table to display.
func (h *ReadOnly) InspectDecisions(id string) DecisionProjectionResponse {
	root, denied := h.workspace(id)
	if denied != nil {
		return DecisionProjectionResponse{Failure: denied}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return DecisionProjectionResponse{Failure: technicalFailureAt("WORKSPACE_LOAD_FAILED", "load", "workspace loading failed")}
	}
	document := DecisionProjectionDocument{
		Decisions: make([]DecisionProjection, 0, len(loaded.DecisionTables)),
	}
	for _, table := range loaded.DecisionTables {
		entry := DecisionProjection{
			Operator:   string(table.Operator),
			File:       table.File,
			HitPolicy:  string(table.HitPolicy),
			AnswerKind: string(table.AnswerKind),
		}
		for _, input := range table.Inputs {
			entry.Inputs = append(entry.Inputs, DecisionProjectionInput{
				Name: input.Name,
				Type: string(input.Input.Type),
			})
		}
		for i, row := range table.Rows {
			rendered := DecisionProjectionRow{Row: i + 1, Answer: row.Answer}
			for _, condition := range row.Conditions {
				rendered.Conditions = append(rendered.Conditions, condition.Written)
			}
			entry.Rows = append(entry.Rows, rendered)
		}
		for _, after := range table.After {
			entry.After = append(entry.After, string(after.Operator))
		}
		findings := workspace.AnalyzeDecisionTable(table)
		graphFindings := workspace.DecisionGraphFindings(workspace.BuildDecisionGraph(loaded))
		// The page is the same page the CLI prints: the table, its own findings,
		// and any finding about the graph the table belongs to.
		pageable := append([]workspace.DecisionFinding{}, findings...)
		pageable = append(pageable, graphFindings...)
		entry.Page = workspace.RenderDecisionReport(table, pageable).Markdown
		for _, finding := range findings {
			entry.Findings = append(entry.Findings, DecisionProjectionFinding{
				Kind:    string(finding.Kind),
				Message: finding.Message,
				Witness: renderProjectionWitness(finding.Witness),
				Rows:    finding.Rows,
			})
		}
		document.Decisions = append(document.Decisions, entry)
	}
	document.Graph = workspace.RenderDecisionDiagramMarkdown(workspace.BuildDecisionGraph(loaded))
	return DecisionProjectionResponse{OK: true, Value: &document}
}

// renderProjectionWitness writes a witness record for the Studio.
func renderProjectionWitness(witness []workspace.DecisionWitnessValue) string {
	if len(witness) == 0 {
		return ""
	}
	parts := make([]string, 0, len(witness))
	for _, value := range witness {
		parts = append(parts, value.Input+" = "+value.Value)
	}
	return parts[0] +
		func() string {
			if len(parts) == 1 {
				return ""
			}
			out := ""
			for _, part := range parts[1:] {
				out += ", " + part
			}
			return out
		}()
}
