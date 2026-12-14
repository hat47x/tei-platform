package validation

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/subject"
)

// ValidateRelationOnDeleteCorrespondence reports a semantic relation whose
// on-delete policy is not the policy the physical layer actually carries.
//
// The two layers stay separate on purpose. `semantic.Relation.OnDelete` states
// what the model says about deleting the referenced row; a `foreign-key`
// declaration in a Persistence Mapping states what the database creates, and
// `ForeignKeyMapping.OnDelete` carries that policy into the DDL's on delete
// clause. Nothing derives one from the other: the relation's policy is
// considered carried only when a foreign-key declaration on the mapping that
// stores the relation's source states the same policy for the same reference.
//
// Reported as a warning when the relation states a policy that is not carried:
//   - no foreign-key declaration carries the reference at all (the DDL creates
//     no on delete clause);
//   - a foreign key carries the reference but states no policy;
//   - a foreign key carries the reference with a DIFFERENT policy;
//   - the policy is `preserve`, which an enforcing foreign key cannot carry:
//     the key's existence check refuses the parent deletion instead of
//     preserving the referencing rows.
//
// This is a warning, not an error. The relation's declaration is not wrong —
// the intent is recorded — and the contract puts enforcement in the Provider.
// What is wrong is letting a reader believe the policy is enforced when nothing
// carries it to the database. A relation whose Data has no persistence mapping
// is not reported: there is no table, so there is nothing the policy fails to
// reach.
func ValidateRelationOnDeleteCorrespondence(w ir.World) []Diagnostic {
	// Every mapping of a Data is checked, not the first one found. Each table
	// that stores the relation's source Data could carry the foreign key, so each
	// one that does not is a table where the policy is not enforced. Reading only
	// the first mapping is the same asymmetry the candidate-key check had.
	mapped := map[core.CanonicalID][]persistence.Mapping{}
	for _, mapping := range w.Persistence {
		mapped[mapping.SemanticData] = append(mapped[mapping.SemanticData], mapping)
	}
	if len(mapped) == 0 {
		return nil
	}

	// The target Data's tables are read to say which side is missing. A policy
	// that cannot be carried because the target has no table is a different fix
	// from one that could be carried and was not, so the message names it.
	hasTable := map[core.CanonicalID]bool{}
	for data := range mapped {
		hasTable[data] = true
	}

	// A foreign key names the mapping it points at, so resolving whether it
	// carries THIS relation needs the mapping's semantic Data.
	semanticByMapping := map[core.CanonicalID]core.CanonicalID{}
	for _, m := range w.Persistence {
		semanticByMapping[m.ID] = m.SemanticData
	}

	var out []Diagnostic
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			mappings, hasSourceTable := mapped[data.ID]
			if !hasSourceTable {
				continue
			}
			for _, relation := range data.Relations {
				if relation.OnDelete == "" {
					continue
				}
				relationSubject := subject.Subject{Kind: "semantic-relation", ID: string(relation.ID)}
				for _, mapping := range mappings {
					// preserve is refused by the realization: an enforcing foreign
					// key checks that the referenced row exists, so deleting the
					// referenced row is refused rather than the referencing rows
					// being preserved. Naming that here, not silently rendering a
					// clause-less key that enforces the opposite.
					if relation.OnDelete == "preserve" {
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but no physical layer can carry it to table %s: an enforcing foreign key refuses the parent deletion instead of preserving the referencing rows",
								relation.ID, relation.OnDelete, mapping.Table),
							Subject: &relationSubject,
						})
						continue
					}

					// A target Data alone does not identify a Relation. Match the
					// complete declared attribute pairs, not another role to the
					// same target or a subset of a composite foreign key.
					var carrying []persistence.ForeignKeyMapping
					for _, fk := range mapping.ForeignKeys {
						if semanticByMapping[fk.ReferencedMapping] == relation.Target && foreignKeyMatchesRelationKeys(fk, relation) {
							carrying = append(carrying, fk)
						}
					}

					if !hasTable[relation.Target] {
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but no physical layer carries it to table %s: its target %s has no persistence mapping, so no foreign key can exist and the DDL creates no on delete clause",
								relation.ID, relation.OnDelete, mapping.Table, relation.Target),
							Subject: &relationSubject,
						})
						continue
					}

					switch {
					case len(relation.Keys) == 0 || relation.JoinTable != "":
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but correspondence to a direct foreign key on table %s cannot be established from its declared keys and storage path",
								relation.ID, relation.OnDelete, mapping.Table),
							Subject: &relationSubject,
						})
					case len(carrying) == 0:
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but no physical layer carries it to table %s: no foreign-key declaration on this mapping matches the declared key pairs to %s",
								relation.ID, relation.OnDelete, mapping.Table, relation.Target),
							Subject: &relationSubject,
						})
					case differentReferencedMappings(carrying):
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but matching foreign keys on table %s refer to different physical mappings; correspondence is ambiguous",
								relation.ID, relation.OnDelete, mapping.Table),
							Subject: &relationSubject,
						})
					default:
						first, mismatch := mismatchedForeignKey(carrying, relation.OnDelete)
						if !mismatch {
							continue
						}
						stated := first.OnDelete
						if stated == "" {
							stated = "no on-delete policy"
						}
						out = append(out, Diagnostic{
							Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
							Severity: Warning,
							Message: fmt.Sprintf(
								"relation %s states on-delete %q, but the physical layer carries a different policy to table %s: foreign key %s states %s",
								relation.ID, relation.OnDelete, mapping.Table, first.Name, stated),
							Subject: &relationSubject,
						})
					}
				}
			}
		}
	}
	return out
}

// foreignKeyMatchesRelationKeys compares whole source/target pairs. Reordering
// pairs together is equivalent for this check; swapping only one side is not.
func foreignKeyMatchesRelationKeys(fk persistence.ForeignKeyMapping, relation semantic.Relation) bool {
	if len(relation.Keys) == 0 || len(fk.Attributes) != len(relation.Keys) || len(fk.ReferencedAttributes) != len(relation.Keys) {
		return false
	}
	pairs := make(map[semantic.RelationKey]int, len(relation.Keys))
	for _, key := range relation.Keys {
		pairs[key]++
	}
	for i, attribute := range fk.Attributes {
		key := semantic.RelationKey{SourceAttribute: attribute, TargetAttribute: fk.ReferencedAttributes[i]}
		if pairs[key] == 0 {
			return false
		}
		pairs[key]--
	}
	return true
}

func differentReferencedMappings(fks []persistence.ForeignKeyMapping) bool {
	for i := 1; i < len(fks); i++ {
		if fks[i].ReferencedMapping != fks[0].ReferencedMapping {
			return true
		}
	}
	return false
}

// Name an actually mismatched declaration, not whichever FK happens to be first.
func mismatchedForeignKey(fks []persistence.ForeignKeyMapping, policy string) (persistence.ForeignKeyMapping, bool) {
	for _, fk := range fks {
		if fk.OnDelete != policy {
			return fk, true
		}
	}
	return persistence.ForeignKeyMapping{}, false
}
