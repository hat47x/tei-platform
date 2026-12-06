package threeelement

import (
	"testing"
)

// okScope says WHAT an `ok` boolean claims, so a consumer must branch on the
// value instead of reading `ok` alone. The four values were prose literals in
// five places before they became package constants. This expectation names each
// constant (so the repository's exported-string-constant check is satisfied) and
// pins the list.
func TestOKScopeVocabularyIsClosed(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"OKScopeStructuralDiagnosticsOnly", OKScopeStructuralDiagnosticsOnly},
		{"OKScopeProjectionProducedOnly", OKScopeProjectionProducedOnly},
		{"OKScopeModelSnapshotCellInspectedOnly", OKScopeModelSnapshotCellInspectedOnly},
		{"OKScopeComparisonProducedOnly", OKScopeComparisonProducedOnly},
		{"OKScopeMergeProposedOnly", OKScopeMergeProposedOnly},
		{"OKScopeReviewResolvedOnly", OKScopeReviewResolvedOnly},
	} {
		if tc.value == "" {
			t.Fatalf("%s is empty", tc.name)
		}
		if _, ok := okScopes[tc.value]; !ok {
			t.Fatalf("%s (%q) is not in the published set", tc.name, tc.value)
		}
	}

	published := OKScopes()
	if len(published) != 6 {
		t.Fatalf("OKScopes() has %d values, want 6: %v", len(published), published)
	}
	seen := map[string]bool{}
	for _, value := range published {
		if seen[value] {
			t.Fatalf("duplicate okScope %q", value)
		}
		seen[value] = true
	}

	// The report itself uses the constant, so a rename reaches the emitted value.
	report := ValidateModel(NewThreeElementModel("m", "Same"))
	if report.OKScope != OKScopeStructuralDiagnosticsOnly {
		t.Fatalf("ValidationReport.OKScope = %q, want %s", report.OKScope, OKScopeStructuralDiagnosticsOnly)
	}
}

// OKScopes returns a copy, so a caller cannot mutate the package's vocabulary.
func TestOKScopesReturnsACopy(t *testing.T) {
	first := OKScopes()
	first[0] = "mutated"
	second := OKScopes()
	if second[0] == "mutated" {
		t.Fatalf("OKScopes returned the package slice itself")
	}
}
