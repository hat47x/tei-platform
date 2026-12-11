package validation

import "tei/internal/ir"

// callableRealizationCodes names the diagnostics of the stored procedure and
// database function forms. The two forms share one validator because the
// mapping rules are the same; the realization identity keeps the forms apart.
// Every code is a whole literal so the coverage ratchet can see it.
var callableRealizationCodes = contractQueryRealizationCodes{
	SubjectKind: "contract-query-callable-realization",
	DisplayName: "Contract Query callable realization",

	DuplicateCode:         "DUPLICATE_CONTRACT_QUERY_CALLABLE_REALIZATION",
	AmbiguousDatabaseCode: "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_DATABASE",
	UnknownDatabaseCode:   "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_DATABASE",
	AmbiguousContractCode: "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT",
	UnknownContractCode:   "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT",
	AmbiguousQueryCode:    "AMBIGUOUS_CONTRACT_QUERY_CALLABLE_REALIZATION_QUERY",
	UnknownQueryCode:      "UNKNOWN_CONTRACT_QUERY_CALLABLE_REALIZATION_QUERY",
	InvalidCode:           "INVALID_CONTRACT_QUERY_CALLABLE_REALIZATION",

	AttributeOutsideResultDataCode: "CONTRACT_QUERY_CALLABLE_RESULT_ATTRIBUTE_OUTSIDE_RESULT_DATA",
	ColumnNotPersistedCode:         "CONTRACT_QUERY_CALLABLE_RESULT_COLUMN_NOT_PERSISTED",
	ContractRevisionStaleCode:      "CONTRACT_QUERY_CALLABLE_REALIZATION_CONTRACT_REVISION_STALE",
}

// ValidateContractQueryCallableRealizations checks the target reference,
// signature mapping and result Data agreement of every stored procedure or
// database function realization.
//
// The callable body lives in the database outside the Workspace, so this
// validation cannot check it: it checks the declaration, exactly as the native
// SQL form's validation checks the mapping and not the SQL semantics.
func ValidateContractQueryCallableRealizations(w ir.World) []Diagnostic {
	views := make([]contractQueryRealizationView, 0, len(w.ContractQueryCallableRealizations))
	for _, realizationDef := range w.ContractQueryCallableRealizations {
		views = append(views, contractQueryRealizationView{
			Identity:                 realizationDef.Identity(),
			Target:                   realizationDef.Target,
			ResultColumns:            realizationDef.ResultColumns,
			DeclaredContractRevision: realizationDef.ContractRevision,
			ValidateContract:         realizationDef.ValidateContract,
		})
	}
	return validateContractQueryRealizations(w, callableRealizationCodes, views)
}
