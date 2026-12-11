package validation

import (
	"strings"
	"testing"
)

// pinnedContractRevision is the ContractSignature of the shared validation
// fixture (find_by_id / id customer.customer_id / customer.customer /
// zero-or-one), computed once and written here so the drift test does not
// derive its expectation from the implementation under test.
const pinnedContractRevision = "sha256:4a4a892cee29574494f4188a7b54b42e2ec133c7a0c630e2dff12104b9d0bd68"

func hasWarningCode(diagnostics []Diagnostic, code string) bool {
	for _, diagnostic := range diagnostics {
		if diagnostic.Code == code && diagnostic.Severity == Warning {
			return true
		}
	}
	return false
}

// A realization may declare the Contract signature it was authored against.
// When the declaration carries a different digest, the mapping can still
// validate structurally while describing a different Query, so validate must
// name the drift instead of staying silent. An undeclared digest is unbound,
// not stale.
func TestSQLRealizationContractRevisionDriftIsNamedAsAWarning(t *testing.T) {
	world := contractQuerySQLValidationWorld()
	world.ContractQuerySQLRealizations[0].ContractRevision = "sha256:not-the-current-signature"

	diagnostics := ValidateContractQuerySQLRealizations(world)
	if !hasWarningCode(diagnostics, "CONTRACT_QUERY_SQL_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("a stale declared contract revision was not named: %#v", diagnostics)
	}
}

func TestSQLRealizationContractRevisionCurrentAndUnboundAreSilent(t *testing.T) {
	current := contractQuerySQLValidationWorld()
	current.ContractQuerySQLRealizations[0].ContractRevision = pinnedContractRevision
	if diagnostics := ValidateContractQuerySQLRealizations(current); hasWarningCode(diagnostics, "CONTRACT_QUERY_SQL_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("a current declared contract revision was reported stale: %#v", diagnostics)
	}

	unbound := contractQuerySQLValidationWorld()
	unbound.ContractQuerySQLRealizations[0].ContractRevision = ""
	if diagnostics := ValidateContractQuerySQLRealizations(unbound); hasWarningCode(diagnostics, "CONTRACT_QUERY_SQL_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("an undeclared contract revision was reported stale: %#v", diagnostics)
	}
}

func TestCallableRealizationContractRevisionDriftIsNamedAsAWarning(t *testing.T) {
	world := callableValidationWorld()
	world.ContractQueryCallableRealizations[0].ContractRevision = "sha256:not-the-current-signature"

	diagnostics := ValidateContractQueryCallableRealizations(world)
	if !hasWarningCode(diagnostics, "CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("a stale declared contract revision was not named: %#v", diagnostics)
	}
}

func TestCallableRealizationContractRevisionCurrentAndUnboundAreSilent(t *testing.T) {
	current := callableValidationWorld()
	current.ContractQueryCallableRealizations[0].ContractRevision = pinnedContractRevision
	if diagnostics := ValidateContractQueryCallableRealizations(current); hasWarningCode(diagnostics, "CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("a current declared contract revision was reported stale: %#v", diagnostics)
	}

	unbound := callableValidationWorld()
	unbound.ContractQueryCallableRealizations[0].ContractRevision = ""
	if diagnostics := ValidateContractQueryCallableRealizations(unbound); hasWarningCode(diagnostics, "CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT_REVISION_STALE") {
		t.Fatalf("an undeclared contract revision was reported stale: %#v", diagnostics)
	}
}

// The warning message carries both digests so a reader can tell which
// declaration must be re-authored; it must not be a bare "stale".
func TestContractRevisionStaleMessageCarriesBothDigests(t *testing.T) {
	world := callableValidationWorld()
	world.ContractQueryCallableRealizations[0].ContractRevision = "sha256:old"

	diagnostics := ValidateContractQueryCallableRealizations(world)
	var message string
	for _, diagnostic := range diagnostics {
		if strings.Contains(diagnostic.Code, "CONTRACT_REVISION_STALE") {
			message = diagnostic.Message
		}
	}
	if !strings.Contains(message, "sha256:old") || !strings.Contains(message, pinnedContractRevision) {
		t.Fatalf("the stale message does not name both revisions: %q", message)
	}
}
