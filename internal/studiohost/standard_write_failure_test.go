package studiohost

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/core"
	postgresdialect "tei/internal/database/sqlgen/postgres"
	"tei/internal/semantic/capabilityinvoke"
)

func classified23514() error {
	return fmt.Errorf("write failed: %w", postgresdialect.FailureOf(&pgconn.PgError{Code: "23514", Message: "check"}))
}

func TestExecutionFailureUsesTheProvenStandardContract(t *testing.T) {
	got := executionFailureFor(classified23514(), true)
	if got.Code != derivedOperationExecutionFailureCode || got.Stage != "derived-operation" ||
		got.Kind != "business_rejection" || got.Retryable != "not_retryable" || got.EffectUnknown {
		t.Fatalf("proven standard failure = %+v, want DERIVED_OPERATION_EXECUTION_FAILED/business_rejection/not_retryable/effect known", *got)
	}
	unproven := executionFailureFor(classified23514(), false)
	if unproven.Kind != "technical_failure" || unproven.Retryable != "lookup_first" || !unproven.EffectUnknown {
		t.Fatalf("unproven failure = %+v, want technical_failure/lookup_first/effect unknown", *unproven)
	}
}

func TestAProvenButUnclassifiedErrorStaysUnknown(t *testing.T) {
	got := executionFailureFor(errors.New("connection reset after commit"), true)
	if got.Kind != "technical_failure" || got.Retryable != "lookup_first" || !got.EffectUnknown {
		t.Fatalf("unclassified proven failure = %+v, want technical_failure/lookup_first/effect unknown", *got)
	}
}

type writingRefusal struct {
	err    error
	writes int
}

func (s *writingRefusal) Invoke(context.Context, core.CanonicalID, core.CanonicalID, map[string]any) (capabilityinvoke.BusinessResult, error) {
	s.writes++
	return capabilityinvoke.BusinessResult{}, s.err
}

func TestAnUnprovenServiceDoesNotLendItsClassifiedError(t *testing.T) {
	service := &writingRefusal{err: classified23514()}
	host := hostWithValidationExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
	if r.OK || r.Failure == nil {
		t.Fatalf("the service failure was not reported: %+v", r)
	}
	if r.Failure.Kind != "technical_failure" || r.Failure.Retryable != "lookup_first" || !r.Failure.EffectUnknown {
		t.Fatalf("unproven service failure = %+v, want technical_failure/lookup_first/effect unknown", *r.Failure)
	}
	if service.writes != 1 {
		t.Fatalf("the wrapped service was invoked %d times, want 1", service.writes)
	}
}

type embeddingWritingWrapper struct {
	DriverExecutionService
	err    error
	writes int
}

func (s *embeddingWritingWrapper) Invoke(context.Context, core.CanonicalID, core.CanonicalID, map[string]any) (capabilityinvoke.BusinessResult, error) {
	s.writes++
	return capabilityinvoke.BusinessResult{}, s.err
}

// Embedding the proven service must not hand the wrapper the proof: the wrapper
// replaced Invoke, so its error may follow rows it wrote before returning.
func TestAnEmbeddingWrapperDoesNotInheritTheProof(t *testing.T) {
	service := &embeddingWritingWrapper{
		DriverExecutionService: DriverExecutionService{StandardWriteProvenance: StandardWriteProof},
		err:                    classified23514(),
	}
	host := hostWithValidationExecution(t, service)
	r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order",
		map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
	if r.OK || r.Failure == nil {
		t.Fatalf("the wrapped service failure was not reported: %+v", r)
	}
	if r.Failure.Kind != "technical_failure" || r.Failure.Retryable != "lookup_first" || !r.Failure.EffectUnknown {
		t.Fatalf("embedding wrapper failure = %+v, want technical_failure/lookup_first/effect unknown", *r.Failure)
	}
	if service.writes != 1 {
		t.Fatalf("the embedding wrapper was invoked %d times, want 1", service.writes)
	}
}
