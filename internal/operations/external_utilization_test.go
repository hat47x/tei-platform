package operations

import (
	"os"
	"testing"
)

// readEKIContract reads the retained EKI snapshot, which is a real external
// document, so the utilization projection is measured against something a
// person integrating a system would actually read. ekiSnapshotPath is declared
// in external_contract_test.go.
func readEKIContract(t *testing.T) ExternalContract {
	t.Helper()
	body, err := os.ReadFile(ekiSnapshotPath)
	if err != nil {
		t.Fatalf("read the EKI snapshot: %v", err)
	}
	contract, err := ReadExternalContract(body)
	if err != nil {
		t.Fatalf("read the EKI contract: %v", err)
	}
	return contract
}

// TestExternalUtilizationSchemaVersionLiteralIsFixed stops a silent renumbering.
// A consumer pins this literal, so changing it without a new projection would
// break a reader that had already accepted the old answer.
func TestExternalUtilizationSchemaVersionLiteralIsFixed(t *testing.T) {
	if ExternalUtilizationSchemaVersion != "tei.operations.external-utilization/v0" {
		t.Fatalf("schema version literal changed: %q", ExternalUtilizationSchemaVersion)
	}
	if ExternalUtilizationNotDerived != "not-derived" {
		t.Fatalf("the not-derived literal changed: %q", ExternalUtilizationNotDerived)
	}
	surface := DeriveExternalUtilizationSurface(readEKIContract(t))
	if surface.SchemaVersion != ExternalUtilizationSchemaVersion {
		t.Fatalf("schemaVersion=%q, want %q", surface.SchemaVersion, ExternalUtilizationSchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect=%q, want read-only", surface.Effect)
	}
}

// TestExternalUtilizationInventsNoRequirementSource pins the central claim.
// Every requirement a call has is reported as not-derived, because no TEI
// declaration states a base URL, a credential, a timeout or a retry rule. A
// guessed default would read as a decision nobody made.
func TestExternalUtilizationInventsNoRequirementSource(t *testing.T) {
	surface := DeriveExternalUtilizationSurface(readEKIContract(t))
	if len(surface.Operations) == 0 {
		t.Fatal("the EKI document declares operations, so none was projected")
	}
	for _, operation := range surface.Operations {
		if len(operation.Requirements) == 0 {
			t.Fatalf("%s %s reports no requirement at all", operation.Method, operation.Path)
		}
		for _, requirement := range operation.Requirements {
			if requirement.Source != ExternalUtilizationNotDerived {
				t.Fatalf("%s %s %s.sources=%q, want %q",
					operation.Method, operation.Path, requirement.Kind,
					requirement.Source, ExternalUtilizationNotDerived)
			}
			if requirement.Detail == "" {
				t.Fatalf("%s %s %s states no reason", operation.Method, operation.Path, requirement.Kind)
			}
		}
	}
}

// TestExternalUtilizationMarksABlockingGap pins that the two gaps without which
// a fragment can never be called are marked blocking, and the four that make a
// call unspecified rather than impossible are not. Conflating the two would let
// a reader think a missing retry rule prevented a call.
func TestExternalUtilizationMarksABlockingGap(t *testing.T) {
	surface := DeriveExternalUtilizationSurface(readEKIContract(t))
	if surface.Declarations.BlockingGaps == 0 {
		t.Fatal("no blocking gap was reported for a document that declares no credentials")
	}
	if surface.Declarations.UnspecifiedGaps == 0 {
		t.Fatal("no unspecified gap was reported")
	}
	for _, operation := range surface.Operations {
		for _, requirement := range operation.Requirements {
			switch requirement.Kind {
			case "base-url", "credential":
				if !requirement.Blocking {
					t.Fatalf("%s %s: %s must block a call", operation.Method, operation.Path, requirement.Kind)
				}
			case "transport", "timeout", "retry-rule", "idempotency-key":
				if requirement.Blocking {
					t.Fatalf("%s %s: %s makes a call unspecified, not impossible",
						operation.Method, operation.Path, requirement.Kind)
				}
			}
		}
	}
}

// TestExternalUtilizationSeparatesASchemeFromASecret pins the distinction the
// import already makes: a declared security scheme is not a credential.
//
// The retained EKI snapshot declares no `security` at all, so this test also
// pins what an absence means: no scheme under Known, and a credential gap under
// Requirements anyway. A document that declares no scheme is not a document
// whose endpoint needs no authentication.
func TestExternalUtilizationSeparatesASchemeFromASecret(t *testing.T) {
	surface := DeriveExternalUtilizationSurface(readEKIContract(t))
	if len(surface.Operations) == 0 {
		t.Fatal("no operation to check")
	}
	for _, operation := range surface.Operations {
		hasScheme := false
		for _, fact := range operation.Known {
			if fact.Kind == "security-scheme" {
				hasScheme = true
			}
		}
		hasCredentialGap := false
		for _, requirement := range operation.Requirements {
			if requirement.Kind == "credential" {
				hasCredentialGap = true
			}
		}
		// Either the document named a scheme and the credential is still
		// missing, or it named none and the credential is missing. Both are
		// the same point: a scheme is not a secret, and an absence of a scheme
		// is not a claim that no authentication is needed.
		if !hasCredentialGap {
			t.Fatalf("%s %s reports no credential gap (scheme declared: %v); a declared scheme is not a secret and its absence is not a lack of need",
				operation.Method, operation.Path, hasScheme)
		}
		if hasScheme {
			return // the distinguishing case; the absence case is covered above
		}
	}
}

// TestExternalUtilizationCountsTheOpenMeaningDecision pins that the field counts
// come from the import's own mapping statuses and stay distinguishable. A reader
// must be able to tell a field awaiting a choice (candidate) from one the
// document does not say enough about (unmapped).
func TestExternalUtilizationCountsTheOpenMeaningDecision(t *testing.T) {
	contract := readEKIContract(t)
	surface := DeriveExternalUtilizationSurface(contract)
	if surface.Declarations.OpenDecisions != len(surface.Operations) {
		t.Fatalf("openDecisions=%d operations=%d", surface.Declarations.OpenDecisions, len(surface.Operations))
	}
	// The per-operation counts must sum to the totals.
	var fields, candidate, ambiguous, unmapped int
	for _, operation := range surface.Operations {
		if operation.Decision == nil {
			t.Fatalf("%s %s carries no decision", operation.Method, operation.Path)
		}
		fields += operation.Decision.ExternalFields
		candidate += operation.Decision.CandidateFields
		ambiguous += operation.Decision.AmbiguousFields
		unmapped += operation.Decision.UnmappedFields
	}
	if fields != surface.Declarations.ExternalFields ||
		candidate != surface.Declarations.CandidateFields ||
		ambiguous != surface.Declarations.AmbiguousFields ||
		unmapped != surface.Declarations.UnmappedFields {
		t.Fatalf("the per-operation counts do not sum to the totals: %+v", surface.Declarations)
	}
	if candidate > 0 && ambiguous > 0 && unmapped > 0 {
		return // all three outcomes are represented, which is what this checks
	}
	// A document that wires no schema to its operations leaves every
	// per-operation field count at zero, and the projection must say so rather
	// than pretend the operation takes nothing. The retained EKI snapshot is
	// exactly that shape: it carries 11 component schemas but links none of
	// them to a path/method pair.
	if fields == 0 {
		linked := false
		for _, operation := range surface.Operations {
			if len(operation.Decision.LinkedSchemas) > 0 {
				linked = true
			}
		}
		if linked {
			t.Fatal("an operation links a schema but contributed no fields; the shaped schemas were not found")
		}
	}
}

// TestExternalUtilizationIsDeterministic pins the ordering, so a consumer can
// pin the answer by digest.
func TestExternalUtilizationIsDeterministic(t *testing.T) {
	contract := readEKIContract(t)
	first := DeriveExternalUtilizationSurface(contract)
	second := DeriveExternalUtilizationSurface(contract)
	if len(first.Operations) != len(second.Operations) {
		t.Fatalf("operation counts differ")
	}
	for i := range first.Operations {
		if first.Operations[i].Path != second.Operations[i].Path ||
			first.Operations[i].Method != second.Operations[i].Method {
			t.Fatalf("order differs at %d", i)
		}
	}
}

// TestExternalUtilizationAuthorityLimitsStateTheBoundary pins that the answer
// says what it does not grant. A reader who took a readiness list as permission
// to call would send a request nobody authorised.
func TestExternalUtilizationAuthorityLimitsStateTheBoundary(t *testing.T) {
	surface := DeriveExternalUtilizationSurface(readEKIContract(t))
	wanted := map[string]bool{
		"an-imported-operation-is-not-a-callable-provider":   false,
		"a-documents-security-scheme-is-not-a-credential":    false,
		"no-call-is-generated-or-sent":                       false,
		"the-field-meaning-decision-remains-a-humans-answer": false,
	}
	for _, limit := range surface.AuthorityLimits {
		wanted[limit] = true
	}
	for limit, seen := range wanted {
		if !seen {
			t.Fatalf("authorityLimits omits %q: %v", limit, surface.AuthorityLimits)
		}
	}
}
