package operations

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/subject"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// This file adds the decision table analysis to `tei validate`.
//
// A decision table is a statement a business reader can check: for a record,
// which row answers. Two things make such a table wrong in a way no reader
// sees at the table itself:
//
//	another row answers the same record too   (overlap, under unique)
//	no row answers some record the rows bound  (gap)
//
// Both are reported at the cells the author wrote, in the words of the table
// rather than in the words of the analysis. A finding is not a reason to refuse
// the Workspace: the table can be read, and what is wrong is the business
// statement in it, which the author and the owner decide. That is why these are
// warnings and not errors.
//
// A table the analysis cannot decide is reported as such, never as "no
// finding": silence about a table is not agreement with it.

// CheckDecisionTables reports what can be proved about every decision table of
// one Load.
func CheckDecisionTables(loaded workspace.Result) []workspace.ProjectedDiagnostic {
	if len(loaded.DecisionTables) == 0 {
		return nil
	}
	var out []workspace.ProjectedDiagnostic
	tables := map[core.CanonicalID]workspace.DecisionTable{}
	for _, table := range loaded.DecisionTables {
		tables[table.Operator] = table
		for _, finding := range workspace.AnalyzeDecisionTable(table) {
			out = append(out, decisionFindingDiagnostic(table, finding))
		}
	}
	// The findings about the decisions as a whole: tables that wait for each
	// other. They are reported on the first decision they name, because the
	// finding is about the set and the diagnostics have one Subject each.
	graph := workspace.BuildDecisionGraph(loaded)
	for _, finding := range workspace.DecisionGraphFindings(graph) {
		table, ok := decisionNamedBy(tables, finding.Decisions)
		if !ok {
			continue
		}
		out = append(out, decisionFindingDiagnostic(table, finding))
	}
	return out
}

// decisionNamedBy finds the first decision the finding is about that the Load
// holds.
func decisionNamedBy(tables map[core.CanonicalID]workspace.DecisionTable, named []core.CanonicalID) (workspace.DecisionTable, bool) {
	for _, candidate := range named {
		if table, ok := tables[candidate]; ok {
			return table, true
		}
	}
	return workspace.DecisionTable{}, false
}

// decisionFindingDiagnostic turns one finding into the diagnostic `tei
// validate` prints. The Subject is the operator the table is of: it is the
// declaration the decision belongs to, and the place a reader starts from.
func decisionFindingDiagnostic(table workspace.DecisionTable, finding workspace.DecisionFinding) workspace.ProjectedDiagnostic {
	code, severity := decisionFindingCode(finding.Kind)
	opSubject := subject.Subject{Kind: "semantic-operator", ID: string(table.Operator)}
	diagnostic := workspace.ProjectedDiagnostic{
		Diagnostic: validation.Diagnostic{
			Code:     code,
			Severity: severity,
			Message:  decisionFindingMessage(table, finding),
			Subject:  &opSubject,
		},
	}
	// A finding about several tables points into the file each word is in, so
	// a reader is sent to the order the author wrote and not to one table.
	if len(finding.Sources) > 0 {
		for _, source := range finding.Sources {
			diagnostic.Sources = append(diagnostic.Sources, sourceindex.Reference{
				Subject:      opSubject,
				ArtifactPath: source.Path,
				Range:        source.Range,
				Role:         sourceindex.RoleAuthoring,
			})
		}
		return diagnostic
	}
	ranges := finding.Ranges
	if len(ranges) == 0 {
		ranges = []sourceindex.Range{table.OperatorRange}
	}
	for _, at := range ranges {
		diagnostic.Sources = append(diagnostic.Sources, sourceindex.Reference{
			Subject:      opSubject,
			ArtifactPath: table.File,
			Range:        at,
			Role:         sourceindex.RoleAuthoring,
		})
	}
	return diagnostic
}

// decisionFindingCode names a finding the way the validate contract prints it.
func decisionFindingCode(kind workspace.DecisionFindingKind) (string, validation.Severity) {
	switch kind {
	case workspace.DecisionFindingDuplicate:
		return workspace.DecisionDuplicateCode, validation.Warning
	case workspace.DecisionFindingOverlap:
		return workspace.DecisionOverlapCode, validation.Warning
	case workspace.DecisionFindingGap:
		return workspace.DecisionGapCode, validation.Warning
	case workspace.DecisionFindingCycle:
		return workspace.DecisionCycleCode, validation.Warning
	}
	return workspace.DecisionUnprovedCode, validation.Warning
}

// decisionFindingMessage writes the finding's own message and, when it has one,
// the record it is about. The operator is the diagnostic's Subject.
func decisionFindingMessage(table workspace.DecisionTable, finding workspace.DecisionFinding) string {
	var builder strings.Builder
	builder.WriteString(finding.Message)
	if len(finding.Witness) != 0 {
		builder.WriteString("; the record is ")
		builder.WriteString(renderDecisionWitness(finding.Witness))
	}
	return builder.String()
}

// renderDecisionWitness writes the witness record as `input = value` pairs. A
// range is written [0, 50), not 0 ..< 50 as in a table cell.
func renderDecisionWitness(witness []workspace.DecisionWitnessValue) string {
	parts := make([]string, 0, len(witness))
	for _, value := range witness {
		parts = append(parts, fmt.Sprintf("%s = %s", value.Input, value.Value))
	}
	return strings.Join(parts, ", ")
}
