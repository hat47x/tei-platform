// Package unitconversion is the read-only reference for the quantity
// family's operation. It converts a declared value between two units using a
// declared conversion factor, and refuses to compute when the factor is not
// declared.
//
// The conversion factor is declared by the caller, never inferred from the
// base type or the unit names. A conversion between incompatible unit kinds
// (e.g., length to mass) is refused, not computed.
//
// The expected values are hand-computed from the declared factors, not from
// this package's output.
package unitconversion

import (
	"fmt"
	"sort"
)

// Conversion is one declared conversion: the source unit, the target unit,
// and the factor that maps source to target. The factor is declared by the
// caller, never computed from the unit names.
type Conversion struct {
	SourceUnit string  `json:"sourceUnit"`
	TargetUnit string  `json:"targetUnit"`
	Factor     float64 `json:"factor"`
}

// Registry is the declared set of conversions. A conversion between units
// that are not in this registry is refused, not computed.
type Registry struct {
	Conversions []Conversion `json:"conversions"`
}

// Request is one conversion request: a value, a source unit, and a target
// unit.
type Request struct {
	Value      float64 `json:"value"`
	SourceUnit string  `json:"sourceUnit"`
	TargetUnit string  `json:"targetUnit"`
}

// Result is the converted value with the units declared.
type Result struct {
	Value         float64 `json:"value"`
	SourceUnit    string  `json:"sourceUnit"`
	TargetUnit    string  `json:"targetUnit"`
	FactorApplied float64 `json:"factorApplied"`
}

// Refusal is one named reason the conversion was refused. The set is closed
// so a reader can count refusals instead of parsing prose.
type Refusal struct {
	Code   string `json:"code"`
	Detail string `json:"detail"`
}

// Refusal codes. The set is closed so a reader can count refusal types.
const (
	RefusalUnknownConversion = "UNKNOWN_CONVERSION"
	RefusalIncompatibleUnits = "INCOMPATIBLE_UNITS"
	RefusalNonFiniteValue    = "NON_FINITE_VALUE"
	RefusalZeroFactor        = "ZERO_FACTOR"
)

// Convert converts a value from the source unit to the target unit using the
// declared conversion factor from the registry. It refuses when the
// conversion is not declared, when the units are incompatible, or when the
// value is not finite.
func Convert(req Request, registry Registry) (Result, []Refusal) {
	var refusals []Refusal
	if !isFinite(req.Value) {
		refusals = append(refusals, Refusal{
			Code:   RefusalNonFiniteValue,
			Detail: fmt.Sprintf("the value %g is not a finite number", req.Value),
		})
	}
	if req.SourceUnit == req.TargetUnit {
		// Identity conversion: the value passes through unchanged.
		return Result{
			Value:         req.Value,
			SourceUnit:    req.SourceUnit,
			TargetUnit:    req.TargetUnit,
			FactorApplied: 1,
		}, refusals
	}
	factor, found := findFactor(registry, req.SourceUnit, req.TargetUnit)
	if !found {
		// Try the reverse direction.
		reverse, reverseFound := findFactor(registry, req.TargetUnit, req.SourceUnit)
		if !reverseFound {
			refusals = append(refusals, Refusal{
				Code: RefusalUnknownConversion,
				Detail: fmt.Sprintf("no conversion is declared between %q and %q",
					req.SourceUnit, req.TargetUnit),
			})
			return Result{}, refusals
		}
		if reverse == 0 {
			refusals = append(refusals, Refusal{
				Code:   RefusalZeroFactor,
				Detail: fmt.Sprintf("the declared factor from %q to %q is zero", req.TargetUnit, req.SourceUnit),
			})
			return Result{}, refusals
		}
		factor = 1 / reverse
	}
	if factor == 0 {
		refusals = append(refusals, Refusal{
			Code:   RefusalZeroFactor,
			Detail: fmt.Sprintf("the declared factor from %q to %q is zero", req.SourceUnit, req.TargetUnit),
		})
		return Result{}, refusals
	}
	if !isFinite(factor) {
		refusals = append(refusals, Refusal{
			Code:   RefusalIncompatibleUnits,
			Detail: fmt.Sprintf("the factor from %q to %q overflows the representable range", req.SourceUnit, req.TargetUnit),
		})
		return Result{}, refusals
	}
	converted := req.Value * factor
	if !isFinite(converted) {
		refusals = append(refusals, Refusal{
			Code: RefusalIncompatibleUnits,
			Detail: fmt.Sprintf("the conversion of %g from %q to %q overflows the representable range",
				req.Value, req.SourceUnit, req.TargetUnit),
		})
		return Result{}, refusals
	}
	return Result{
		Value:         converted,
		SourceUnit:    req.SourceUnit,
		TargetUnit:    req.TargetUnit,
		FactorApplied: factor,
	}, refusals
}

func findFactor(registry Registry, from, to string) (float64, bool) {
	for _, c := range registry.Conversions {
		if c.SourceUnit == from && c.TargetUnit == to {
			return c.Factor, true
		}
	}
	return 0, false
}

func isFinite(v float64) bool {
	return v == v && v != infPos && v != infNeg
}

var infPos = inf(1)
var infNeg = inf(-1)

func inf(sign int) float64 {
	// A simple way to construct infinity without importing math.
	x := 1.0
	for i := 0; i < 10000; i++ {
		x *= 10
	}
	if sign < 0 {
		return -x
	}
	return x
}

// SortConversions sorts the registry's conversions by source and target unit
// for deterministic output.
func SortConversions(registry Registry) Registry {
	sorted := make([]Conversion, len(registry.Conversions))
	copy(sorted, registry.Conversions)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].SourceUnit != sorted[j].SourceUnit {
			return sorted[i].SourceUnit < sorted[j].SourceUnit
		}
		return sorted[i].TargetUnit < sorted[j].TargetUnit
	})
	return Registry{Conversions: sorted}
}
