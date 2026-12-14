package semanticevidence

// Semantic evaluation Evidence is the record that says one meaning was
// evaluated: which semantic set, which constraint, which subject, which
// evaluator, and what the evaluator answered. It carried no tests, so its
// integrity rules were held only by whatever consumer happened to notice.
//
// The rules pinned here are the ones the code states:
//
//   - Decode refuses unknown fields, trailing content, and a bad fingerprint;
//   - normalize refuses a wrong schema, a non-exact sha256 fingerprint, an
//     empty required field, an unknown status, and an empty diagnostic;
//   - diagnostics are sorted so two records that state the same findings
//     fingerprint the same, whatever order they were written in;
//   - Prepare and Verify agree: a prepared record verifies, and an edited
//     record does not.
//
// The last one matters most: evidence exists to be checked later by someone who
// was not there when it was written. If an edit after the fact still verified,
// the record would say "accept this meaning" without binding the meaning it
// described.

import (
	"strings"
	"testing"

	"tei/internal/subject"
)

// fingerprint is an exact sha256 the validator accepts.
func fingerprint(fill string) string {
	return "sha256:" + strings.Repeat(fill, 64)
}

// validEvidence is one record that passes every rule.
func validEvidence() Evidence {
	return Evidence{
		Schema:                         Schema,
		SemanticSetFingerprint:         fingerprint("a"),
		ConstraintExtension:            "constraint.extension",
		ConstraintID:                   "constraint.one",
		Subject:                        subject.Subject{Kind: "order", ID: "order-1"},
		ValidatorRef:                   "validator.one",
		EvaluatorInterface:             "evaluator.interface",
		EvaluatorContractFingerprint:   fingerprint("b"),
		EvaluatorConformanceProfile:    "profile.one",
		EvaluatorProviderExtension:     "provider.extension",
		EvaluatorImplementationID:      "implementation.one",
		EvaluatorArtifactDigest:        fingerprint("c"),
		ConformanceEvidenceFingerprint: fingerprint("d"),
		InputFingerprint:               fingerprint("e"),
		Status:                         Pass,
	}
}

// A prepared record carries a fingerprint that verifies.
func TestPrepareProducesAVerifyingRecord(t *testing.T) {
	value, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if value.EvidenceFingerprint == "" {
		t.Fatal("Prepare left the record without a fingerprint")
	}
	if _, err := Verify(value); err != nil {
		t.Fatalf("a prepared record did not verify: %v", err)
	}
}

// The fingerprint binds the content: an edit after Prepare stops verifying.
func TestVerifyRefusesARecordEditedAfterPrepare(t *testing.T) {
	value, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	value.ConstraintID = "constraint.other"
	if _, err := Verify(value); err == nil {
		t.Fatal("a record whose constraint was edited still verified")
	}
}

// The status is part of the meaning: a flipped answer stops verifying.
func TestVerifyRefusesARecordWhoseAnswerWasFlipped(t *testing.T) {
	value, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	value.Status = Fail
	if _, err := Verify(value); err == nil {
		t.Fatal("a record whose status was flipped still verified")
	}
}

// A recorded fingerprint that is not an exact sha256 is refused, even if it is
// otherwise well formed.
func TestVerifyRefusesANonExactFingerprint(t *testing.T) {
	value, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	for _, bad := range []string{"sha256:short", "", "md5:" + strings.Repeat("a", 64), strings.Repeat("a", 64)} {
		value.EvidenceFingerprint = bad
		if _, err := Verify(value); err == nil {
			t.Fatalf("Verify accepted the fingerprint %q, which is not an exact sha256", bad)
		}
	}
}

// A schema this record does not implement is refused.
func TestNormalizeRefusesAnotherSchema(t *testing.T) {
	value := validEvidence()
	value.Schema = "tei.reference.semantic-evaluation-evidence/v1"
	if _, err := Prepare(value); err == nil {
		t.Fatal("a record in another schema was prepared")
	}
}

// Every required field must be present: an empty one is refused.
func TestNormalizeRefusesAnEmptyRequiredField(t *testing.T) {
	for name, clear := range map[string]func(*Evidence){
		"constraintExtension":         func(e *Evidence) { e.ConstraintExtension = "" },
		"constraintId":                func(e *Evidence) { e.ConstraintID = "" },
		"subject.kind":                func(e *Evidence) { e.Subject.Kind = "" },
		"subject.id":                  func(e *Evidence) { e.Subject.ID = "" },
		"validatorRef":                func(e *Evidence) { e.ValidatorRef = "" },
		"evaluatorInterface":          func(e *Evidence) { e.EvaluatorInterface = "" },
		"evaluatorConformanceProfile": func(e *Evidence) { e.EvaluatorConformanceProfile = "" },
		"evaluatorProviderExtension":  func(e *Evidence) { e.EvaluatorProviderExtension = "" },
		"evaluatorImplementationId":   func(e *Evidence) { e.EvaluatorImplementationID = "" },
	} {
		value := validEvidence()
		clear(&value)
		if _, err := Prepare(value); err == nil {
			t.Fatalf("an empty %s was accepted", name)
		}
	}
}

