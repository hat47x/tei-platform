package validation

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidateCandidateKeyUniquenessCorrespondence reports a candidate key the
// meaning states that no physical unique constraint carries.
//
// The two layers are separate on purpose. `semantic.CandidateKey` says which
// attribute combination identifies a row; `persistence.UniqueConstraintMapping`
// says which UNIQUE constraint the database creates. Nothing derives one from
// the other: a unique constraint comes only from a `unique` declaration in the
// mapping, and `internal/database/realization` never reads a candidate key.
//
// Measured: a Data whose `candidate-key OrderCode` holds `field sales.order.code`,
// mapped with no unique constraint, validates `ok`; its desired-schema emits two
// columns and a primary key and no UNIQUE at all. The database therefore accepts
// two rows with the same code, for a combination the meaning says identifies a
// row.
//
// This is a warning, not an error. The mapping is the database-owned decision,
// and a legacy table may genuinely carry no unique constraint — a table with
// duplicate rows already in it cannot gain one. What is wrong is letting a reader
// believe the meaning's uniqueness is enforced when no constraint carries it.
//
// A Data with no persistence mapping is not reported: there is no table, so
// there is nothing the key fails to reach. A candidate key that spans an
// attribute the mapping does not store is also not reported, for the same reason:
// the mapping cannot express the combination, so the absence is a property of the
// mapping's coverage, which its own checks speak about.
func ValidateCandidateKeyUniquenessCorrespondence(w ir.World) []Diagnostic {
	mapped := map[core.CanonicalID]persistence.Mapping{}
	for _, mapping := range w.Persistence {
		if _, exists := mapped[mapping.SemanticData]; !exists {
			mapped[mapping.SemanticData] = mapping
		}
	}
	if len(mapped) == 0 {
		return nil
	}

	var out []Diagnostic
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			mapping, hasTable := mapped[data.ID]
			if !hasTable {
				continue
			}
			stored := map[core.CanonicalID]bool{}
			for _, column := range mapping.Columns {
				stored[column.Attribute] = true
			}
			declared := map[string]bool{}
			for _, constraint := range mapping.UniqueConstraints {
				declared[attributeSetKey(constraint.Attributes)] = true
			}
			for _, key := range data.CandidateKeys {
				if len(key.Attributes) == 0 {
					continue
				}
				if !allStored(key.Attributes, stored) {
					// The mapping does not store every attribute the key
					// spans, so no constraint could carry this combination.
					// Reporting it would ask the mapping to express something
					// its own coverage checks already speak about.
					continue
				}
				if declared[attributeSetKey(key.Attributes)] {
					continue
				}
				keySubject := subject.Subject{Kind: "semantic-candidate-key", ID: string(key.ID)}
				out = append(out, Diagnostic{
					Code:     "CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE",
					Severity: Warning,
					Message: fmt.Sprintf(
						"candidate key %s states that %s identifies a row, but no unique constraint in its mapping carries it: the database accepts duplicate rows",
						key.ID, strings.Join(attributeNames(key.Attributes), " and ")),
					Subject: &keySubject,
				})
			}
		}
	}
	return out
}

// attributeSetKey orders an attribute set canonically, so a candidate key and a
// unique constraint naming the same attributes match regardless of the order the
// declarations wrote them in.
func attributeSetKey(attributes []core.CanonicalID) string {
	names := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		names = append(names, string(attribute))
	}
	sort.Strings(names)
	return strings.Join(names, "\x00")
}

func allStored(attributes []core.CanonicalID, stored map[core.CanonicalID]bool) bool {
	for _, attribute := range attributes {
		if !stored[attribute] {
			return false
		}
	}
	return true
}

func attributeNames(attributes []core.CanonicalID) []string {
	names := make([]string, 0, len(attributes))
	for _, attribute := range attributes {
		names = append(names, string(attribute))
	}
	return names
}
