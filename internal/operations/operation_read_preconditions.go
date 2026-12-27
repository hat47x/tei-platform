package operations

import (
	"slices"
	"sort"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// ReadPrecondition is one reserved input a caller supplies from the row it
// displayed rather than choosing as a new value: the version read before an
// update, or the values read before an update. Name and Role are the same
// fields the operation API publishes, so the form and the dialogue do not
// invent a second spelling for them. Fields is the set of mutable input names
// the API's expected object accepts; a precondition is absent from a kind that
// does not state it.
type ReadPrecondition struct {
	Name      string           `json:"name"`
	Role      string           `json:"role"`
	Required  bool             `json:"required"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	Fields    []core.LocalName `json:"fields,omitempty"`
}

// readPreconditionsFor projects the reserved read-time inputs of an update, and
// the version of the header a save_collection saves under: that save replaces
// the header's detail set, so it states the header version it read as well.
// They are not new writable fields: the screen supplies the displayed values
// instead of treating them as free caller edits. The list mirrors the API's
// expected/expectedVersion properties (names, requiredness and x-tei-role),
// including the transition case where expected is optional because the fixed
// state is bound by the declaration.
func readPreconditionsFor(world ir.World, contract OperationContract) []ReadPrecondition {
	switch contract.Kind {
	case "update":
	case "save_collection":
		return versionPreconditionsFor(world, contract)
	default:
		return nil
	}
	fixed := map[core.CanonicalID]bool{}
	for _, input := range contract.FixedInputs {
		fixed[input.Attribute] = true
	}
	keyed := map[core.CanonicalID]bool{}
	for _, field := range contract.BusinessKey {
		keyed[field.Attribute] = true
	}
	var mutable []core.LocalName
	facets := attributeContractFacets(contract)
	if contract.UpdateScope != nil && contract.UpdateScope.Derived {
		for _, attributeID := range contract.UpdateScope.Attributes {
			if fixed[attributeID] || keyed[attributeID] {
				continue
			}
			// Only a client-editable facet is a key of expected. An immutable
			// attribute can stay in the declared write scope but is read-only
			// on this update, so it is not a value the caller chooses.
			if facet, known := facets[attributeID]; known && !facet.Editable.Editable {
				continue
			}
			// The API states no property for an attribute the contract carries
			// no field for; the form names only what the request schema names.
			if _, ok := contractFieldFor(contract, attributeID); !ok {
				continue
			}
			name, ok := localNameFor(attributeID)
			if !ok {
				continue
			}
			mutable = append(mutable, name)
		}
	}
	sort.Slice(mutable, func(i, j int) bool { return mutable[i] < mutable[j] })
	out := []ReadPrecondition{{
		Name:     DeclaredUpdateExpectedField,
		Role:     "read-state",
		Required: contract.Transition == nil,
		Fields:   mutable,
	}}
	return append(out, versionPreconditionsFor(world, contract)...)
}

func versionPreconditionsFor(world ir.World, contract OperationContract) []ReadPrecondition {
	attribute := operationVersionAttribute(world, core.CanonicalID(contract.Target))
	if attribute == "" {
		return nil
	}
	return []ReadPrecondition{{
		Name:      DeclaredUpdateExpectedVersionField,
		Role:      "read-version",
		Required:  true,
		Attribute: attribute,
	}}
}

// operationVersionAttribute is the mapped version attribute of the target, or
// empty when the mapping declares none. The API and the UI projections use this
// one answer for whether an update has a business version.
func operationVersionAttribute(world ir.World, target core.CanonicalID) core.CanonicalID {
	for _, mapping := range world.Persistence {
		if mapping.SemanticData == target && mapping.VersionAttribute != "" {
			return mapping.VersionAttribute
		}
	}
	return ""
}

// UnstatedReads lists, sorted, the written attributes of one update whose
// read-time value the caller did not state. Writing any of them could overwrite
// another writer's change unnoticed, so an entrance refuses the update. The
// caller passes the attributes the update writes, without the key.
//
// It is empty for a mapping that declares a version: the version covers the
// whole row, and the writer already requires it.
func UnstatedReads(mapping persistence.Mapping, written []core.CanonicalID, stated func(core.CanonicalID) bool) []core.CanonicalID {
	if mapping.VersionAttribute != "" {
		return nil
	}
	var missing []core.CanonicalID
	for _, attribute := range written {
		if !stated(attribute) {
			missing = append(missing, attribute)
		}
	}
	slices.Sort(missing)
	return missing
}
