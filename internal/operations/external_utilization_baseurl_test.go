package operations

import "strings"

import "testing"

// TestExternalUtilizationStatesNoServerAsAbsent pins that the base-url gap does
// not claim the document declares servers when it declares none.
//
// The retained EKI snapshot declares no `servers` block at all, yet the
// projection's default wording said "the document declares servers". A reader
// who saw that would go looking for a list that is not there; a projection that
// describes a document must describe the document it actually read.
func TestExternalUtilizationStatesNoServerAsAbsent(t *testing.T) {
	contract := readEKIContract(t)
	surface := DeriveExternalUtilizationSurface(contract)

	if len(surface.Document.Servers) != 0 {
		t.Skip("this test pins the absence case; the fixture declares servers")
	}

	for _, operation := range surface.Operations {
		for _, requirement := range operation.Requirements {
			if requirement.Kind != "base-url" {
				continue
			}
			// The absence wording must not assert a list that is not there.
			if strings.Contains(requirement.Detail, "declares servers") {
				t.Fatalf("%s %s claims the document declares servers although it declares none: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !strings.Contains(requirement.Detail, "no base URL") &&
				!strings.Contains(requirement.Detail, "states no base URL") {
				t.Fatalf("%s %s does not say the document states no base URL: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !requirement.Blocking {
				t.Fatalf("%s %s: a missing base URL blocks a call", operation.Method, operation.Path)
			}
		}
	}
}

// TestExternalUtilizationQuotesTheServersItFound pins the other side: when a
// document does declare servers, the gap quotes them and says a list is not a
// selection. The two cases must read differently, or a reader cannot tell
// "nothing declared" from "several declared, none chosen".
func TestExternalUtilizationQuotesTheServersItFound(t *testing.T) {
	contract := readEKIContract(t)
	contract.Document.Servers = []string{"https://api.example.test", "https://api2.example.test"}
	surface := DeriveExternalUtilizationSurface(contract)

	for _, operation := range surface.Operations {
		for _, requirement := range operation.Requirements {
			if requirement.Kind != "base-url" {
				continue
			}
			if !strings.Contains(requirement.Detail, "https://api.example.test") {
				t.Fatalf("%s %s does not quote the declared server: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
			if !strings.Contains(requirement.Detail, "not a selected base URL") {
				t.Fatalf("%s %s does not say a server list is not a selection: %q",
					operation.Method, operation.Path, requirement.Detail)
			}
		}
	}
}
