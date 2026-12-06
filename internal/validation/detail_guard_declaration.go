package validation

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateDetailGuardDeclaration reports a capability that saves a header and its
// detail set but declares no detail-set guard.
//
// It is a warning, not an error: a capability may be intentionally unguarded, and
// this check does not decide that for its author. What it refuses is silence. A
// multi-level save without a declared guard behaves as last-write-wins for the
// detail set — measured in case 5's limit — so a reader who sees no guard must see
// that fact named, not infer it.
//
// The guard is not made mandatory here. Making it mandatory would refuse a
// declaration that is merely weaker than another, which is the Owner's decision,
// not a derivation's.
func ValidateDetailGuardDeclaration(w ir.World) []Diagnostic {
	// A Data's many relations, by header.
	detailOf := map[core.CanonicalID][]semantic.Relation{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				if relation.Cardinality != semantic.CardinalityMany {
					continue
				}
				detailOf[data.ID] = append(detailOf[data.ID], relation)
			}
		}
	}

	var out []Diagnostic
	for _, namespace := range w.Semantics {
		capabilities := append([]semantic.Capability(nil), namespace.Capabilities...)
		sort.Slice(capabilities, func(i, j int) bool { return capabilities[i].ID < capabilities[j].ID })
		for _, capability := range capabilities {
			if capability.Effect == nil || capability.Effect.Kind != semantic.DataEffectUpdate {
				continue
			}
			details := detailOf[capability.Effect.Data]
			if len(details) == 0 {
				continue
			}
			// Only a capability that accepts one of the header's detail Data is a
			// multi-level save. A plain update of a header that happens to have a
			// detail relation is not.
			var accepted []semantic.Relation
			for _, relation := range details {
				for _, input := range capability.Inputs {
					if input.Type == relation.Target {
						accepted = append(accepted, relation)
						break
					}
				}
			}
			if len(accepted) == 0 {
				continue
			}
			if capability.DetailGuard != "" {
				continue
			}
			sort.Slice(accepted, func(i, j int) bool { return accepted[i].ID < accepted[j].ID })
			capabilitySubject := subject.Subject{Kind: "semantic-capability", ID: string(capability.ID)}
			out = append(out, Diagnostic{
				Code:     "DETAIL_GUARD_UNDECLARED",
				Severity: Warning,
				Subject:  &capabilitySubject,
				Message: fmt.Sprintf(
					"capability %s saves %s and its detail set %s but declares no detailGuard; without one a concurrent change to the detail set is not detected and the save behaves as last-write-wins for those rows. Declare `detailGuard digest` to require the caller to state the digest, or accept the weaker guarantee explicitly",
					capability.ID,
					capability.Effect.Data,
					accepted[0].ID,
				),
			})
		}
	}
	return out
}
