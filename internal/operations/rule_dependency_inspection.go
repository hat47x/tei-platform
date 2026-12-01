package operations

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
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

// ValidateRuleDependencyProjection checks the internal consistency of a
// declared-direct response before a transport presents it. It does not
// establish the Provider's identity, the truth or completeness of its
// declarations, actual reads, or authority.
func ValidateRuleDependencyProjection(ruleID core.CanonicalID, value RuleDependencyInspection) error {
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: string(ruleID)}
	if ruleID == "" || string(ruleID) != strings.TrimSpace(string(ruleID)) {
		return fmt.Errorf("invalid requested rule identity")
	}
	if err := ValidateInspectionProjection(subject, value.Inspection); err != nil {
		return err
	}
	if value.Direct.Reads.Rule != ruleID ||
		value.DependencyScope != "declared-direct-only" ||
		value.TransitiveStatus != "unknown" ||
		value.ModelRevision == "" ||
		value.Inspection.SourceStatus != "indexed" ||
		value.Inspection.Sources.Subject != subject ||
		value.Inspection.SnapshotFingerprint != InspectionSnapshotFingerprint(
			value.Inspection.WorldFingerprint, value.Inspection.SourceIndexFingerprint,
		) {
		return fmt.Errorf("rule dependency service returned an inconsistent projection")
	}
	// The canonical declaration and its direct projection must agree on
	// fields that do not require the separate Operator contract. This cannot
	// establish the correctness of the Provider's World or input signature.
	var rule semantic.Validation
	if err := json.Unmarshal(value.Inspection.Canonical, &rule); err != nil {
		return fmt.Errorf("rule dependency service returned an invalid canonical rule")
	}
	reads := value.Direct.Reads
	if rule.ID != reads.Rule || !rule.Kind.Valid() || rule.Kind != reads.Kind ||
		rule.Attribute == "" || rule.Attribute != reads.Attribute ||
		rule.Compared != reads.Compared || rule.GroupBy != reads.GroupBy ||
		rule.Relation != reads.Relation || rule.Operator != reads.Operator ||
		rule.IfPresent != reads.IfPresent || rule.OpenEnded != reads.OpenEnded {
		return fmt.Errorf("rule dependency service returned reads inconsistent with the canonical rule")
	}
	if rule.Kind != semantic.ValidationOperator {
		want, err := semantic.ProjectRuleDirectReads(rule, nil)
		if err != nil || !reflect.DeepEqual(want, reads) {
			return fmt.Errorf("rule dependency service returned inconsistent non-operator reads")
		}
	} else if err := validateOperatorReadBindings(rule, reads); err != nil {
		return err
	}
	definition := value.Direct.Declaration
	if definition.Subject != subject || definition.Role != sourceindex.RoleDefinition ||
		definition.ArtifactPath == "" || definition.Range.Start.Line < 1 {
		return fmt.Errorf("rule dependency service returned an inconsistent declaration")
	}
	definitions := 0
	for _, ref := range value.Inspection.Sources.References {
		if ref.Role == sourceindex.RoleDefinition {
			if !reflect.DeepEqual(ref, definition) {
				return fmt.Errorf("rule dependency declaration differs from inspected Source")
			}
			definitions++
		}
	}
	artifacts := 0
	for _, artifact := range value.Inspection.Sources.Artifacts {
		if artifact.Path == definition.ArtifactPath {
			artifacts++
		}
	}
	if definitions != 1 || artifacts != 1 {
		return fmt.Errorf("rule dependency declaration must have one inspected definition and artifact")
	}
	return nil
}

// validateOperatorReadBindings checks what the canonical Rule itself can
// establish. Signature order (after the subject), declared types, row scope,
// and the subject's absent policy still require the actual Operator contract.
func validateOperatorReadBindings(rule semantic.Validation, reads semantic.RuleDirectReads) error {
	if rule.Operator == "" || len(reads.Inputs) != len(rule.Inputs)+1 {
		return fmt.Errorf("rule dependency service returned inconsistent operator input count")
	}
	assignments := make(map[string]semantic.ValidationInputAssignment, len(rule.Inputs))
	for _, assignment := range rule.Inputs {
		if assignment.Name == "" {
			return fmt.Errorf("canonical rule contains an unnamed input assignment")
		}
		if _, exists := assignments[assignment.Name]; exists {
			return fmt.Errorf("canonical rule contains duplicate input assignments")
		}
		assignments[assignment.Name] = assignment
	}
	seen := make(map[string]bool, len(reads.Inputs))
	for i, input := range reads.Inputs {
		if input.Name == "" || seen[input.Name] || !input.Type.Valid() ||
			(input.IsLiteral && input.Attribute != "") ||
			(!input.IsLiteral && (input.Attribute == "" || input.Literal != "")) {
			return fmt.Errorf("rule dependency service returned a malformed operator input")
		}
		seen[input.Name] = true
		if i == 0 {
			if input.IsLiteral || input.Attribute != rule.Attribute {
				return fmt.Errorf("rule dependency service returned an inconsistent subject input")
			}
			if _, exists := assignments[input.Name]; exists {
				return fmt.Errorf("rule dependency service returned a duplicate subject assignment")
			}
			continue
		}
		assignment, exists := assignments[input.Name]
		if !exists || input.AbsentAs != assignment.AbsentAs {
			return fmt.Errorf("rule dependency service returned an inconsistent named assignment")
		}
		// Use the same qualified-ID distinction as ProjectRuleDirectReads.
		var attribute core.CanonicalID
		if strings.Contains(assignment.Value, ".") {
			attribute, _ = core.ParseCanonicalID(assignment.Value)
		}
		if attribute != "" {
			if input.IsLiteral || input.Attribute != attribute {
				return fmt.Errorf("rule dependency service changed an attribute assignment")
			}
		} else if !input.IsLiteral || input.Literal != assignment.Value {
			return fmt.Errorf("rule dependency service changed a literal assignment")
		}
		delete(assignments, input.Name)
	}
	if len(assignments) != 0 {
		return fmt.Errorf("rule dependency service omitted named assignments")
	}
	return nil
}
