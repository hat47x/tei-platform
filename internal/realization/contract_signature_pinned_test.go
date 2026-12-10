package realization

import (
	"testing"

	"tei/internal/database"
)

// pinnedContractSignature is the digest of the fixed Contract below, computed
// once and written here so a change in canonicalisation, field set or
// normalisation is visible as a changed expected value instead of silently
// redefining "current" for every declared revision.
const pinnedContractSignature = "sha256:4a4a892cee29574494f4188a7b54b42e2ec133c7a0c630e2dff12104b9d0bd68"

func TestContractSignatureIsPinnedForAFixedContract(t *testing.T) {
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	if got := ContractSignature(contract); got != pinnedContractSignature {
		t.Fatalf("ContractSignature changed for the fixed Contract:\n got: %s\nwant: %s", got, pinnedContractSignature)
	}
}
