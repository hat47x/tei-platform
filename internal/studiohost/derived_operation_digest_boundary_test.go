package studiohost

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/semantic/capabilityinvoke"
)

// These expectations are written from the REVIEW B6 rule (#8365): the Operation
// Surface is used for IDENTIFICATION and DISPLAY only. Execution permission is
// decided by the allowlist, the composed execution service, binding resolution,
// the guards, and Grant - never by the surface, and never by a successful digest
// read. The refusal reasons stay distinguishable, and a read that succeeds does
// not change what a write entrance accepts.

// recordingDigestService is both entrances' stand-in: it records which capability
// a digest read asked for and how many executions it was asked to run.
type recordingDigestService struct {
	digest      string
	readErr     error
	reads       int
	readBinding core.CanonicalID
	executions  int
	executed    core.CanonicalID
}

func (s *recordingDigestService) StoredDigest(_ context.Context, capability core.CanonicalID, _ string) (string, error) {
	s.reads++
	s.readBinding = capability
	if s.readErr != nil {
		return "", s.readErr
	}
	return s.digest, nil
}

func (s *recordingDigestService) Invoke(_ context.Context, _ core.CanonicalID, capability core.CanonicalID, _ map[string]any) (capabilityinvoke.BusinessResult, error) {
	s.executions++
	s.executed = capability
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "created",
	}, nil
}

// TestTheDigestReadIsNotAuthority fixes that a successful digest read does not
// widen what the write entrance accepts, and that the refusal reasons of both
// entrances stay distinguishable.
func TestTheDigestReadIsNotAuthority(t *testing.T) {
	t.Run("no write service answers the digest unserviceable", func(t *testing.T) {
		host, err := NewReadOnly([]string{standardCRDWorkspace(t)})
		if err != nil {
			t.Fatal(err)
		}
		response := host.StoredDerivedDigest("workspace-1", "ledger", "ledger.create.sales.order", "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "DIGEST_UNSERVICEABLE" {
			t.Fatalf("a host without a write service answered a digest: %+v", response)
		}
	})

	t.Run("a service without the read half answers unserviceable", func(t *testing.T) {
		host := hostWithExecution(t, &recordingExecution{})
		response := host.StoredDerivedDigest("workspace-1", "ledger", "ledger.create.sales.order", "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "DIGEST_UNSERVICEABLE" {
			t.Fatalf("a service with no digest reader answered a digest: %+v", response)
		}
	})

	t.Run("the read goes through the derivation gate", func(t *testing.T) {
		service := &recordingDigestService{digest: "sha256:abc"}
		host := hostWithExecution(t, service)

		// A read for an operation the surface did not derive is refused for
		// identification, and the resolver is never asked.
		response := host.StoredDerivedDigest("workspace-1", "ledger", "ledger.create.sales.unknown", "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "OPERATION_NOT_DERIVED" {
			t.Fatalf("a non-derived read was answered: %+v", response)
		}
		if service.reads != 0 {
			t.Fatalf("the resolver was asked %d time(s) although the operation is not derived", service.reads)
		}

		// The same read for a derived, bound operation succeeds and names the
		// binding the derivation selected.
		response = host.StoredDerivedDigest("workspace-1", "ledger", "ledger.create.sales.order", "1")
		if !response.OK || response.Value == nil || response.Value.Digest != "sha256:abc" {
			t.Fatalf("a derived read was refused: %+v", response)
		}
		if response.Value.Binding != string(service.readBinding) {
			t.Fatalf("the read asked for %q but the answer names %q", service.readBinding, response.Value.Binding)
		}
	})

	t.Run("an unbound write is refused as unbound by the read too", func(t *testing.T) {
		// The reference workspace derives writes but binds none of them.
		host, err := NewReadOnly([]string{referenceWorkspace(t)})
		if err != nil {
			t.Fatal(err)
		}
		service := &recordingDigestService{digest: "sha256:abc"}
		host.Execution = service
		response := host.StoredDerivedDigest("workspace-1", "order_entry", "order_entry.create.sales.order", "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "OPERATION_UNBOUND" {
			t.Fatalf("an unbound write was answered by the read entrance: %+v", response)
		}
		if service.reads != 0 {
			t.Fatalf("the resolver was asked %d time(s) although the operation is unbound", service.reads)
		}
	})

	t.Run("a successful read does not change the write entrance's refusals", func(t *testing.T) {
		service := &recordingDigestService{digest: "sha256:abc"}
		host := hostWithExecution(t, service)

		// Read, then attempt a write the surface does not derive: it is still
		// refused for identification, and no execution is attempted.
		read := host.StoredDerivedDigest("workspace-1", "ledger", "ledger.create.sales.order", "1")
		if !read.OK {
			t.Fatalf("the read was refused before the test could compare: %+v", read)
		}
		run := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.unknown", map[string]any{"sales.order.order_id": "1"})
		if run.OK || run.Failure == nil || run.Failure.Code != "OPERATION_NOT_DERIVED" {
			t.Fatalf("a non-derived write was accepted after a successful read: %+v", run)
		}
		if service.executions != 0 {
			t.Fatalf("the write service was asked to execute %d time(s) for a non-derived operation", service.executions)
		}

		// A read never becomes an execution by itself.
		if service.executions != 0 {
			t.Fatalf("a digest read was counted as an execution")
		}
	})

	t.Run("the write entrance refuses a read for what it is", func(t *testing.T) {
		service := &recordingDigestService{digest: "sha256:abc"}
		host := hostWithExecution(t, service)
		run := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.read.sales.order", nil)
		if run.OK || run.Failure == nil || run.Failure.Code != "OPERATION_NOT_WRITE" {
			t.Fatalf("a read was answered by the write entrance: %+v", run)
		}
	})
}
