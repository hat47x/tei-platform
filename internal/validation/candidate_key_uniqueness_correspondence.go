package validation

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/subject"
)

// ValidateCandidateKeyUniquenessCorrespondence reports a candidate key the
// meaning states that no physical declaration carries.
//
// The two layers are separate on purpose. `semantic.CandidateKey` says which
// attribute combination identifies a row; the mapping says what the database
// creates. Nothing derives one from the other: `internal/database/realization`
// never reads a candidate key, so a physical declaration must be written for the
// uniqueness to exist.
//
// Three declarations can carry it, and the check counts all three:
// `Mapping.PrimaryKey`, `Mapping.UniqueConstraints`, and a `Mapping.Indexes`
// entry with `Unique`. Counting only one reports a key the database does enforce
// as unenforced — measured: `examples/shop-catalog` declares
// `candidate-key OrderKey` over `shop.order.order_id` and maps that attribute as
// `primary-key`, so the PRIMARY KEY carries it and no unique constraint names it.
// Counting a non-unique index instead would accept a combination the database
// lets repeat.
//
// The declaration also has to be over required columns: a database admits any
// number of rows with no value in a UNIQUE column, so those rows are not
// identified. This holds even where NULLs are declared not distinct.
//
// Measured: a Data whose `candidate-key OrderCode` holds `field sales.order.code`,
// mapped with no primary key over it and no unique constraint, validates `ok`;
// its desired-schema emits two columns and a primary key over another attribute
// and no UNIQUE. The database therefore accepts two rows with the same code, for
// a combination the meaning says identifies a row.
//
// This is a warning, not an error. The mapping is the database-owned decision,
// and a legacy table may genuinely carry no unique declaration — a table with
// duplicate rows already in it cannot gain one. What is wrong is letting a reader
// believe the meaning's uniqueness is enforced when no constraint carries it.
//
// A Data with no persistence mapping is not reported: there is no table, so
// there is nothing the key fails to reach. A candidate key that spans an
// attribute the mapping does not store is also not reported, for the same reason:
// the mapping cannot express the combination, so the absence is a property of the
// mapping's coverage, which its own checks speak about.
func ValidateCandidateKeyUniquenessCorrespondence(w ir.World) []Diagnostic {
	// Every mapping of a Data is checked, not the first one found. A Data may
	// carry more than one persistence mapping (the store refuses a second one at
	// write time, but `tei validate` accepts it), and each table that stores the
	// Data must make the key unique on its own. Checking only the first mapping
	// reported nothing for a second table that allowed duplicates — measured:
	// two mappings of one Data, the first with `primary-key` over the key and the
	// second with no primary key and no unique constraint, validated `ok` and the
	// check was silent.
	mapped := map[core.CanonicalID][]persistence.Mapping{}
	for _, mapping := range w.Persistence {
		mapped[mapping.SemanticData] = append(mapped[mapping.SemanticData], mapping)
	}
	if len(mapped) == 0 {
		return nil
	}

	var out []Diagnostic
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			mappings, hasTable := mapped[data.ID]
			if !hasTable {
				continue
			}
			for _, mapping := range mappings {
				stored := map[core.CanonicalID]bool{}
				optional := map[core.CanonicalID]bool{}
				for _, column := range mapping.Columns {
					stored[column.Attribute] = true
					optional[column.Attribute] = column.Nullability != persistence.Required
				}
				declared := map[string]bool{}
				for _, attributes := range fullRowUniqueSets(mapping) {
					declared[attributeSetKey(attributes)] = true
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
					names := strings.Join(attributeNames(key.Attributes), " and ")
					message := fmt.Sprintf(
						"candidate key %s states that %s identifies a row, but the declared primary key, unique constraints, and unconditional attribute-only unique indexes in table %s do not establish uniqueness for that combination",
						key.ID, names, mapping.Table)
					if declared[attributeSetKey(key.Attributes)] {
						if !slices.ContainsFunc(key.Attributes, func(a core.CanonicalID) bool { return optional[a] }) {
							continue
						}
						message = fmt.Sprintf(
							"candidate key %s states that %s identifies a row, but table %s declares it unique over an optional column; a row with no value there is not identified",
							key.ID, names, mapping.Table)
					}
					keySubject := subject.Subject{Kind: "semantic-candidate-key", ID: string(key.ID)}
					out = append(out, Diagnostic{
						Code:     "CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE",
						Severity: Warning,
						Message:  message,
						Subject:  &keySubject,
					})
				}
			}
		}
	}
	return out
}

// fullRowUniqueSets lists the attribute sets the mapping declares unique over
// every row: the primary key, unique constraints, and unique indexes without a
// predicate or expression key. A partial index does not cover every row, and
// dropping an expression key would make a wider index look like a narrower
// constraint. Nullability is the caller's concern.
func fullRowUniqueSets(mapping persistence.Mapping) [][]core.CanonicalID {
	var out [][]core.CanonicalID
	if len(mapping.PrimaryKey) > 0 {
		out = append(out, mapping.PrimaryKey)
	}
	for _, constraint := range mapping.UniqueConstraints {
		out = append(out, constraint.Attributes)
	}
	for _, index := range mapping.Indexes {
		if !index.Unique || index.Predicate != nil {
			continue
		}
		if len(index.Keys) == 0 {
			out = append(out, index.Attributes)
			continue
		}
		if len(index.Attributes) != 0 {
			// Invalid mixed key representations are diagnosed separately.
			continue
		}
		keys := make([]core.CanonicalID, 0, len(index.Keys))
		for _, key := range index.Keys {
			if key.Attribute == "" || key.Expression != nil {
				break
			}
			keys = append(keys, key.Attribute)
		}
		if len(keys) == len(index.Keys) {
			out = append(out, keys)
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
