package workspace

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// RuleReadInspection joins a rule's direct semantic read demand to the
// Source Index reference of the rule declaration. The reference is the
// declaration's range, not the exact span of any particular operator input.
type RuleReadInspection struct {
	Reads       semantic.RuleDirectReads `json:"reads"`
	Declaration sourceindex.Reference    `json:"declaration"`
}

// InspectRuleDirectReads is a read-only projection of an already selected
// World and its corresponding Source Index. A caller should obtain both from
// one Workspace.Load and BuildSourceIndex/BuildSourceIndexFromLoad, and must
// establish any stronger Source, Grant or Snapshot qualification separately.
//
// A missing/duplicate rule or declaration is an error, not proof that the
// rule reads no data. Query/Native SQL/Provider dependencies are not part of
// this direct-declaration view; their unknown closure must not be reported as
// an empty dependency set.
func InspectRuleDirectReads(world ir.World, index sourceindex.Index, ruleID core.CanonicalID) (RuleReadInspection, error) {
	if ruleID == "" {
		return RuleReadInspection{}, fmt.Errorf("no rule ID was provided for read inspection")
	}

	var selected *semantic.Validation
	var operators []semantic.Operator
	for i := range world.Semantics {
		ns := &world.Semantics[i]
		operators = append(operators, ns.Operators...)
		for j := range ns.Validations {
			if ns.Validations[j].ID != ruleID {
				continue
			}
			if selected != nil {
				return RuleReadInspection{}, fmt.Errorf("rule %s has multiple semantic declarations", ruleID)
			}
			selected = &ns.Validations[j]
		}
	}
	if selected == nil {
		return RuleReadInspection{}, fmt.Errorf("rule %s is not declared in the selected World", ruleID)
	}
	reads, err := semantic.ProjectRuleDirectReads(*selected, operators)
	if err != nil {
		return RuleReadInspection{}, err
	}

	refs := index.ReferencesFor(sourceindex.Subject{Kind: "semantic-validation", ID: string(ruleID)})
	var definition *sourceindex.Reference
	for i := range refs {
		if refs[i].Role != sourceindex.RoleDefinition {
			continue
		}
		if definition != nil {
			return RuleReadInspection{}, fmt.Errorf("rule %s has more than one Source Index definition", ruleID)
		}
		definition = &refs[i]
	}
	if definition == nil {
		return RuleReadInspection{}, fmt.Errorf("rule %s has no Source Index definition in this Workspace", ruleID)
	}
	foundArtifact := false
	for _, artifact := range index.Artifacts {
		if artifact.Path == definition.ArtifactPath {
			if foundArtifact {
				return RuleReadInspection{}, fmt.Errorf("rule %s Source Index has duplicate artifacts at %s", ruleID, definition.ArtifactPath)
			}
			foundArtifact = true
		}
	}
	if !foundArtifact {
		return RuleReadInspection{}, fmt.Errorf("rule %s Source Index definition points to unindexed artifact %s", ruleID, definition.ArtifactPath)
	}
	return RuleReadInspection{Reads: reads, Declaration: *definition}, nil
}
