package unitconversion

import (
	"math"
	"testing"
)

// The declared registry carries hand-computed conversion factors.
func testRegistry() Registry {
	return Registry{
		Conversions: []Conversion{
			{SourceUnit: "mm", TargetUnit: "m", Factor: 0.001},
			{SourceUnit: "m", TargetUnit: "mm", Factor: 1000},
			{SourceUnit: "km", TargetUnit: "m", Factor: 1000},
			{SourceUnit: "kg", TargetUnit: "g", Factor: 1000},
		},
	}
}

// Hand-computed: 1000 mm = 1 m (factor 0.001).
func TestMillimetreToMetre(t *testing.T) {
	result, refusals := Convert(
		Request{Value: 1000, SourceUnit: "mm", TargetUnit: "m"},
		testRegistry(),
	)
	if len(refusals) != 0 {
		t.Fatalf("refusals = %v, want none", refusals)
	}
	if math.Abs(result.Value-1.0) > 1e-9 {
		t.Fatalf("value = %g, want 1.0", result.Value)
	}
	if result.SourceUnit != "mm" || result.TargetUnit != "m" {
		t.Fatalf("units = %q → %q, want mm → m", result.SourceUnit, result.TargetUnit)
	}
	if result.FactorApplied != 0.001 {
		t.Fatalf("factor = %g, want 0.001", result.FactorApplied)
	}
}

// Hand-computed: 2.5 km = 2500 m (factor 1000).
func TestKilometreToMetre(t *testing.T) {
	result, refusals := Convert(
		Request{Value: 2.5, SourceUnit: "km", TargetUnit: "m"},
		testRegistry(),
	)
	if len(refusals) != 0 {
		t.Fatalf("refusals = %v, want none", refusals)
	}
	if math.Abs(result.Value-2500) > 1e-9 {
		t.Fatalf("value = %g, want 2500", result.Value)
	}
}

// The reverse direction: 1 m = 1000 mm (factor 1000). The reverse factor is
// computed from the declared forward factor, not declared separately.
func TestReverseDirection(t *testing.T) {
	result, refusals := Convert(
		Request{Value: 1, SourceUnit: "m", TargetUnit: "mm"},
		testRegistry(),
	)
	if len(refusals) != 0 {
		t.Fatalf("refusals = %v, want none", refusals)
	}
	if math.Abs(result.Value-1000) > 1e-9 {
		t.Fatalf("value = %g, want 1000", result.Value)
	}
}

// The identity conversion passes through unchanged: 5 kg = 5 kg.
func TestIdentityConversion(t *testing.T) {
	result, refusals := Convert(
		Request{Value: 5, SourceUnit: "kg", TargetUnit: "kg"},
		testRegistry(),
	)
	if len(refusals) != 0 {
		t.Fatalf("refusals = %v, want none", refusals)
	}
	if result.Value != 5 {
		t.Fatalf("value = %g, want 5 (identity)", result.Value)
	}
}

// A conversion between units that are not in the registry is refused, not
// computed. mm → kg is a length-to-mass conversion, which is physically
// meaningless.
func TestIncompatibleUnitsAreRefused(t *testing.T) {
	_, refusals := Convert(
		Request{Value: 1000, SourceUnit: "mm", TargetUnit: "kg"},
		testRegistry(),
	)
	if len(refusals) == 0 {
		t.Fatal("an undeclared conversion must be refused, not computed")
	}
	if refusals[0].Code != RefusalUnknownConversion {
		t.Fatalf("code = %q, want %q", refusals[0].Code, RefusalUnknownConversion)
	}
}

// A NaN value is refused, not computed.
func TestNonFiniteValueIsRefused(t *testing.T) {
	_, refusals := Convert(
		Request{Value: math.NaN(), SourceUnit: "mm", TargetUnit: "m"},
		testRegistry(),
	)
	if len(refusals) == 0 {
		t.Fatal("a NaN value must be refused, not computed")
	}
	if refusals[0].Code != RefusalNonFiniteValue {
		t.Fatalf("code = %q, want %q", refusals[0].Code, RefusalNonFiniteValue)
	}
}

// A zero factor would produce infinity or NaN: it is refused.
func TestZeroFactorIsRefused(t *testing.T) {
	registry := Registry{
		Conversions: []Conversion{
			{SourceUnit: "a", TargetUnit: "b", Factor: 0},
		},
	}
	_, refusals := Convert(
		Request{Value: 1, SourceUnit: "a", TargetUnit: "b"},
		registry,
	)
	if len(refusals) == 0 {
		t.Fatal("a zero factor must be refused, not computed")
	}
	if refusals[0].Code != RefusalZeroFactor {
		t.Fatalf("code = %q, want %q", refusals[0].Code, RefusalZeroFactor)
	}
}
