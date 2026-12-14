package jobflow

import (
	"testing"

	"tei/internal/externalcall"
	"tei/internal/failure"
)

// TestRetryAndEffectVocabularyIsSharedWithExternalCall pins the vocabulary
// #8808's external-call package and this reference runner use for the same
// situation: an external effect that is not known to have happened, and a
// caller that must look the result up before retrying.
//
// The compile-time assertion is the part a string comparison cannot give:
// externalcall.Retry.Policy must be the same failure.RetryPolicy type this
// runner's observation records, not a look-alike string.
func TestRetryAndEffectVocabularyIsSharedWithExternalCall(t *testing.T) {
	var _ failure.RetryPolicy = externalcall.Retry{}.Policy

	observation := EKIObservation{
		SchemaVersion:                 EKIObservationSchemaVersion,
		ExternalEffect:                "unknown",
		RetryPolicy:                   string(failure.LookupFirst),
		AcceptancePromotedToExecution: false,
	}
	if observation.ExternalEffect != "unknown" {
		t.Fatalf("jobflow records externalEffect %q; #8808 records %q for the same unknown effect", observation.ExternalEffect, "unknown")
	}
	if observation.RetryPolicy != string(failure.LookupFirst) {
		t.Fatalf("jobflow records retryPolicy %q, want the shared %q", observation.RetryPolicy, failure.LookupFirst)
	}
	if failure.LookupFirst != "lookup_first" {
		t.Fatalf("the shared vocabulary changed: failure.LookupFirst=%q", failure.LookupFirst)
	}
	if failure.Retryable != "retryable" || failure.NotRetryable != "not_retryable" {
		t.Fatalf("unexpected retry vocabulary: %q %q", failure.Retryable, failure.NotRetryable)
	}
	if observation.AcceptancePromotedToExecution {
		t.Fatal("an admission was promoted to an execution in the shared vocabulary check")
	}
}
