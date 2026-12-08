package inspectoradapter

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/composition"
	"tei/internal/core"
	"tei/internal/operations"
)

func ruleDependencySelection(t *testing.T, contract composition.Contract) (*composition.Registry, composition.Selection, composition.Binding) {
	t.Helper()
	registry := composition.NewRegistry()
	if _, err := registry.Apply(0, []composition.Provider{
		{ID: "rule-reader", Scope: "authoring-tool", Offers: contract},
	}, nil); err != nil {
		t.Fatal(err)
	}
	selection, err := registry.Select("rule-reader", "authoring-tool")
	if err != nil {
		t.Fatal(err)
	}
	binding := composition.Binding{
		ContractID:      contract.ID,
		ContractVersion: contract.Version,
		ProviderID:      selection.ProviderID,
		ArtifactDigest:  inspectorArtifact,
		Generation:      1,
	}
	return registry, selection, binding
}

func TestSelectedRuleDependenciesCanonicalRead(t *testing.T) {
	registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
	root := filepath.Join("..", "..", "reference", "workspace")
	allowed := true
	reader, err := BindRuleDependencies(registry, selection, binding, RuleDependencyRegistration{
		ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
		Entry: canonicalRuleDependencyEntry, Read: operations.ReadWorkspaceRuleDependencies,
		// This test composes as the trusted Host would for the canonical entry.
		CurrentSourceInspect: true,
	}, root, func(composition.Binding) error {
		if !allowed {
			return errors.New("denied")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rule := core.CanonicalID("sales.order.lines.line_number_unique")
	value, err := reader.Read(rule, "")
	if err != nil {
		t.Fatal(err)
	}
	if value.Direct.Reads.Attribute != "sales.order_line.line_number" ||
		value.Direct.Reads.Relation != "sales.order.lines" || value.TransitiveStatus != "unknown" {
		t.Fatalf("wrong declared dependencies: %+v", value)
	}
	if _, err := reader.Read(rule, value.Inspection.SnapshotFingerprint); err != nil {
		t.Fatal(err)
	}
	_, err = reader.Read(rule, "sha256:stale")
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionStaleSnapshot {
		t.Fatalf("expected stale snapshot, got %v", err)
	}
	allowed = false
	if _, err := reader.Read(rule, ""); err == nil {
		t.Fatal("Host denial ignored")
	}
	allowed = true
	if _, err := registry.Apply(selection.Revision, nil, []string{selection.ProviderID}); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(rule, ""); !errors.Is(err, composition.ErrStaleRegistry) {
		t.Fatalf("stale selection accepted: %v", err)
	}
}

func TestRuleDependencyBindingRejectsLegacyContractAndWrongEntry(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	for _, tc := range []struct {
		name     string
		contract composition.Contract
		entry    string
	}{
		{"legacy", testInspectorContract, canonicalRuleDependencyEntry},
		{"wrong entry", RuleDependencyContract(), "other.entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, selection, binding := ruleDependencySelection(t, tc.contract)
			_, err := BindRuleDependencies(registry, selection, binding, RuleDependencyRegistration{
				ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
				Entry: tc.entry, Read: operations.ReadWorkspaceRuleDependencies,
			}, root, func(composition.Binding) error { return nil })
			if err == nil {
				t.Fatal("invalid binding accepted")
			}
		})
	}
}

func TestSelectedRuleDependenciesRejectsUnqualifiedSnapshotAndInvalidResponse(t *testing.T) {
	registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
	root := filepath.Join("..", "..", "reference", "workspace")
	rule := core.CanonicalID("sales.order.lines.line_number_unique")
	calls := 0
	read := func(root string, id core.CanonicalID, options operations.InspectOptions) (operations.RuleDependencyInspection, error) {
		calls++
		if options.ExpectedFingerprint != "" {
			t.Fatal("Host leaked expected fingerprint to Provider")
		}
		value, err := operations.ReadWorkspaceRuleDependencies(root, id, options)
		value.Direct.Reads.Relation = ""
		return value, err
	}
	reader, err := BindRuleDependencies(registry, selection, binding, RuleDependencyRegistration{
		ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
		Entry: observedEntry(read), Read: read,
	}, root, func(composition.Binding) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var seen []Invocation
	reader.observer = func(i Invocation) { seen = append(seen, i) }
	_, err = reader.Read(rule, "sha256:old")
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionSnapshotUnsupported || calls != 0 {
		t.Fatalf("unqualified reader was invoked: calls=%d err=%v", calls, err)
	}
	value, err := reader.Read(rule, "")
	if err == nil || calls != 1 || value.Direct.Reads.Rule != "" {
		t.Fatalf("invalid response escaped boundary: calls=%d err=%v value=%+v", calls, err, value)
	}
	if len(seen) != 2 || seen[0].Invoked || seen[0].Accepted || seen[0].Err == nil ||
		!seen[1].Invoked || seen[1].Accepted || seen[1].Err == nil ||
		!seen[1].OriginVerified || seen[1].ObservedEntry == "" {
		t.Fatalf("response rejection was not distinguished from admission: %+v", seen)
	}
}

func TestSelectedRuleDependenciesRejectsOtherWorkspaceAndSourceDrift(t *testing.T) {
	makeWorkspace := func(name string) string {
		t.Helper()
		root := t.TempDir()
		if err := os.Mkdir(filepath.Join(root, "semantic"), 0700); err != nil {
			t.Fatal(err)
		}
		manifest := "workspace: " + name + "\nformatVersion: 1\nsources:\n  - semantic\n"
		source := "namespace sales\n\ndata OrderLine {\n    attribute quantity type std.decimal\n}\n\nvalidation sales.order_line.quantity_positive positive {\n    attribute sales.order_line.quantity\n}\n"
		if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte(manifest), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "semantic", "order.tei"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		return root
	}
	rootA, rootB := makeWorkspace("alpha"), makeWorkspace("beta")
	registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
	bind := func(root string, read func(string, core.CanonicalID, operations.InspectOptions) (operations.RuleDependencyInspection, error)) *SelectedRuleDependencies {
		t.Helper()
		reader, err := BindRuleDependencies(registry, selection, binding, RuleDependencyRegistration{
			ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
			Entry: observedEntry(read), Read: read,
			// The test stands in for the Host's declaration of a linked entry.
			CurrentSourceInspect: hostVerifiedCurrentSource(observedEntry(read)),
		}, root, func(composition.Binding) error { return nil })
		if err != nil {
			t.Fatal(err)
		}
		return reader
	}
	rule := core.CanonicalID("sales.order_line.quantity_positive")
	a := bind(rootA, operations.ReadWorkspaceRuleDependencies)
	b := bind(rootB, operations.ReadWorkspaceRuleDependencies)
	beforeA, err := a.Read(rule, "")
	if err != nil {
		t.Fatal(err)
	}
	beforeB, err := b.Read(rule, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(beforeA.Direct.Reads, beforeB.Direct.Reads) ||
		beforeA.Inspection.Workspace.Manifest == beforeB.Inspection.Workspace.Manifest {
		t.Fatal("expected identical declared reads in distinct manifests")
	}
	crossed := bind(rootA, func(_ string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
		return operations.ReadWorkspaceRuleDependencies(rootB, id, opts)
	})
	got, err := crossed.Read(rule, "")
	if !errors.Is(err, ErrWorkspaceOriginUnverified) || got.Direct.Reads.Rule != "" {
		t.Fatalf("other Workspace response accepted: %+v, %v", got, err)
	}
	path := filepath.Join(rootA, "semantic", "order.tei")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("\n"), source...), 0600); err != nil {
		t.Fatal(err)
	}
	got, err = a.Read(rule, beforeA.Inspection.SnapshotFingerprint)
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionStaleSnapshot || got.Direct.Reads.Rule != "" {
		t.Fatalf("actual Source edit did not reject old snapshot: %+v, %v", got, err)
	}
	afterA, err := a.Read(rule, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(beforeA.Direct.Reads, afterA.Direct.Reads) ||
		beforeA.Direct.Declaration.Range.Start.Line+1 != afterA.Direct.Declaration.Range.Start.Line ||
		beforeA.ModelRevision == afterA.ModelRevision {
		t.Fatalf("Source-only edit not reflected: before=%+v after=%+v", beforeA, afterA)
	}
	afterB, err := b.Read(rule, beforeB.Inspection.SnapshotFingerprint)
	if err != nil || afterB.ModelRevision != beforeB.ModelRevision {
		t.Fatalf("unmodified Workspace B was affected: %+v, %v", afterB, err)
	}
}

var ruleDependencyHostCalls struct{ a, b int }

func ruleDependencyHostEntryA(root string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
	ruleDependencyHostCalls.a++
	return operations.ReadWorkspaceRuleDependencies(root, id, opts)
}

func ruleDependencyHostEntryB(root string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
	ruleDependencyHostCalls.b++
	return operations.ReadWorkspaceRuleDependencies(root, id, opts)
}

func TestLocalHostRuleDependenciesUsesSelectedInventoryMember(t *testing.T) {
	ruleDependencyHostCalls = struct{ a, b int }{}
	root := filepath.Join("..", "..", "reference", "workspace")
	inventory := twoProviderInventory()
	inventory[0].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyHostEntryA"
	inventory[0].ReadRuleDependencies = ruleDependencyHostEntryA
	inventory[1].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyHostEntryB"
	inventory[1].ReadRuleDependencies = ruleDependencyHostEntryB
	host, err := newLocalInspectorHost(inspectorArtifact, "inspector-B", inventory)
	if err != nil {
		t.Fatal(err)
	}
	var seen []Invocation
	host.Observe(func(i Invocation) { seen = append(seen, i) })
	reader, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	rule := core.CanonicalID("sales.order.lines.line_number_unique")
	got, err := reader.Read(rule, "")
	if err != nil || got.Direct.Reads.Relation != "sales.order.lines" ||
		ruleDependencyHostCalls.a != 0 || ruleDependencyHostCalls.b != 1 {
		t.Fatalf("wrong selected entry: %+v %v calls=%+v", got, err, ruleDependencyHostCalls)
	}
	if len(seen) != 1 || seen[0].SelectedProviderID != "inspector-B/rule-dependencies" ||
		seen[0].RegisteredOfferID != "inspector-B/rule-dependencies" || seen[0].RegisteredProviderID != "inspector-B" ||
		seen[0].RegisteredEntry != "tei/internal/inspectoradapter.ruleDependencyHostEntryB" ||
		seen[0].ObservedEntry != seen[0].RegisteredEntry || !seen[0].Invoked || !seen[0].Accepted ||
		!seen[0].OriginVerified || seen[0].ReturnedWorkspace == nil || seen[0].HostManifest != seen[0].ReturnedWorkspace.Manifest || seen[0].Err != nil {
		t.Fatalf("Host observation did not distinguish the selected offer and actual entry: %+v", seen)
	}
	if _, err := host.registry.Apply(host.registry.Snapshot().Revision, nil, []string{"inspector-B"}); err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(rule, ""); err == nil || ruleDependencyHostCalls.b != 1 {
		t.Fatalf("revoked parent allowed dependent operation: %v calls=%+v", err, ruleDependencyHostCalls)
	}
	if len(seen) != 2 || seen[1].Invoked || seen[1].Accepted || seen[1].ObservedEntry != "" ||
		seen[1].ReturnedWorkspace != nil || seen[1].Err == nil {
		t.Fatalf("pre-invocation rejection was not distinguished: %+v", seen)
	}
	if _, err := host.registry.Apply(host.registry.Snapshot().Revision, []composition.Provider{
		{ID: "inspector-B", Scope: "authoring-tool", Offers: testInspectorContract},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := host.BindRuleDependencies(root); !errors.Is(err, composition.ErrStaleRegistry) {
		t.Fatalf("old Host revived by re-registration: %v", err)
	}
}

func TestLocalHostRuleDependenciesDoesNotFallBackToOtherInventoryMember(t *testing.T) {
	ruleDependencyHostCalls = struct{ a, b int }{}
	root := filepath.Join("..", "..", "reference", "workspace")
	inventory := twoProviderInventory()
	inventory[0].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyHostEntryA"
	inventory[0].ReadRuleDependencies = ruleDependencyHostEntryA
	host, err := newLocalInspectorHost(inspectorArtifact, "inspector-B", inventory)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := host.BindRuleDependencies(root); err == nil || ruleDependencyHostCalls.a != 0 {
		t.Fatalf("unsupported B fell back to A: %v calls=%+v", err, ruleDependencyHostCalls)
	}
	inventory[1].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyHostEntryB"
	inventory[1].ReadRuleDependencies = ruleDependencyHostEntryA
	if _, err := newLocalInspectorHost(inspectorArtifact, "inspector-B", inventory); err == nil {
		t.Fatal("mismatched additional entry accepted")
	}
}

func TestReferenceLocalHostBindsRuleDependencies(t *testing.T) {
	host, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..", "reference", "workspace")
	reader, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	rule := core.CanonicalID("sales.order_line.quantity_positive")
	got, err := reader.Read(rule, "")
	if err != nil || got.Direct.Reads.Attribute != "sales.order_line.quantity" || got.Direct.Reads.Relation != "" {
		t.Fatalf("wrong reference result: %+v %v", got, err)
	}
	if _, err := reader.Read(rule, got.Inspection.SnapshotFingerprint); err != nil {
		t.Fatal(err)
	}
}
