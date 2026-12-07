package builtin

// This adapter reconstructs a TEI-native implementation from the canonical
// realization bytes Runtime authority selected, and it refuses the pair when
// the bytes and the Runtime definition disagree. Nothing tested it directly:
// callers exercised it through registration, so the refusals were held only by
// their consumers.
//
// The tests pin each refusal the code states, because a refusal that silently
// stops happening turns a mismatched implementation into an accepted one.

import (
	"context"
	"testing"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
	"tei/internal/plugin/implementation"
	pruntime "tei/internal/plugin/runtime"
)

// source builds the static-response implementation this adapter handles.
func source(payload string) implementation.Source {
	return implementation.Source{
		Plugin:         plugin.Identity{ID: core.MustCanonicalID("tei.native.reference"), Version: "1.0.0"},
		Profile:        implementation.StaticResponseProfileV1,
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.native"),
		Operations: []implementation.Operation{{
			Name:    "execute",
			Payload: []byte(payload),
		}},
	}
}

// definition builds the Runtime definition the realization is validated against.
func definition() plugin.Definition {
	return plugin.Definition{
		ID:      core.MustCanonicalID("tei.native.reference"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("runtime.native"),
			Actions: []deployment.ActionKind{deployment.ActionApplicationStart},
		}},
	}
}

// materialize produces the canonical realization bytes and their digest.
func materialize(t *testing.T) ([]byte, string) {
	t.Helper()
	raw, digest, err := implementation.Materialize(source(`{"attemptId":"attempt-1","outcome":"accepted"}`))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	return raw, digest
}

// A matching pair reconstructs an implementation whose answers name the same
// plugin, capability and fingerprint as the definition.
func TestNewReconstructsTheImplementation(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest

	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	want := core.MustCanonicalID("tei.native.reference")
	if got := built.Identity().ID; got != want {
		t.Fatalf("identity = %q, want %q", got, want)
	}
	if got := built.DescriptorFingerprint(); got != plugin.DefinitionFingerprint(def) {
		t.Fatalf("descriptor fingerprint does not match the definition it was built from")
	}
}

// Invoke returns the payload the realization carried, which is the whole
// meaning of the static-response profile.
func TestInvokeAnswersTheRecordedPayload(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest
	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	resp, err := built.Invoke(context.Background(), pruntime.Request{
		Plugin:         built.Identity(),
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.native"),
		Operation:      "execute",
	})
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if resp.Status != pruntime.ResponseOK {
		t.Fatalf("status = %q, want %q", resp.Status, pruntime.ResponseOK)
	}
	if string(resp.Payload) != `{"attemptId":"attempt-1","outcome":"accepted"}` {
		t.Fatalf("payload = %s, want the recorded payload", resp.Payload)
	}
}

// The returned payload must be a copy: a caller that edits it must not change
// what the next invocation answers.
func TestInvokeReturnsACopyOfThePayload(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest
	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	req := pruntime.Request{
		Plugin:         built.Identity(),
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.native"),
		Operation:      "execute",
	}
	first, err := built.Invoke(context.Background(), req)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	first.Payload[0] = 'X'

	second, err := built.Invoke(context.Background(), req)
	if err != nil {
		t.Fatalf("Invoke: %v", err)
	}
	if string(second.Payload) != `{"attemptId":"attempt-1","outcome":"accepted"}` {
		t.Fatalf("editing a returned payload changed the implementation: %s", second.Payload)
	}
}

// "TEI-native implementation plugin identity mismatch" — a request for another
// plugin is refused, not answered.
func TestInvokeRefusesAnotherPluginIdentity(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest
	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = built.Invoke(context.Background(), pruntime.Request{
		Plugin:         plugin.Identity{ID: core.MustCanonicalID("tei.other"), Version: "1.0.0"},
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.native"),
		Operation:      "execute",
	})
	if err == nil {
		t.Fatal("a request for another plugin identity was answered")
	}
}

// A request for a capability this implementation does not provide is refused.
func TestInvokeRefusesAnotherCapability(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest
	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = built.Invoke(context.Background(), pruntime.Request{
		Plugin:         built.Identity(),
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.other"),
		Operation:      "execute",
	})
	if err == nil {
		t.Fatal("a request for a capability the implementation does not provide was answered")
	}
}

// An operation the realization does not carry is refused.
func TestInvokeRefusesAnUnknownOperation(t *testing.T) {
	raw, digest := materialize(t)
	def := definition()
	def.Artifact.Digest = digest
	built, err := New(raw, def)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = built.Invoke(context.Background(), pruntime.Request{
		Plugin:         built.Identity(),
		CapabilityKind: plugin.CapabilityDeploymentExecutor,
		CapabilityID:   core.MustCanonicalID("runtime.native"),
		Operation:      "compile",
	})
	if err == nil {
		t.Fatal("an operation the realization does not carry was answered")
	}
}

// "realized Plugin definition has no artifact digest" — a definition without a
// digest cannot be matched to any bytes, so the pair is refused.
func TestNewRefusesADefinitionWithoutAnArtifactDigest(t *testing.T) {
	raw, _ := materialize(t)
	def := definition()
	if _, err := New(raw, def); err == nil {
		t.Fatal("a definition with no artifact digest was accepted")
	}
}

// "plugin realization digest ... does not match Runtime definition artifact ..."
// — the bytes and the definition must be the same artifact.
func TestNewRefusesADigestMismatch(t *testing.T) {
	raw, _ := materialize(t)
	def := definition()
	def.Artifact.Digest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	if _, err := New(raw, def); err == nil {
		t.Fatal("a realization whose digest differs from the definition was accepted")
	}
}

// Bytes that are not a realization are refused before any digest is compared.
func TestNewRefusesBytesThatAreNotARealization(t *testing.T) {
	def := definition()
	def.Artifact.Digest = "sha256:whatever"
	for _, raw := range [][]byte{nil, []byte(""), []byte("not json"), []byte(`{"unexpected":true}`)} {
		if _, err := New(raw, def); err == nil {
			t.Fatalf("New accepted %q as a realization", raw)
		}
	}
}
