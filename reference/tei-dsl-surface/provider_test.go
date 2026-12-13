package dslsurface_test

import (
	"encoding/json"
	"errors"
	"testing"

	"tei/internal/semantic"
	languagereference "tei/reference/dsl-language-plugin"
	dsl "tei/reference/tei-dsl-surface"
)

func parseCandidate(source string) (semantic.Namespace, error) {
	forms, err := dsl.Read([]byte(source))
	if err != nil {
		return semantic.Namespace{}, err
	}
	w, err := dsl.Lower(forms)
	if err != nil {
		return semantic.Namespace{}, err
	}
	return w.Namespace, nil
}

func pin() languagereference.Selection {
	// The fingerprints are candidate labels for the reference, not a product
	// contract digest: this test exercises selection, not pin issuance.
	return languagereference.Selection{
		LanguageID:                "tei.dsl-surface",
		ContractVersion:           "v0",
		ContractFingerprint:       "candidate-contract-v0",
		ImplementationID:          "local-reference",
		ImplementationFingerprint: "candidate-implementation-v0",
	}
}

// The surface must be reachable through the existing Language provider
// boundary (reference/dsl-language-plugin), not through a new registry. The
// returned value is an unaccepted candidate in both paths.
func TestSurfaceIsSelectedThroughTheExistingLanguageProviderBoundary(t *testing.T) {
	source := `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive
`
	direct, err := parseCandidate(source)
	if err != nil {
		t.Fatalf("direct: %v", err)
	}

	providers := []languagereference.Provider[semantic.Namespace]{
		{Selection: pin(), Parse: parseCandidate},
	}
	selected, err := languagereference.ParseSelected(pin(), providers, source)
	if err != nil {
		t.Fatalf("ParseSelected: %v", err)
	}
	a, _ := json.Marshal(direct)
	b, _ := json.Marshal(selected)
	if string(a) != string(b) {
		t.Fatalf("selected candidate differs from the direct lowering:\n%s\n%s", a, b)
	}
}

func TestProviderBoundaryRefusesAnUnexpectedPin(t *testing.T) {
	providers := []languagereference.Provider[semantic.Namespace]{
		{Selection: pin(), Parse: parseCandidate},
	}
	wrong := pin()
	wrong.ContractVersion = "v1"
	if _, err := languagereference.ParseSelected(wrong, providers, "namespace sales\n"); !errors.Is(err, languagereference.ErrProviderMissing) {
		t.Fatalf("err = %v", err)
	}
}

func TestProviderBoundaryRefusesDuplicateProviders(t *testing.T) {
	providers := []languagereference.Provider[semantic.Namespace]{
		{Selection: pin(), Parse: parseCandidate},
		{Selection: pin(), Parse: parseCandidate},
	}
	if _, err := languagereference.ParseSelected(pin(), providers, "namespace sales\n"); !errors.Is(err, languagereference.ErrProviderAmbiguous) {
		t.Fatalf("err = %v", err)
	}
}
