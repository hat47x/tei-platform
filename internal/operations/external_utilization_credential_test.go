package operations

import (
	"strings"
	"testing"
)

// TestExternalUtilizationStatesNoSchemeAsAbsent pins that the credential gap does
// not claim the document names a security scheme when it names none.
//
// The retained EKI snapshot declares no `security` at all, yet the projection's
// default wording said "the document names a security scheme". A reader who saw
// that would go looking for a scheme that is not there. A projection that
// describes a document must describe the document it actually read.
func TestExternalUtilizationStatesNoSchemeAsAbsent(t *testing.T) {
	contract := readEKIContract(t)
	surface := DeriveExternalUtilizationSurface(contract)

	for _, operation := range surface.Operations {
		if len(operation.Known) != 0 && containsSecurityScheme(operation.Known) {
			t.Skip("this test pins the absence case; an operation declares a scheme")
		}
		for _, requirement := range operation.Requirements {
			if requirement.Kind != "credential" {
				continue
			}
			// The absence wording must not assert a scheme that is not there.
			if strings.Contains(requirement.Detail, "names a security scheme") {
				t.Fatalf("%s %s claims the document names a security scheme although it names none: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !strings.Contains(requirement.Detail, "no credential") &&
				!strings.Contains(requirement.Detail, "states no credential") {
				t.Fatalf("%s %s does not say the document states no credential: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			// An absence of a scheme is not a statement that none is needed.
			if !strings.Contains(requirement.Detail, "absence") {
				t.Fatalf("%s %s does not say that a scheme's absence is not a lack of need: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !requirement.Blocking {
				t.Fatalf("%s %s: a missing credential blocks a call", operation.Method, operation.Path)
			}
		}
	}
}

// TestExternalUtilizationQuotesTheSchemeItFound pins the other side: when an
// operation does declare a security scheme, the gap quotes it and still says a
// scheme is not the secret. The two cases must read differently, or a reader
// cannot tell "nothing declared" from "one declared, still no secret".
func TestExternalUtilizationQuotesTheSchemeItFound(t *testing.T) {
	contract := readEKIContract(t)
	// The retained fixture declares no security, so a scheme is put on the
	// operations here. The chain being tested is the projection's wording, not
	// the fixture's shape.
	for i := range contract.Operations {
		contract.Operations[i].Security = []string{"OAuth2", "ApiKeyAuth"}
	}
	surface := DeriveExternalUtilizationSurface(contract)

	for _, operation := range surface.Operations {
		for _, requirement := range operation.Requirements {
			if requirement.Kind != "credential" {
				continue
			}
			if !strings.Contains(requirement.Detail, "OAuth2") {
				t.Fatalf("%s %s does not quote the declared scheme: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !strings.Contains(requirement.Detail, "never the secret") {
				t.Fatalf("%s %s does not say a scheme is never the secret: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !requirement.Blocking {
				t.Fatalf("%s %s: a missing credential blocks a call even when a scheme is declared",
					operation.Method, operation.Path)
			}
		}
	}
}

// containsSecurityScheme reports whether any known fact is a security scheme.
func containsSecurityScheme(facts []ExternalUtilizationFact) bool {
	for _, fact := range facts {
		if fact.Kind == "security-scheme" {
			return true
		}
	}
	return false
}
