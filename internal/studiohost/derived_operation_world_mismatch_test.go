package studiohost

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// These expectations are written from the 12/12 addendum to issue #8364: the
// screen derives an operation from the World it loads for THIS request, while
// the execution service was composed from the World at startup. When those
// worlds differ, the old composition must not run the old contract under the
// new operation identity: the entrance refuses before any effect. The
// comparison reuses operations.WorkspaceProjectionFingerprints (the existing
// world identity), not a new generation scheme.

// identityExecution is a stand-in that states the World it was composed from and
// records whether either entrance reached it.
type identityExecution struct {
	worldFingerprint string
	ran              bool
	readCalls        int
	digest           string
}

func (s *identityExecution) Invoke(_ context.Context, _ core.CanonicalID, capability core.CanonicalID, _ map[string]any) (capabilityinvoke.BusinessResult, error) {
	s.ran = true
	return capabilityinvoke.BusinessResult{
		Capability: capability,
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "created",
	}, nil
}

func (s *identityExecution) StoredDigest(_ context.Context, _ core.CanonicalID, _ string) (string, error) {
	s.readCalls++
	if s.digest == "" {
		return "sha256:abc", nil
	}
	return s.digest, nil
}

func (s *identityExecution) ExecutionWorldFingerprint() string { return s.worldFingerprint }

func worldFingerprintOf(t *testing.T, root string) string {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load %s: %v", root, err)
	}
	fingerprint, _, err := operations.WorkspaceProjectionFingerprints(loaded.World, sourceindex.Index{})
	if err != nil {
		t.Fatalf("fingerprint %s: %v", root, err)
	}
	return fingerprint
}

// hostOverRoot builds the same Host shape the Studio startup path builds, over a
// caller-given root.
func hostOverRoot(t *testing.T, root string, service ExecutionService) *ReadOnly {
	t.Helper()
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = service
	return host
}

// TestTheEntrancesRefuseAWorldTheServiceWasNotComposedFrom fixes the refusal and
// its positive control: the same revision saves, a stale composition does not.
func TestTheEntrancesRefuseAWorldTheServiceWasNotComposedFrom(t *testing.T) {
	const operation = "ledger.create.sales.order"
	const application = "ledger"

	t.Run("the composed world is the loaded one", func(t *testing.T) {
		root := validationWorkspace(t)
		service := &identityExecution{worldFingerprint: worldFingerprintOf(t, root)}
		host := hostOverRoot(t, root, service)

		response := host.StoredDerivedDigest("workspace-1", application, operation, "1")
		if !response.OK || response.Value == nil {
			t.Fatalf("a same-revision digest read was refused: %+v", response)
		}
		if service.readCalls != 1 {
			t.Fatalf("digest reads = %d, want 1", service.readCalls)
		}
		run := host.ExecuteDerivedOperation("workspace-1", application, operation, map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
		if !run.OK || run.Value == nil {
			t.Fatalf("a same-revision save was refused: %+v", run)
		}
		if !service.ran {
			t.Fatal("a same-revision save did not reach the execution service")
		}
	})

	t.Run("a service composed from another world is refused", func(t *testing.T) {
		root := validationWorkspace(t)
		service := &identityExecution{worldFingerprint: "sha256:not-this-world"}
		host := hostOverRoot(t, root, service)

		response := host.StoredDerivedDigest("workspace-1", application, operation, "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a stale-revision digest was answered: %+v", response)
		}
		if service.readCalls != 0 {
			t.Fatalf("the digest resolver was asked %d time(s) against a stale world", service.readCalls)
		}
		run := host.ExecuteDerivedOperation("workspace-1", application, operation, map[string]any{"sales.order.order_id": "1"})
		if run.OK || run.Failure == nil || run.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a stale-revision save was answered: %+v", run)
		}
		if service.ran {
			t.Fatal("the executor was reached against a stale world")
		}
	})

	t.Run("the same root edited after composition is refused", func(t *testing.T) {
		// Copy the fixture so the edit belongs to this test. The host and the
		// service are over the same root; only the Source changes on disk.
		base := validationWorkspace(t)
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(base)); err != nil {
			t.Fatalf("copy the fixture: %v", err)
		}
		composedFingerprint := worldFingerprintOf(t, root)
		service := &identityExecution{worldFingerprint: composedFingerprint}
		host := hostOverRoot(t, root, service)

		before := host.ExecuteDerivedOperation("workspace-1", application, operation, map[string]any{"sales.order.order_id": "1", "sales.order.status": "open"})
		if !before.OK {
			t.Fatalf("a pre-edit save was refused: %+v", before)
		}
		if !service.ran {
			t.Fatal("the pre-edit save did not reach the service")
		}
		preEditDigest := host.StoredDerivedDigest("workspace-1", application, operation, "1")
		if !preEditDigest.OK || service.readCalls != 1 {
			t.Fatalf("the pre-edit digest read did not reach the resolver: %+v", preEditDigest)
		}

		// The edit keeps every Operation/Capability ID and changes the model.
		change := "namespace sales\n\ncapability add_note {\n    input order_id std.identifier\n    input note std.text\n    outcome updated sales.order\n    effect update sales.order\n}\n"
		if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "world-change.tei"), []byte(change), 0o644); err != nil {
			t.Fatalf("edit the workspace: %v", err)
		}
		if worldFingerprintOf(t, root) == composedFingerprint {
			t.Fatal("the test edit did not change the World; the check below would prove nothing")
		}

		run := host.ExecuteDerivedOperation("workspace-1", application, operation, map[string]any{"sales.order.order_id": "1"})
		if run.OK || run.Failure == nil || run.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a post-edit save through an older composition was answered: %+v", run)
		}
		// The digest door has the same rule: a digest read from the new model is
		// not answered by the old composition, so the old screen cannot adopt it.
		response := host.StoredDerivedDigest("workspace-1", application, operation, "1")
		if response.OK || response.Failure == nil || response.Failure.Code != "EXECUTION_WORLD_MISMATCH" {
			t.Fatalf("a post-edit digest was answered: %+v", response)
		}
		if service.readCalls != 1 {
			t.Fatalf("digest reads = %d, want only the pre-edit control's 1", service.readCalls)
		}
	})
}
