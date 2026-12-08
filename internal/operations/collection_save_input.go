package operations

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// CollectionSaveInput is the generic save path's input for one save_collection
// operation: the header's attribute values, the detail rows, and the digest the
// caller read.
//
// The names here are the save path's names (attribute local names), so the
// application side states no SQL, no table name and no column name. They are
// derived from the operation contract, not hard-coded: a consumer that asked the
// contract for the shape and then wrote its own names would be guessing twice.
type CollectionSaveInput struct {
	// Inputs are the header's values, keyed by attribute local name.
	Inputs map[string]string
	// Rows are the detail rows, keyed by the detail Data's attribute local
	// names, plus the reserved key "_kind" that names the row's operation.
	Rows []map[string]string
	// DetailDigest is the digest the caller read. It is non-empty only when the
	// contract declares a digest guard, and then it is required.
	DetailDigest string
}

// CollectionRowKindKey is the reserved key inside one row that names the row's
// operation. It mirrors the generic save path's convention.
const CollectionRowKindKey = "_kind"

// CollectionSaveInputFor turns a caller's canonical-attribute-keyed values into
// the generic save path's local-name-keyed input, reading the names from the
// contract. It refuses:
//
//   - an operation whose contract has no detail set (this is a single-Data save),
//   - a header name the contract does not list as an input,
//   - a detail row name that is neither an attribute of the detail Data nor the
//     reserved operation key,
//   - a missing digest when the contract declares a digest guard, and
//   - a stated digest when the contract declares no guard (an expectation the
//     operation did not ask for would make the guard mean two different things).
func CollectionSaveInputFor(world ir.World, contract OperationContract, header map[string]string, rows []map[string]string, digest string) (CollectionSaveInput, error) {
	if contract.DetailSet == nil {
		return CollectionSaveInput{}, fmt.Errorf("operation %s saves one Data and declares no detail set", contract.Operation)
	}
	out := CollectionSaveInput{Inputs: map[string]string{}, DetailDigest: digest}

	// Header names: the contract's inputs decide which names are meaningful.
	known := make(map[core.CanonicalID]bool, len(contract.Inputs))
	for _, input := range contract.Inputs {
		known[input.Attribute] = true
	}
	for attribute, value := range header {
		if !known[core.CanonicalID(attribute)] {
			return CollectionSaveInput{}, fmt.Errorf("%s is not an input of %s", attribute, contract.Operation)
		}
		local, ok := localNameFor(core.CanonicalID(attribute))
		if !ok {
			return CollectionSaveInput{}, fmt.Errorf("%s has no local name", attribute)
		}
		out.Inputs[string(local)] = value
	}

	// Detail names: the detail Data's attributes decide which names are
	// meaningful. The lock at the end of the type is a comment on why the loop
	// below tolerates already-local names.
	detailAttributes, err := attributesOfData(world, contract.DetailSet.Target)
	if err != nil {
		return CollectionSaveInput{}, err
	}
	byCanonical := make(map[core.CanonicalID]bool, len(detailAttributes))
	byLocal := make(map[string]bool, len(detailAttributes))
	for _, attribute := range detailAttributes {
		byCanonical[attribute.ID] = true
		if local, ok := localNameFor(attribute.ID); ok {
			byLocal[string(local)] = true
		}
	}
	for i, row := range rows {
		converted := make(map[string]string, len(row))
		for name, value := range row {
			if name == CollectionRowKindKey {
				converted[name] = value
				continue
			}
			switch {
			case byCanonical[core.CanonicalID(name)]:
				local, ok := localNameFor(core.CanonicalID(name))
				if !ok {
					return CollectionSaveInput{}, fmt.Errorf("row %d: %s has no local name", i+1, name)
				}
				converted[string(local)] = value
			case byLocal[name]:
				converted[name] = value
			default:
				return CollectionSaveInput{}, fmt.Errorf("row %d: %s is not an attribute of %s", i+1, name, contract.DetailSet.Target)
			}
		}
		out.Rows = append(out.Rows, converted)
	}

	// The digest is the contract's requirement, not the caller's option.
	switch contract.DetailSet.Guard {
	case "digest":
		if digest == "" {
			return CollectionSaveInput{}, fmt.Errorf("the contract requires input %s (detail-set digest) and the caller stated none", contract.DetailSet.DigestInput)
		}
		out.DetailDigest = digest
	default:
		if digest != "" {
			return CollectionSaveInput{}, fmt.Errorf("the contract declares no detail-set guard, but the caller stated a digest")
		}
		out.DetailDigest = ""
	}
	return out, nil
}

// attributesOfData reads one Data's attributes from the world.
func attributesOfData(world ir.World, data core.CanonicalID) ([]semantic.Attribute, error) {
	for _, namespace := range world.Semantics {
		for _, entity := range namespace.Data {
			if entity.ID == data {
				return entity.Attributes, nil
			}
		}
	}
	return nil, fmt.Errorf("%s is not declared in any semantic namespace", data)
}
