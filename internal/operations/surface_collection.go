package operations

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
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
	routes []dataRoutes,
	app application.Application,
	index surfaceIndex,
) ([]Operation, []SurfaceGap) {
	var ops []Operation
	var gaps []SurfaceGap

	writers := make(map[core.CanonicalID][]operationRoute, len(routes))
	for _, g := range routes {
		writers[g.data] = g.writers
	}
	for _, g := range routes {
		if len(g.writers) == 0 {
			continue
		}
		header, ok := index.data[g.data]
		if !ok {
			continue
		}
		// Only a Data with a many relation is the header of a detail set.
		details := detailRelations(header, index)
		if len(details) == 0 {
			continue
		}
		// The operation ID is app.kind.header: one save_collection per header.
		// Two detail relations that each have a fitting capability would
		// therefore derive two operations under one ID with different
		// inputs and bindings, and BuildOperationContract would keep the
		// first one. The identity of a set to replace must not be decided by
		// ID order, so an ambiguous header is reported and derives nothing
		// (#8095 S-8095-ID1).
		var fitted []semantic.Relation
		for _, detail := range details {
			if candidates := index.collectionCapabilities(header.ID, detail.Target); len(candidates) > 0 {
				fitted = append(fitted, detail)
			}
		}
		if len(fitted) > 1 {
			gaps = append(gaps, SurfaceGap{
				Target: string(header.ID),
				Kind:   "save_collection",
				Reason: "ambiguous-detail-set",
				Detail: fmt.Sprintf("%s declares %d many relations a capability can replace (%s); their save_collection operations would share one identity, so none is derived instead of choosing one by ID order",
					header.ID, len(fitted), relationIDs(fitted)),
			})
			continue
		}
		if len(fitted) == 0 {
			continue
		}
		if len(g.writers) > 1 {
			gaps = append(gaps, routeGap(g.data, "save_collection", g.writers))
			continue
		}
		mapping := g.writers[0].mapping
		for _, detail := range fitted {
			if paths := writers[detail.Target]; len(paths) > 1 {
				gap := routeGap(g.data, "save_collection", paths)
				gap.Detail = "detail " + string(detail.Target) + ": " + gap.Detail
				gaps = append(gaps, gap)
				continue
			}
			candidates := index.collectionCapabilities(header.ID, detail.Target)
			if len(candidates) > 1 {
				gaps = append(gaps, SurfaceGap{
					Target: string(header.ID),
					Kind:   "save_collection",
					Reason: "ambiguous-capability",
					Detail: fmt.Sprintf("%d capabilities can replace %s of %s (%s); the derivation does not choose one by ID order, so no binding is named",
						len(candidates), detail.ID, header.ID, capabilityIDs(candidates)),
				})
				continue
			}
			capability := candidates[0]
			key, keyGap := surfaceKey(header, mapping)
			if len(key) == 0 {
				gaps = append(gaps, keyGap.gap(string(header.ID), "save_collection",
					fmt.Sprintf("capability %s can replace %s of %s, but the header has no key to save under",
						capability, detail.ID, header.ID)))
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

// collectionCapabilities returns every declared capability that can save a header
// and its detail set: its effect is an update of the header Data and it accepts
// the detail Data as an input. All candidates are returned, sorted by ID, so the
// caller can refuse an ambiguous binding instead of picking one: which
// capability binds is business meaning, and ID order is not a statement about
// that (#8095 S-8095-ID1).
func (i surfaceIndex) collectionCapabilities(header, detail core.CanonicalID) []core.CanonicalID {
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
	sort.Slice(found, func(i, j int) bool { return found[i] < found[j] })
	return found
}

// relationIDs renders the relation IDs of a candidate list for a diagnostic.
func relationIDs(relations []semantic.Relation) string {
	ids := make([]string, 0, len(relations))
	for _, relation := range relations {
		ids = append(ids, string(relation.ID))
	}
	return strings.Join(ids, ", ")
}

// capabilityIDs renders the capability IDs of a candidate list for a diagnostic.
func capabilityIDs(capabilities []core.CanonicalID) string {
	ids := make([]string, 0, len(capabilities))
	for _, capability := range capabilities {
		ids = append(ids, string(capability))
	}
	return strings.Join(ids, ", ")
}

// firstKey returns the first business key attribute, which is the identity an
// expected-state comparison names.
func firstKey(key []string) string {
	if len(key) == 0 {
		return ""
	}
	return key[0]
}