// Each of the five fingerprints must be an exact sha256.
func TestNormalizeRefusesANonExactComponentFingerprint(t *testing.T) {
	for name, corrupt := range map[string]func(*Evidence){
		"semanticSetFingerprint":         func(e *Evidence) { e.SemanticSetFingerprint = "sha256:nope" },
		"evaluatorContractFingerprint":   func(e *Evidence) { e.EvaluatorContractFingerprint = "" },
		"evaluatorArtifactDigest":        func(e *Evidence) { e.EvaluatorArtifactDigest = "sha256:ABC" },
		"conformanceEvidenceFingerprint": func(e *Evidence) { e.ConformanceEvidenceFingerprint = strings.Repeat("a", 64) },
		"inputFingerprint":               func(e *Evidence) { e.InputFingerprint = "sha256:" + strings.Repeat("G", 64) },
	} {
		value := validEvidence()
		corrupt(&value)
		if _, err := Prepare(value); err == nil {
			t.Fatalf("a non-exact %s was accepted", name)
		}
	}
}

// "pass / fail / unknown" is the whole answer vocabulary: anything else is a
// different statement, not a near one.
func TestNormalizeRefusesAnUnknownStatus(t *testing.T) {
	for _, status := range []Status{"", "PASS", "passed", "not-applicable"} {
		value := validEvidence()
		value.Status = status
		if _, err := Prepare(value); err == nil {
			t.Fatalf("the status %q was accepted", status)
		}
	}
}

// The three stated answers are accepted.
func TestNormalizeAcceptsTheThreeAnswers(t *testing.T) {
	for _, status := range []Status{Pass, Fail, Unknown} {
		value := validEvidence()
		value.Status = status
		if _, err := Prepare(value); err != nil {
			t.Fatalf("Prepare(%q): %v", status, err)
		}
	}
}

// A diagnostic with an empty code or message says nothing a reader can act on.
func TestNormalizeRefusesAnEmptyDiagnostic(t *testing.T) {
	value := validEvidence()
	value.Diagnostics = []Diagnostic{{Code: "", Message: "why"}, {Code: "code", Message: ""}}
	if _, err := Prepare(value); err == nil {
		t.Fatal("an empty diagnostic code or message was accepted")
	}
}

// Diagnostics are sorted, so two records stating the same findings in a
// different written order are the same record.
func TestNormalizeSortsDiagnosticsSoOrderDoesNotChangeTheRecord(t *testing.T) {
	first := validEvidence()
	first.Status = Fail
	first.Diagnostics = []Diagnostic{{Code: "b", Message: "second"}, {Code: "a", Message: "first"}}

	second := validEvidence()
	second.Status = Fail
	second.Diagnostics = []Diagnostic{{Code: "a", Message: "first"}, {Code: "b", Message: "second"}}

	preparedFirst, err := Prepare(first)
	if err != nil {
		t.Fatalf("Prepare(first): %v", err)
	}
	preparedSecond, err := Prepare(second)
	if err != nil {
		t.Fatalf("Prepare(second): %v", err)
	}
	if preparedFirst.EvidenceFingerprint != preparedSecond.EvidenceFingerprint {
		t.Fatalf("the same findings in another order fingerprinted differently: %s vs %s",
			preparedFirst.EvidenceFingerprint, preparedSecond.EvidenceFingerprint)
	}
}

// Decode refuses trailing content: one record per document.
func TestDecodeRefusesTrailingContent(t *testing.T) {
	prepared, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	raw, err := CanonicalBytes(prepared)
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	if _, err := Decode(append(raw, []byte("{}")...)); err == nil {
		t.Fatal("a document with trailing content was decoded")
	}
}

// Decode refuses an unknown field: a field the schema does not define would
// otherwise be dropped silently, and the record would claim less than it says.
func TestDecodeRefusesAnUnknownField(t *testing.T) {
	prepared, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	raw, err := CanonicalBytes(prepared)
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	edited := strings.Replace(string(raw), "{", `{"unexpected":true,`, 1)
	if _, err := Decode([]byte(edited)); err == nil {
		t.Fatal("a document with an unknown field was decoded")
	}
}

// A canonical record decodes back to a verifying record: the round trip is lossless.
func TestCanonicalBytesRoundTrips(t *testing.T) {
	prepared, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	raw, err := CanonicalBytes(prepared)
	if err != nil {
		t.Fatalf("CanonicalBytes: %v", err)
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if decoded.EvidenceFingerprint != prepared.EvidenceFingerprint {
		t.Fatalf("the round trip changed the fingerprint: %s vs %s",
			decoded.EvidenceFingerprint, prepared.EvidenceFingerprint)
	}
}

// CanonicalBytes refuses an unverified record: it must not write evidence that
// would not verify.
func TestCanonicalBytesRefusesAnUnverifiedRecord(t *testing.T) {
	value, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	value.InputFingerprint = fingerprint("f")
	if _, err := CanonicalBytes(value); err == nil {
		t.Fatal("CanonicalBytes wrote a record that does not verify")
	}
}

// Whitespace around values is trimmed, so the same meaning written with padding
// is the same record.
func TestPrepareTrimsSurroundingWhitespace(t *testing.T) {
	plain, err := Prepare(validEvidence())
	if err != nil {
		t.Fatalf("Prepare(plain): %v", err)
	}

	padded := validEvidence()
	padded.ConstraintID = "  constraint.one  "
	padded.Subject.Kind = " order "
	padded.ValidatorRef = "validator.one\n"
	prepared, err := Prepare(padded)
	if err != nil {
		t.Fatalf("Prepare(padded): %v", err)
	}
	if prepared.EvidenceFingerprint != plain.EvidenceFingerprint {
		t.Fatalf("whitespace changed the record's fingerprint")
	}
}
