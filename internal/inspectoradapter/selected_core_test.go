package inspectoradapter

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/composition"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/sourceindex"
)

// Expectations in this file are written by hand: digests, symbols and error
// classes are literals, not values read back from the implementation.
var (
	otherArtifact     = "sha256:" + strings.Repeat("b", 64)
	unrelatedSnapshot = "sha256:" + strings.Repeat("f", 64)
	ruleQuantity      = core.CanonicalID("sales.order_line.quantity_positive")
)

func ruleWorkspace(t *testing.T, name string) string {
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

// replaceLeasedArtifact moves the live selected binding to another artifact
// digest under the same selection, the way a Host generation change would.
// The registration that Bind accepted still names the first artifact.
func replaceLeasedArtifact(t *testing.T, c *selectedCore, registry *composition.Registry, selection composition.Selection, binding composition.Binding) {
	t.Helper()
	next := binding
	next.ArtifactDigest = otherArtifact
	next.Generation = binding.Generation + 1
	if err := c.coordinator.ReplaceSelected(context.Background(), registry, selection, binding.Generation, next, composition.Lifecycle{
		Prepare: func(context.Context, *composition.Scope) error { return nil },
		Ready:   func(context.Context, composition.Binding) error { return nil },
	}); err != nil {
		t.Fatal(err)
	}
}

func TestBindRuleDependenciesRejectsRegistrationThatDiffersFromSelection(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	for _, tc := range []struct {
		name   string
		mutate func(*RuleDependencyRegistration, *string)
	}{
		{"artifact-digest", func(r *RuleDependencyRegistration, _ *string) { r.ArtifactDigest = otherArtifact }},
		{"provider", func(r *RuleDependencyRegistration, _ *string) { r.ProviderID = "another-reader" }},
		{"root-missing", func(_ *RuleDependencyRegistration, root *string) { *root = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
			calls := 0
			read := func(root string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
				calls++
				return operations.ReadWorkspaceRuleDependencies(root, id, opts)
			}
			registration := RuleDependencyRegistration{
				ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
				Entry: observedEntry(read), Read: read,
			}
			bound := root
			tc.mutate(&registration, &bound)
			reader, err := BindRuleDependencies(registry, selection, binding, registration, bound,
				func(composition.Binding) error { return nil })
			if err == nil || reader != nil || calls != 0 {
				t.Fatalf("differing registration bound: reader=%v err=%v calls=%d", reader, err, calls)
			}
		})
	}
}

func TestSelectedInspectRefusesLeaseOfAnotherArtifact(t *testing.T) {
	registry, selection, binding := referenceInspectorRegistry(t)
	calls := 0
	selected, err := Bind(registry, selection, binding, testInspectorContract, Registration{
		ProviderID: selection.ProviderID, ArtifactDigest: inspectorArtifact,
		Inspect: func(s sourceindex.Subject) (operations.SubjectInspection, error) {
			calls++
			return inspectorResponse(s), nil
		},
	}, func(composition.Binding) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	subject := sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}
	if _, err := selected.Inspect(subject); err != nil || calls != 1 {
		t.Fatalf("baseline call failed: calls=%d err=%v", calls, err)
	}
	replaceLeasedArtifact(t, &selected.core, registry, selection, binding)
	got, err := selected.Inspect(subject)
	if err == nil || errors.Is(err, composition.ErrStaleRegistry) ||
		!strings.Contains(err.Error(), "actual binding differs from registration") ||
		calls != 1 || got.Canonical != nil {
		t.Fatalf("lease of another artifact entered the registered Inspector: calls=%d err=%v got=%+v", calls, err, got)
	}
}

func TestSelectedRuleDependenciesRefusesLeaseOfAnotherArtifact(t *testing.T) {
	registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
	root := ruleWorkspace(t, "alpha")
	calls := 0
	read := func(root string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
		calls++
		return operations.ReadWorkspaceRuleDependencies(root, id, opts)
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
	if _, err := reader.Read(ruleQuantity, ""); err != nil || calls != 1 {
		t.Fatalf("baseline call failed: calls=%d err=%v", calls, err)
	}
	replaceLeasedArtifact(t, &reader.core, registry, selection, binding)
	got, err := reader.Read(ruleQuantity, "")
	if err == nil || errors.Is(err, composition.ErrStaleRegistry) ||
		!strings.Contains(err.Error(), "actual binding differs from registration") ||
		calls != 1 || got.Direct.Reads.Rule != "" {
		t.Fatalf("lease of another artifact entered the registered reader: calls=%d err=%v got=%+v", calls, err, got)
	}
	if len(seen) != 2 || seen[1].Invoked || seen[1].Accepted || seen[1].Err == nil {
		t.Fatalf("pre-invocation rejection was not observed as such: %+v", seen)
	}
}

// The canonical symbol alone does not qualify a current-Source read: only the
// registration's Host declaration does, as for Registration.
func TestRuleDependencySnapshotRequiresHostDeclarationNotEntrySymbol(t *testing.T) {
	registry, selection, binding := ruleDependencySelection(t, RuleDependencyContract())
	root := ruleWorkspace(t, "alpha")
	reader, err := BindRuleDependencies(registry, selection, binding, RuleDependencyRegistration{
		ProviderID: binding.ProviderID, ArtifactDigest: binding.ArtifactDigest,
		Entry: "tei/internal/operations.ReadWorkspaceRuleDependencies",
		Read:  operations.ReadWorkspaceRuleDependencies,
	}, root, func(composition.Binding) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	var seen []Invocation
	reader.observer = func(i Invocation) { seen = append(seen, i) }
	_, err = reader.Read(ruleQuantity, unrelatedSnapshot)
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionSnapshotUnsupported {
		t.Fatalf("undeclared reader accepted a snapshot request: %v", err)
	}
	if len(seen) != 1 || seen[0].Invoked {
		t.Fatalf("undeclared reader was entered for a snapshot request: %+v", seen)
	}
	if got, err := reader.Read(ruleQuantity, ""); err != nil || got.Direct.Reads.Attribute != "sales.order_line.quantity" {
		t.Fatalf("unpinned read failed: %+v %v", got, err)
	}
}

func TestHostVerifiedCurrentSourceIsTheCanonicalEntriesOnly(t *testing.T) {
	for entry, want := range map[string]bool{
		"tei/internal/operations.InspectSubject":                 true,
		"tei/internal/operations.ReadWorkspaceRuleDependencies":  true,
		"tei/internal/inspectoradapter.selectionEntryB":          false,
		"tei/internal/inspectoradapter.ruleDependencyHostEntryB": false,
		"": false,
	} {
		if got := hostVerifiedCurrentSource(entry); got != want {
			t.Errorf("hostVerifiedCurrentSource(%q) = %v, want %v", entry, got, want)
		}
	}
}

func TestLocalHostRuleDependencyWrapperCannotReadAtSnapshot(t *testing.T) {
	ruleDependencyHostCalls = struct{ a, b int }{}
	root := ruleWorkspace(t, "alpha")
	inventory := twoProviderInventory()
	inventory[1].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyHostEntryB"
	inventory[1].ReadRuleDependencies = ruleDependencyHostEntryB
	host, err := newLocalInspectorHost(inspectorArtifact, "inspector-B", inventory)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	_, err = reader.Read(ruleQuantity, unrelatedSnapshot)
	var inspection *operations.InspectionError
	if !errors.As(err, &inspection) || inspection.Code != operations.InspectionSnapshotUnsupported || ruleDependencyHostCalls.b != 0 {
		t.Fatalf("wrapper entry entered for snapshot: %v calls=%+v", err, ruleDependencyHostCalls)
	}
	if _, err := reader.Read(ruleQuantity, ""); err != nil || ruleDependencyHostCalls.b != 1 {
		t.Fatalf("wrapper entry unpinned read failed: %v calls=%+v", err, ruleDependencyHostCalls)
	}
}

var (
	ruleDependencyForeignRoot  string
	ruleDependencyForeignCalls int
)

// ruleDependencyForeignEntry reads a Workspace other than the root the Host
// handed it, and answers validly about that other Workspace.
func ruleDependencyForeignEntry(_ string, id core.CanonicalID, opts operations.InspectOptions) (operations.RuleDependencyInspection, error) {
	ruleDependencyForeignCalls++
	return operations.ReadWorkspaceRuleDependencies(ruleDependencyForeignRoot, id, opts)
}

func TestLocalHostRuleDependenciesRejectsAnswerFromAnotherWorkspace(t *testing.T) {
	ruleDependencyForeignCalls = 0
	root := ruleWorkspace(t, "alpha")
	ruleDependencyForeignRoot = ruleWorkspace(t, "beta")
	inventory := twoProviderInventory()
	inventory[1].RuleDependencyEntry = "tei/internal/inspectoradapter.ruleDependencyForeignEntry"
	inventory[1].ReadRuleDependencies = ruleDependencyForeignEntry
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
	got, err := reader.Read(ruleQuantity, "")
	if !errors.Is(err, ErrWorkspaceOriginUnverified) || got.Direct.Reads.Rule != "" || ruleDependencyForeignCalls != 1 {
		t.Fatalf("answer about another Workspace accepted: %+v %v calls=%d", got, err, ruleDependencyForeignCalls)
	}
	if len(seen) != 1 || !seen[0].Invoked || seen[0].Accepted || seen[0].OriginVerified ||
		seen[0].ReturnedWorkspace == nil || seen[0].ReturnedWorkspace.Manifest == seen[0].HostManifest ||
		!errors.Is(seen[0].Err, ErrWorkspaceOriginUnverified) {
		t.Fatalf("foreign answer was not observed as unverified origin: %+v", seen)
	}
}
