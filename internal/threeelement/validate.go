package threeelement

import (
	"sort"
)

// The closed set of okScope values. okScope says WHAT an `ok` boolean claims; a
// consumer must branch on the value instead of reading `ok` alone. The values
// were four prose string literals written in five places (here and in cmd/tei)
// before they became package constants (#6113's vocabulary discipline).
const (
	// OKScopeStructuralDiagnosticsOnly: ok is the absence of structural
	// diagnostic errors. It is not approval of contradictory or incomplete CRUD.
	OKScopeStructuralDiagnosticsOnly = "structural-diagnostics-only"
	// OKScopeProjectionProducedOnly: ok says a read-only projection was built. It
	// does not attest CRUD consistency or Owner meaning acceptance.
	OKScopeProjectionProducedOnly = "projection-produced-only"
	// OKScopeModelSnapshotCellInspectedOnly: ok says one cell was inspected in the
	// named model snapshot. The cell's origin is not a claim about the wider graph.
	OKScopeModelSnapshotCellInspectedOnly = "model-snapshot-cell-inspected-only"
	// OKScopeComparisonProducedOnly: ok says a diff was computed. It does not say
	// the compared inputs are structurally sound; result.inputProblems names a side
	// that is not.
	OKScopeComparisonProducedOnly = "comparison-produced-only"
	// OKScopeMergeProposedOnly: ok says a merge proposal was built. It does not say
	// the two sides agree: result.status is `conflicted` when they do not, and a
	// conflicted identity is left out rather than resolved.
	OKScopeMergeProposedOnly = "merge-proposed-only"
	// OKScopeReviewResolvedOnly: ok says a proposal with the unanimously reviewed
	// identities applied was built. It does not say every conflict was settled:
	// result.unresolved names the identities that stayed open, and the result is
	// a proposal, not an acceptance.
	OKScopeReviewResolvedOnly = "review-resolved-only"
)

// The closed set of crudConflictStatus values. The status answers "does a declared
// CRUD and a derived operation set disagree about this pair?"; a consumer must branch
// on the value, not guess it from an empty ContradictoryCRUDs list. The values were
// prose string literals written here and asserted as literals across a dozen tests.
const (
	// CRUDConflictNone: no pair disagrees, so the CRUD table is a single reading.
	CRUDConflictNone = "no-conflicts-detected"
	// CRUDConflictRequiresReview: at least one pair disagrees and a person must review
	// it. It is deliberately NOT a structural hard error, so ok may stay true.
	CRUDConflictRequiresReview = "conflicts-require-review"
)

var (
	crudConflictStatusList = []string{CRUDConflictNone, CRUDConflictRequiresReview}
	crudConflictStatuses   = sliceToSet(crudConflictStatusList)
)

// CRUDConflictStatuses returns the closed set of crudConflictStatus values.
func CRUDConflictStatuses() []string {
	out := make([]string, len(crudConflictStatusList))
	copy(out, crudConflictStatusList)
	return out
}

var (
	okScopeList = []string{OKScopeStructuralDiagnosticsOnly, OKScopeProjectionProducedOnly, OKScopeModelSnapshotCellInspectedOnly, OKScopeComparisonProducedOnly, OKScopeMergeProposedOnly, OKScopeReviewResolvedOnly}
	okScopes    = sliceToSet(okScopeList)
)

// OKScopes returns the closed set of okScope values, so a consumer can branch on
// the vocabulary instead of the prose comment.
func OKScopes() []string {
	out := make([]string, len(okScopeList))
	copy(out, okScopeList)
	return out
}

