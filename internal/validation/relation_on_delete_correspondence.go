package validation

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidateRelationOnDeleteCorrespondence reports a semantic relation that states
// an on-delete policy the database never carries.
//
// The two layers are separate on purpose. `semantic.Relation.OnDelete` states
// what the model says about deleting the referenced row. A foreign key in a
// Persistence Mapping states what the database creates. Nothing derives one from
// the other, and nothing carries the policy across:
//
//   - `ForeignKeyMapping` has no `OnDelete` field, so a `foreign-key` declaration
//     cannot state the policy even if an author wanted to;
//   - `physical.ForeignKey` has no `OnDelete` field either, so the realized model
//     has nothing to emit;
//   - a foreign key comes only from that declaration, never from a relation.
//
// So a relation may state `cascade` and the DDL still creates no `on delete`
// clause. Measured: a Workspace declaring `on-delete cascade` on
// `order_line` -> `order`, with a persistence mapping for both, validates `ok`;
// its desired-schema emits two tables and a primary key each and no foreign key
// at all; applying it and deleting the parent row leaves the child rows in place,
// and `pg_constraint` shows only `contype='p'`.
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
					message := fmt.Sprintf(
						"relation %s states on-delete %q, but no physical layer carries it to table %s: the foreign key types have no field for the policy and the DDL creates no on delete clause, so the database does not enforce it",
						relation.ID, relation.OnDelete, mapping.Table)
					if !hasTable[relation.Target] {
						// Naming the missing side matters: the fix is to map the
						// target, not to declare a foreign key that has nothing to
						// point at.
						message = fmt.Sprintf(
							"relation %s states on-delete %q, but no physical layer carries it to table %s: its target %s has no persistence mapping, so no foreign key can exist and the DDL creates no on delete clause",
							relation.ID, relation.OnDelete, mapping.Table, relation.Target)
					}
					out = append(out, Diagnostic{
						Code:     "ON_DELETE_NOT_CARRIED_BY_STORAGE",
						Severity: Warning,
						Message:  message,
						Subject:  &relationSubject,
					})
				}
			}
		}
	}
	return out
}
