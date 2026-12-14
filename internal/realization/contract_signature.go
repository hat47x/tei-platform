package realization

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database"
)

// ContractSignature returns a deterministic digest of the parts of a Contract
// Query that a realization must stay compatible with: the Query name, the
// typed inputs (name, type, nullability), the result Data and cardinality.
//
// It exists so a realization can declare which Contract signature it was
// authored against and a reader can then tell "current" from "stale" instead
// of assuming that a mapping that still validates describes the same Query.
// The digest deliberately excludes physical names: a parameter or result
// column rename is a realization change, not a Contract change.
//
// Input order is normalized because inputs are named, so a declaration that
// reorders them describes the same Contract. Duplicate input names are kept
// sorted rather than merged; validation rejects them separately.
func ContractSignature(contract database.QueryContract) string {
	inputs := make([]database.QueryInput, 0, len(contract.Inputs))
	for _, input := range contract.Inputs {
		inputs = append(inputs, database.QueryInput{Name: input.Name, Type: input.Type, Nullable: input.Nullable})
	}
	sort.SliceStable(inputs, func(i, j int) bool { return inputs[i].Name < inputs[j].Name })
	payload := struct {
		Name              string                          `json:"name"`
		Inputs            []database.QueryInput           `json:"inputs"`
		Result            core.CanonicalID                `json:"result,omitempty"`
		ResultCardinality database.QueryResultCardinality `json:"resultCardinality,omitempty"`
	}{
		Name:              contract.Name,
		Inputs:            inputs,
		Result:            contract.Result,
		ResultCardinality: contract.ResultCardinality,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		// Every member is a string or bool, so marshal cannot fail. Return a
		// value no declaration can equal rather than an empty digest that
		// could silently compare equal to "not declared".
		return "sha256:unavailable"
	}
	sum := sha256.Sum256(encoded)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// ContractDriftState names how a declared Contract revision relates to the
// Contract as it is read now. "unbound" is not a failure: it says the
// declaration does not carry a revision, so drift cannot be decided.
type ContractDriftState string

const (
	// ContractDriftUnbound means the realization declares no Contract
	// revision. The plan must not read this as current.
	ContractDriftUnbound ContractDriftState = "unbound"
	// ContractDriftCurrent means the declared revision equals the Contract
	// signature read now.
	ContractDriftCurrent ContractDriftState = "current"
	// ContractDriftStale means the declared revision differs from the
	// Contract signature read now. The realization may still map structurally,
	// but it was authored against a different Query signature.
	ContractDriftStale ContractDriftState = "stale"
)

// ContractDrift classifies a declared Contract revision against the Contract
// as it is read now.
func ContractDrift(declaredRevision string, contract database.QueryContract) ContractDriftState {
	declaredRevision = strings.TrimSpace(declaredRevision)
	if declaredRevision == "" {
		return ContractDriftUnbound
	}
	if declaredRevision == ContractSignature(contract) {
		return ContractDriftCurrent
	}
	return ContractDriftStale
}