// ValidationReport collects derived diagnostics for a model.
type ValidationReport struct {
	SchemaVersion    string `json:"schemaVersion"`
	ModelID          string `json:"modelId"`
	ModelFingerprint string `json:"modelFingerprint"`
	OK               bool   `json:"ok"`
	// OK only concerns the existing structural Diagnostic error count.
	// It cannot be read as approval of contradictory or incomplete CRUD.
	OKScope                string           `json:"okScope"`
	CRUDConflictStatus     string           `json:"crudConflictStatus"`
	ErrorCount             int              `json:"errorCount"`
	WarningCount           int              `json:"warningCount"`
	InfoCount              int              `json:"infoCount"`
	Diagnostics            []Diagnostic     `json:"diagnostics"`
	UnusedData             []string         `json:"unusedData"`
	UnreferencedFunctions  []string         `json:"unreferencedFunctions"`
	MissingBusinessMapping []string         `json:"missingBusinessMapping"`
	ContradictoryCRUDs     []CRUDDefinition `json:"contradictoryCrudDefinitions,omitempty"`
	// OpposingCRUDPairs lists Function/Data pairs where declared CRUD and
	// Function.Operations disagree. It is reported separately so a Consumer
	// never has to pick a winning side.
	OpposingCRUDPairs   [][2]string         `json:"opposingCrudPairs,omitempty"`
	UnknownDependencies [][2]string         `json:"unknownDependencies,omitempty"`
	SameNameConflicts   map[string][]string `json:"sameNameConflicts,omitempty"`
	// NotCovered names, in machine-readable form, the things this report does
	// not judge. It exists because `ok` and `okScope` say what was checked, and
	// absence of a finding was being read as a finding: a model file cannot
	// judge value presence, Source position, runtime use, or disclosure, and
	// saying so only in prose left a Consumer free to infer the opposite
	// (#6113). The values are a closed set, so a caller can branch on them
	// without parsing a sentence.
	NotCovered []string `json:"notCovered"`
	// NotCoveredReasons says, for each value in NotCovered, WHY it is not
	// covered. The four values are not one kind of limit: two name concepts the
	// model document cannot express at all, one names a check that is not
	// performed, and one names a check that is only partly performed. Flattening
	// them into one list let a reader take all four as equally weak claims
	// (#6228). It is a separate field so `notCovered` keeps its meaning and
	// existing callers keep working.
	NotCoveredReasons []NotCoveredReason `json:"notCoveredReasons"`
	AuthorityLimits   []string           `json:"authorityLimits,omitempty"`
}

// NotCoveredReason pairs one notCovered value with the kind of limit it is.
type NotCoveredReason struct {
	Value  string `json:"value"`
	Reason string `json:"reason"`
}

// The closed set of reasons a thing is not covered.
const (
	// NotCoveredReasonNotRepresentable: the model document has no field for the
	// concept, so no model can state it and no check could read it.
	NotCoveredReasonNotRepresentable = "not-representable"
	// NotCoveredReasonNotJudged: the document can state the concept, and this
	// report does not evaluate it.
	NotCoveredReasonNotJudged = "not-judged"
	// NotCoveredReasonPartiallyJudged: the report evaluates one part of the
	// concept and not the other, so the value must not be read as an answer to
	// the whole.
	NotCoveredReasonPartiallyJudged = "partially-judged"
)

// The closed set of things a three-element model validation does not judge.
//
// Each value answers "what would a reader wrongly conclude from an empty list
// here?" rather than describing the implementation. They are statements about
// the model document, not about any application built from it.
const (
	// NotCoveredValuePresence: the model declares fields, not whether a record
	// holds a value. Null, absent, empty, and not-fetched are not
	// distinguishable here; presence belongs to typed instances and reads
	// (method contract section 33.2, and validationeval's own presence states).
	NotCoveredValuePresence = "value-presence"
	// NotCoveredSourcePosition: the model carries no path, span, or revision.
	// A projection can name an element, not the bytes it came from.
	NotCoveredSourcePosition = "source-position"
	// NotCoveredRuntimeUse: an empty `unusedData` says no declared reference in
	// the document reaches the element; it does not say the application does
	// not use it (method contract section 29.1).
	NotCoveredRuntimeUse = "runtime-use"
	// NotCoveredDisclosure: no AuthorityLimits or disclosure scope is evaluated
	// here, so a finding can be complete and still not be publishable.
	NotCoveredDisclosure = "disclosure-scope"
)

// notCoveredAlways is the set every report states, in report order.
var notCoveredAlways = []string{
	NotCoveredValuePresence,
	NotCoveredSourcePosition,
	NotCoveredRuntimeUse,
	NotCoveredDisclosure,
}

