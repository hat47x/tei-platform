package operations

import (
	"fmt"
	"sort"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// deriveCollectionOperations derives one multi-level save operation per header
// Data that has a declared capability able to replace its detail set.
//
// The derivation is deliberately narrow, because the measured cases draw the
// line: a header+detail save is one transaction (case 5), it can carry an
// OperationID and a receipt (case 6), and a detail-set digest can detect a
// detail-only concurrent change (case 7). What the standard surface did not have
// was an operation for it — the save existed only as a handwritten capability.
//
// The shape it derives:
//
//   - the header Data is the effect target of a declared capability whose effect
//     kind is update,
//   - the header has a relation to a detail Data with cardinality many,
//   - the header has a key (the operation needs an identity to save under),
//   - the capability accepts the detail Data (so the capability says it handles
//     the details, not just the header).
//
// Anything smaller than that is not claimed: two levels, not recursion. A
// capability that updates a plain Data with no many relation produces no
// collection operation, and the surface keeps its per-Data create/update.
func deriveCollectionOperations(
	world ir.World,
	app application.Application,
	index surfaceIndex,
) ([]Operation, []SurfaceGap) {
	var ops []Operation
	var gaps []SurfaceGap

	aliases := append([]application.DatabaseRequirement(nil), app.Databases...)
	sort.Slice(aliases, func(i, j int) bool { return aliases[i].Alias < aliases[j].Alias })

	for _, alias := range aliases {
		mappings := persistenceForDatabase(world.Persistence, alias.TargetDatabase)
		for _, mapping := range mappings {
			if alias.Access == database.AccessRead {
				continue
			}
			header, ok := index.data[mapping.SemanticData]
			if !ok {
				continue
			}
			// Only a Data with a many relation is the header of a detail set.
			details := detailRelations(header, index)
			if len(details) == 0 {
				continue
			}
			for _, detail := range details {
				capability, found := index.collectionCapability(header.ID, detail.Target)
				if !found {
					continue
				}
				key := surfaceKey(header, mapping)
				if len(key) == 0 {
					gaps = append(gaps, SurfaceGap{
						Target: string(header.ID),
						Kind:   "save_collection",
						Reason: "missing-semantics",
						Detail: fmt.Sprintf("capability %s can replace %s of %s, but the header has no key to save under",
							capability, detail.ID, header.ID),
					})
					continue
				}
				ops = append(ops, Operation{
					ID:            operationID(app.ID, "save_collection", header.ID),
					Kind:          "save_collection",
					Target:        string(header.ID),
					Origin:        "derived",
					Inputs:        append(append([]string{}, key...), string(detail.ID)),
					Preconditions: []string{"expected-state:" + firstKey(key)},
					Effects:       []string{"update:" + string(header.ID), "replace:" + string(detail.ID)},
					Concurrency:   "expected-state",
					Binding:       string(capability),
					Autonomy:      "attended",
					Basis: "the declared capability " + string(capability) +
						" updates " + string(header.ID) + " and accepts " + string(detail.ID) +
						", and relation " + string(detail.ID) + " names its rows; the derivation states that one declared capability saves a header and its detail set, and does not derive the detail-set guard, the digest, or the receipt",
				})
			}
		}
	}
	return ops, gaps
}

// detailRelations returns the many relations of a Data, sorted by relation ID.
func detailRelations(data semantic.Data, index surfaceIndex) []semantic.Relation {
	var out []semantic.Relation
	for _, relation := range data.Relations {
		if relation.Cardinality != semantic.CardinalityMany {
			continue
		}
		if _, known := index.data[relation.Target]; !known {
			continue
		}
		out = append(out, relation)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// collectionCapability returns the declared capability that can save a header and
// its detail set: its effect is an update of the header Data and it accepts the
// detail Data as an input.
func (i surfaceIndex) collectionCapability(header, detail core.CanonicalID) (core.CanonicalID, bool) {
	var found []core.CanonicalID
	for capabilityID, capability := range i.capabilities {
		if capability.Effect == nil || capability.Effect.Kind != semantic.DataEffectUpdate {
			continue
		}
		if capability.Effect.Data != header {
			continue
		}
		acceptsDetail := false
		for _, input := range capability.Inputs {
			if input.Type == detail {
				acceptsDetail = true
			}
		}
		if !acceptsDetail {
			continue
		}
		found = append(found, capabilityID)
	}
	if len(found) == 0 {
		return "", false
	}
	// Deterministic choice: the smallest capability ID, so the derivation does not
	// depend on map iteration or declaration order.
	sort.Slice(found, func(i, j int) bool { return found[i] < found[j] })
	return found[0], true
}

// firstKey returns the first business key attribute, which is the identity an
// expected-state comparison names.
func firstKey(key []string) string {
	if len(key) == 0 {
		return ""
	}
	return key[0]
}
