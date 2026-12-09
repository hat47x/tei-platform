package validation

import "tei/internal/ir"

// callableRealizationCodes names the diagnostics of the stored procedure and
// database function forms. The two forms share one validator because the
// mapping rules are the same; the realization identity keeps the forms apart.
var callableRealizationCodes = contractQueryRealizationCodePrefixes{
	SubjectKind:         "contract-query-callable-realization",
	DisplayName:         "Contract Query callable realization",
	ReferenceCodePrefix: "CONTRACT_QUERY_CALLABLE_REALIZATION",
	ResultCodePrefix:    "CONTRACT_QUERY_CALLABLE",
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
			Identity:         realizationDef.Identity(),
			Target:           realizationDef.Target,
			ResultColumns:    realizationDef.ResultColumns,
			ValidateContract: realizationDef.ValidateContract,
		})
	}
	return validateContractQueryRealizations(w, callableRealizationCodes, views)
}
