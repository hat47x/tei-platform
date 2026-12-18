package main

import (
	"maps"
	"slices"

	"tei/internal/graphview"
	"tei/internal/knowledgecontext"
	"tei/internal/modelref"
	"tei/internal/modelref/diagrambridge"
	"tei/internal/operations"
	"tei/internal/reportmedia"
)

// Closed value sets advertised by `tei commands` (#3242). They point at the
// packages that validate the values, so the catalogue cannot drift from the
// implementation. Open-ended arguments (path, ID, fingerprint, scope) have no
// set and are not listed.
var (
	// inspect resolves the canonical kinds inspectCanonical knows.
	inspectSubjectKinds = operations.InspectionSubjectKinds
	// trace projects the narrower set derivedbridge can place in the graph.
	traceSubjectKinds = operations.TraceSubjectKinds
	traceDirections   = modelref.TraceDirections
	traceModes        = modelref.TraceModes
	// view renders text, json, the two HTML documents, and the two media the
	// neutral report document is rendered into (XLSX, PDF). The renderers live
	// in internal/reportmedia; this list is the one the command gates on and
	// `tei commands` advertises, so the two cannot disagree.
	viewFormats = []string{"text", "json", "html", "print", reportmedia.FormatXLSX, reportmedia.FormatPDF}
	// viewTemplatePlaces are the conventions a declared XLSX template's fixed
	// area can pair a label with its value by: the fill puts the value beside
	// the label (right) or under it (below).
	viewTemplatePlaces = []string{string(reportmedia.PlaceRight), string(reportmedia.PlaceBelow)}
	// discloses are the Knowledge sections a disclosure call may select.
	discloses = knowledgecontext.SelectableDisclosureSections
	// candidateKinds are the two Data Design candidate families.
	candidateKinds = []string{
		knowledgecontext.DataDesignCandidateKindBusinessIdentity,
		knowledgecontext.DataDesignCandidateKindFunctionalDependency,
	}
)

// argumentValueSets returns the closed value sets for one catalogue entry, and
// the Go flag type behind each so a caller knows a comma list is allowed.
func argumentValueSets(name string) (map[string][]string, map[string]string) {
	switch name {
	case "plugin-lock":
		return map[string][]string{"pin-generator": slices.Sorted(maps.Keys(generatorPinTargets))},
			map[string]string{"pin-generator": "string"}
	case "inspect":
		return map[string][]string{"subject-kind": inspectSubjectKinds},
			map[string]string{"subject-kind": "string"}
	case "inspect-rule-dependencies":
		return map[string][]string{"subject-kind": {ruleDependencySubjectKind}},
			map[string]string{"subject-kind": "string"}
	case "model search":
		// The same closed set inspect resolves: a search restricted to a kind
		// this surface cannot read would answer nothing and look like "this
		// kind declares no such text".
		return map[string][]string{"kind": inspectSubjectKinds},
			map[string]string{"kind": "string"}
	case "trace":
		return map[string][]string{
				"subject-kind": traceSubjectKinds,
				"direction":    traceDirections,
				"mode":         traceModes,
			},
			map[string]string{
				"subject-kind": "string", "direction": "string", "mode": "string",
			}
	case "view":
		return map[string][]string{"format": viewFormats, "report-template-place": viewTemplatePlaces},
			map[string]string{"format": "string", "report-template-place": "string"}
	case "operations-timeline":
		// The vocabulary must be stated by whoever looks an identifier up: the
		// same text can name a run key in one record and a capability in
		// another, and matching across them would assert an identity no record
		// establishes.
		return map[string][]string{"find-kind": correlationKindNames()},
			map[string]string{"find-kind": "string"}
	case "knowledge-context":
		return map[string][]string{"disclose": discloses},
			map[string]string{"disclose": "comma-separated string"}
	case "knowledge-data-design-candidate-review":
		return map[string][]string{"data-design-candidate-kind": candidateKinds},
			map[string]string{"data-design-candidate-kind": "string"}
	case "plugin-plan":
		// The closed, read-only preview action set. Selection changes are made
		// in the existing environment Source; this command never applies them.
		return map[string][]string{"action": operations.PlanActions()},
			map[string]string{"action": "string"}
	case "adoption-plan":
		// Tables and relations advance on different evidence, so the caller says
		// which half it is asking about instead of reading one merged answer.
		aspects := make([]string, 0, len(adoptionAspects()))
		for _, aspect := range adoptionAspects() {
			aspects = append(aspects, string(aspect))
		}
		return map[string][]string{"aspect": aspects},
			map[string]string{"aspect": "string"}
	case "graph":
		// The catalog has one value set per flag. The graph source determines
		// which of the two vocabularies applies to both endpoints.
		kinds := slices.Concat(graphSubjectKinds, diagrambridge.DiagramSubjectKinds)
		return map[string][]string{
				"subject-kind":    kinds,
				"to-subject-kind": kinds,
				// The figure, operation and direction sets are the ones the
				// command validates against (graphview's closed figure set,
				// the GraphOperation list, and the walk directions). Advertising
				// them lets a caller read the accepted spellings before running
				// anything (#6961 acceptance 6).
				"figure":    graphview.FigureNames(),
				"graph-op":  graphOperationNames(),
				"direction": modelref.WalkDirections,
			},
			map[string]string{
				"subject-kind": "string", "to-subject-kind": "string",
				"figure": "string", "graph-op": "string", "direction": "string",
			}
	}
	return nil, nil
}

// valueSets, valueTypes and valueDefaults are the catalogue's accessors. They
// keep commandCatalog() readable and let a caller read one dimension.
func valueSets(name string) map[string][]string {
	sets, _ := argumentValueSets(name)
	return sets
}

func valueTypes(name string) map[string]string {
	_, types := argumentValueSets(name)
	return types
}

func valueDefaults(name string) map[string]string {
	return argumentDefaults(name)
}

// argumentDefaults returns the default of each named flag, when it has one.
// An absent entry means "no default: the value is required or has to be given".
func argumentDefaults(name string) map[string]string {
	switch name {
	case "trace":
		// The same values the flag defaults use, so an advertised default cannot
		// drift from the value an omitted flag applies (#3605).
		return map[string]string{
			"direction": modelref.TraceDefaultDirection,
			"mode":      modelref.TraceDefaultMode,
		}
	case "view":
		return map[string]string{"format": "text", "report-template-place": "right"}
	}
	return nil
}
