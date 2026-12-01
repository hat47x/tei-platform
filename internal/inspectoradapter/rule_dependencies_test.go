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
	_, err = reader.Read(rule, "sha256:old")
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionSnapshotUnsupported || calls != 0 {
		t.Fatalf("unqualified reader was invoked: calls=%d err=%v", calls, err)
	}
	value, err := reader.Read(rule, "")
	if err == nil || calls != 1 || value.Direct.Reads.Rule != "" {
		t.Fatalf("invalid response escaped boundary: calls=%d err=%v value=%+v", calls, err, value)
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