// notCoveredReasonsAlways gives each value above its reason, in the same order.
// The reasons were measured, not assumed: a probe model was written for each
// concept and validated with the real CLI, and the model struct was checked for
// a field that could carry it (#6228).
var notCoveredReasonsAlways = []NotCoveredReason{
	// No field holds a value or its presence: nullable on an attribute is a
	// schema flag, not a statement that a record has a value.
	{Value: NotCoveredValuePresence, Reason: NotCoveredReasonNotRepresentable},
	// No field holds a path, span, or revision; a model names elements only.
	{Value: NotCoveredSourcePosition, Reason: NotCoveredReasonNotRepresentable},
	// unusedData reports declared references in the document, so one part is
	// judged; whether the application uses the element at runtime is not.
	{Value: NotCoveredRuntimeUse, Reason: NotCoveredReasonPartiallyJudged},
	// AuthorityLimits can be declared, and this report does not evaluate them.
	{Value: NotCoveredDisclosure, Reason: NotCoveredReasonNotJudged},
}

// ValidateModel builds a full validation report.
func ValidateModel(model ThreeElementModel) ValidationReport {
	diags := model.Validate()
	report := ValidationReport{
		SchemaVersion:    model.SchemaVersion,
		ModelID:          model.ModelID,
		ModelFingerprint: model.ModelFingerprint,
		Diagnostics:      diags,
		AuthorityLimits:  model.AuthorityLimits,
		OKScope:          OKScopeStructuralDiagnosticsOnly,
	}
	// Counts are derived from the published severity set, so a severity added to
	// the vocabulary without a count cannot pass unnoticed.
	for _, d := range diags {
		switch d.Severity {
		case SeverityError:
			report.ErrorCount++
		case SeverityWarning:
			report.WarningCount++
		case SeverityInfo:
			report.InfoCount++
		}
	}
	report.OK = report.ErrorCount == 0
	// These four are reported even when empty: a nil slice marshals to `null`, which
	// a caller cannot tell apart from "this check did not run" (#7007). The same rule
	// is stated in crud_gaps.go for Gaps.
	if report.Diagnostics == nil {
		report.Diagnostics = []Diagnostic{}
	}
	report.UnusedData = model.UnusedData()
	if report.UnusedData == nil {
		report.UnusedData = []string{}
	}
	report.UnreferencedFunctions = model.UnreferencedFunctions()
	if report.UnreferencedFunctions == nil {
		report.UnreferencedFunctions = []string{}
	}
	report.MissingBusinessMapping = model.MissingBusinessFunctionMapping()
	if report.MissingBusinessMapping == nil {
		report.MissingBusinessMapping = []string{}
	}
	report.ContradictoryCRUDs = model.ContradictoryCRUDs()
	report.OpposingCRUDPairs = model.OpposingCRUDPairs()
	report.CRUDConflictStatus = CRUDConflictNone
	if len(report.ContradictoryCRUDs) > 0 || len(report.OpposingCRUDPairs) > 0 {
		// A conflict requires separate review; it is not automatically a
		// structural hard error or permission to use a last-writer projection.
		report.CRUDConflictStatus = CRUDConflictRequiresReview
	}
	report.UnknownDependencies = model.UnknownDependencies()
	report.SameNameConflicts = model.SameNameConflicts()
	// Every report states the same not-covered set: the limits belong to the
	// model document kind, not to a particular model, so a caller can read
	// them without first knowing what the model happens to declare.
	report.NotCovered = append([]string(nil), notCoveredAlways...)
	report.NotCoveredReasons = append([]NotCoveredReason(nil), notCoveredReasonsAlways...)
	return report
}

// SortedDiagnostics returns diagnostics sorted by severity then code.
func SortedDiagnostics(diags []Diagnostic) []Diagnostic {
	out := append([]Diagnostic(nil), diags...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return severityRank(out[i].Severity) < severityRank(out[j].Severity)
		}
		if out[i].Code != out[j].Code {
			return out[i].Code < out[j].Code
		}
		return out[i].Message < out[j].Message
	})
	return out
}
