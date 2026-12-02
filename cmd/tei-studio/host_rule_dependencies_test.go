//go:build server

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"tei/internal/inspectoradapter"
)

func TestStudioRuleDependenciesIsolateWorkspaceAndSourceRevision(t *testing.T) {
	reference := filepath.Join("..", "..", "reference", "workspace")
	copyWorkspace := func() string {
		t.Helper()
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(reference)); err != nil {
			t.Fatal(err)
		}
		return root
	}
	a, b := copyWorkspace(), copyWorkspace()
	inspector, err := inspectoradapter.NewLocalInspectorHost()
	if err != nil {
		t.Fatal(err)
	}
	var seen []inspectoradapter.Invocation
	inspector.Observe(func(event inspectoradapter.Invocation) { seen = append(seen, event) })
	host, err := newStudioHostWithInspector([]string{a, b}, inspector)
	if err != nil {
		t.Fatal(err)
	}
	bridge := &StudioBridge{host: host}
	const id = "sales.order.lines.line_number_unique"
	first := bridge.InspectRuleDependencies("workspace-1", id)
	second := bridge.InspectRuleDependencies("workspace-2", id)
	if !first.OK || !second.OK || first.Value == nil || second.Value == nil ||
		first.WorkspaceID != "workspace-1" || second.WorkspaceID != "workspace-2" ||
		!reflect.DeepEqual(first.Value, second.Value) {
		t.Fatalf("identical models must retain distinct Host selections: A=%+v B=%+v", first, second)
	}
	if first.Value.Reads.Attribute != "sales.order_line.line_number" ||
		first.Value.Reads.Relation != "sales.order.lines" || first.Value.SourcePath != "semantic/sales/validation.tei" ||
		first.Value.DependencyScope != "declared-direct-only" || first.Value.TransitiveStatus != "unknown" {
		t.Fatalf("wrong direct reads: %+v", first.Value)
	}
	if len(seen) != 2 || seen[0].Contract != inspectoradapter.RuleDependencyContract() ||
		seen[1].Contract != inspectoradapter.RuleDependencyContract() ||
		!seen[0].Accepted || !seen[1].Accepted || seen[0].HostRoot == seen[1].HostRoot {
		t.Fatalf("selected rule operation not observed at both roots: %+v", seen)
	}
	path := filepath.Join(a, filepath.FromSlash(first.Value.SourcePath))
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("\n"), content...), 0600); err != nil {
		t.Fatal(err)
	}
	stale := bridge.InspectRuleDependenciesAtSnapshot("workspace-1", id, first.Value.SnapshotFingerprint)
	if stale.OK || stale.Value != nil || stale.Failure == nil || stale.Failure.Code != "STALE_SNAPSHOT" ||
		stale.Failure.Kind != "business_rejection" || stale.Failure.EffectUnknown {
		t.Fatalf("old source accepted: %+v", stale)
	}
	fresh := bridge.InspectRuleDependencies("workspace-1", id)
	unchanged := bridge.InspectRuleDependenciesAtSnapshot("workspace-2", id, second.Value.SnapshotFingerprint)
	if !fresh.OK || fresh.Value == nil || !unchanged.OK || unchanged.Value == nil ||
		fresh.Value.SourceLine != first.Value.SourceLine+1 ||
		fresh.Value.SnapshotFingerprint == first.Value.SnapshotFingerprint ||
		fresh.Value.ModelRevision == first.Value.ModelRevision ||
		!reflect.DeepEqual(fresh.Value.Reads, first.Value.Reads) ||
		!reflect.DeepEqual(unchanged.Value, second.Value) {
		t.Fatalf("Source revision crossed roots: A=%+v B=%+v", fresh, unchanged)
	}
}
