package operations

import (
	"fmt"
	"strings"

	"tei/internal/ir"
	"tei/internal/validation"
)

// OperationKindDiagnostics derives every application's operation surface and
// reports operations whose kind is outside OperationKinds (ADR-0051 §2.5,
// #8534). The derivation itself only emits known kinds today; this check is
// what keeps an unregistered kind from being silently read as a standard
// operation if the surface grows one, and it is run by `tei validate` beside
// the other diagnostics.
func OperationKindDiagnostics(world ir.World) []validation.Diagnostic {
	surface := DeriveOperationSurface(world, "")
	var out []validation.Diagnostic
	for _, finding := range OperationKindsOutsideTheSet(surface.Operations) {
		out = append(out, unknownOperationKindDiagnostic(finding))
	}
	return out
}

// unknownOperationKindDiagnostic is the one place a kind outside the set becomes
// a diagnostic. It exists so the reject side has a unit expectation: the
// derivation cannot produce an unknown kind today, so the diagnostic is tested
// on the `operation kind=...` finding itself.
func unknownOperationKindDiagnostic(finding string) validation.Diagnostic {
	return validation.Diagnostic{
		Code:     "UNKNOWN_OPERATION_KIND",
		Severity: validation.Error,
		Message: fmt.Sprintf(
			"operation %s has a kind outside the closed set (%s); this package does not read a kind it does not know as a standard operation",
			finding, strings.Join(OperationKinds, ", "),
		),
	}
}
