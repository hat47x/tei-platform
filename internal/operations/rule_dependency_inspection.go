package operations

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// RuleDependencyInspection is a read-only consumer projection. Direct reads
// are declared demands, not observations of an execution. An uninspected
// transitive closure is explicitly unknown rather than an empty dependency set.
type RuleDependencyInspection struct {
	Inspection       SubjectInspection            `json:"inspection"`
	ModelRevision    string                       `json:"modelRevision"`
	Direct           workspace.RuleReadInspection `json:"direct"`
	DependencyScope  string                       `json:"dependencyScope"`
	TransitiveStatus string                       `json:"transitiveStatus"`
}

// ReadWorkspaceRuleDependencies constructs both the World and Source Index
// within one Load. No independently supplied index can be mixed in. The strict
// index builder refuses unsupported imports and filesystem fallback. This is
// not an atomic multi-file snapshot or a qualification of actual Provider reads.
func ReadWorkspaceRuleDependencies(root string, ruleID core.CanonicalID, options InspectOptions) (RuleDependencyInspection, error) {
	if ruleID == "" || string(ruleID) != strings.TrimSpace(string(ruleID)) {
		return RuleDependencyInspection{}, &InspectionError{
			Code: InspectionInvalidSubject, Message: "rule ID must be a nonempty exact identity",
		}
	}
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: string(ruleID)}
	loaded, err := workspace.Load(root)
	if err != nil {
		return RuleDependencyInspection{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	canonical, err := inspectCanonical(loaded.World, subject)
	if err != nil {
		return RuleDependencyInspection{}, err
	}
	if ds := validation.Validate(loaded.World); validation.HasErrors(ds) {
		return RuleDependencyInspection{}, fmt.Errorf("rule dependency inspection requires a valid World: %v", ds)
	}
	idx, err := workspace.BuildSourceIndexFromLoad(root, loaded)
	if err != nil {
		return RuleDependencyInspection{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	inspection, err := inspectionFromResolved(loaded, idx, subject, canonical)
	if err != nil {
		return RuleDependencyInspection{}, err
	}
	if err := CheckInspectionSnapshot(inspection.WorldFingerprint, inspection.SourceIndexFingerprint, options.ExpectedFingerprint); err != nil {
		return RuleDependencyInspection{}, err
	}
	direct, err := workspace.InspectRuleDirectReads(loaded.World, idx, ruleID)
	if err != nil {
		return RuleDependencyInspection{}, err
	}
	return RuleDependencyInspection{
		Inspection:       inspection,
		ModelRevision:    sourceindex.ModelRevision(idx),
		Direct:           direct,
		DependencyScope:  "declared-direct-only",
		TransitiveStatus: "unknown",
	}, nil
}
