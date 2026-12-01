package inspectoradapter

import (
	"errors"
	"path/filepath"
	"testing"

	"tei/internal/composition"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/sourceindex"
)

func TestLocalReferenceHostChoosesRealCompositionRoute(t *testing.T) {
	host, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	if host.selection.ProviderID != LocalInspectorProviderID ||
		host.selection.Scope != "authoring-tool" ||
		host.selection.Contract != host.contract {
		t.Fatalf("incorrect local selection: %+v", host.selection)
	}
	root := filepath.Join("..", "..", "reference", "workspace")
	selected, err := host.Bind(root)
	if err != nil {
		t.Fatal(err)
	}
	want := sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}
	got, err := selected.Inspect(want)
	if err != nil || got.Subject != want ||
		got.Effect != "read-only" || got.WorldFingerprint == "" {
		t.Fatalf("local selected Inspector did not call real Operation: %+v %v", got, err)
	}
}

func TestLocalReferenceHostFailsWithoutBindingAndAfterRemoval(t *testing.T) {
	host, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.Bind(""); err == nil {
		t.Fatal("missing trusted root accepted")
	}
	root := filepath.Join("..", "..", "reference", "workspace")
	selected, err := host.Bind(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.registry.Apply(host.selection.Revision, nil, []string{LocalInspectorProviderID}); err != nil {
		t.Fatal(err)
	}
	if _, err := selected.Inspect(sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}); !errors.Is(err, composition.ErrStaleRegistry) {
		t.Fatalf("withdrawn local Provider executed: %v", err)
	}
}

func TestLocalReferenceHostRejectsInvalidDigest(t *testing.T) {
	if _, err := newLocalInspectorHostFromObservedDigest("sha256:synthetic"); err == nil {
		t.Fatal("invalid host executable observation digest accepted")
	}
}

func TestLocalReferenceHostKeepsTypedInspectionFailure(t *testing.T) {
	host, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := host.Bind(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = selected.Inspect(sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"})
	var failed *operations.ValidationFailure
	if !errors.As(err, &failed) || failed.Stage != operations.StageLoad {
		t.Fatalf("missing manifest did not preserve Loader failure: %v", err)
	}
}

func TestLocalHostObservationDistinguishesLegacyReturnAndRuleDecision(t *testing.T) {
	host, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	var seen []Invocation
	host.Observe(func(i Invocation) { seen = append(seen, i) })
	root := filepath.Join("..", "..", "reference", "workspace")
	ordinary, err := host.Bind(root)
	if err != nil {
		t.Fatal(err)
	}
	dependencies, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	rule := core.CanonicalID("sales.order.lines.line_number_unique")
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: string(rule)}
	if _, err := ordinary.Inspect(subject); err != nil {
		t.Fatal(err)
	}
	if _, err := dependencies.Read(rule, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := dependencies.Read(rule, "sha256:stale"); err == nil {
		t.Fatal("stale snapshot accepted")
	}
	if _, err := host.registry.Apply(host.registry.Snapshot().Revision, nil, []string{LocalInspectorProviderID}); err != nil {
		t.Fatal(err)
	}
	if _, err := dependencies.Read(rule, ""); err == nil {
		t.Fatal("withdrawn Provider invoked")
	}
	if len(seen) != 4 {
		t.Fatalf("expected four observations, got %+v", seen)
	}
	// The legacy observation is not a final rejection even though Accepted
	// has its zero value. Its timing and error semantics are unchanged.
	if got := seen[0]; got.Contract != host.contract ||
		got.ObservationStage != InvocationProviderReturn || !got.Invoked ||
		!got.OriginVerified || got.Err != nil || got.Accepted ||
		got.RegisteredOfferID != LocalInspectorProviderID ||
		got.RegisteredEntry != got.ObservedEntry {
		t.Fatalf("legacy return mislabeled: %+v", got)
	}
	for _, got := range seen[1:] {
		if got.Contract != RuleDependencyContract() || got.ObservationStage != InvocationFinalResponse {
			t.Fatalf("rule decision mislabeled: %+v", got)
		}
	}
	if !seen[1].Invoked || !seen[1].Accepted || seen[1].Err != nil ||
		!seen[2].Invoked || seen[2].Accepted || !seen[2].OriginVerified || seen[2].Err == nil ||
		seen[3].Invoked || seen[3].Accepted || seen[3].Err == nil {
		t.Fatalf("success, post-call rejection and admission rejection conflated: %+v", seen)
	}
}
